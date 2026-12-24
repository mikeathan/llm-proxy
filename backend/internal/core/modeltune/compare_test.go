package modeltune

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"llm-proxy/models"
)

// judge answers a full tune: made-up seconds and tasks done right (of ten, by round) for the arguments it is given.
type judge struct {
	tune    models.ModelTune
	seconds func(args string) float64
	right   func(args string, round int) int // below 0 the model does not load
	known   []models.TuneMeasurement
	checks  []models.TuneCheck
}

func (j *judge) run(t *testing.T) (steps []string, goals map[models.TuneGoal]string) {
	t.Helper()
	j.tune.Kind = models.ModelTuneFull
	for range 60 {
		args, rounds := plan(j.tune, j.known, j.checks)
		if args == nil {
			goals = map[models.TuneGoal]string{}
			for _, o := range options(j.tune, j.known, j.checks) {
				for _, g := range o.Goals {
					goals[g] = strings.Join(o.Args, " ")
				}
			}
			return steps, goals
		}
		text := strings.Join(args, " ")
		if rounds == 0 {
			steps = append(steps, "speed "+text)
			j.known = append(j.known, models.TuneMeasurement{Args: args, Points: []models.TunePoint{{Seconds: j.seconds(text)}}})
			continue
		}
		steps = append(steps, fmt.Sprintf("%d rounds %s", rounds, text))
		n := j.right(text, roundsPerChoice-rounds) // one round a time, as when each is cut off after it
		check := models.TuneCheck{Args: args}
		if n < 0 {
			check.Failure = "it did not start"
		}
		for i := range 10 {
			if i < n {
				check.Passed = append(check.Passed, fmt.Sprint(i))
			} else if n >= 0 {
				check.Missed = append(check.Missed, fmt.Sprint(i))
			}
		}
		j.checks = append(j.checks, check)
	}
	t.Fatalf("the plan does not end: %q", steps)
	return nil, nil
}

func TestFullTune(t *testing.T) {
	leanSaves := func(share float64) func(string) float64 {
		return func(args string) float64 {
			if strings.Contains(args, leanCache) {
				return 100 * (1 - share)
			}
			return 100
		}
	}
	all := func(lean, cool, rest int) func(string, int) int {
		return func(args string, _ int) int {
			switch {
			case strings.Contains(args, leanCache):
				return lean
			case strings.Contains(args, "--temp 0.2"):
				return cool
			}
			return rest
		}
	}
	const now, lean, cool = "--jinja", "--jinja --cache-type-k q8_0 --cache-type-v q8_0", "--jinja --temp 0.2"
	cases := []struct {
		name                           string
		seconds                        func(string) float64
		right                          func(string, int) int
		quality, balanced, performance string
	}{
		{"nothing differs, so nothing changes", leanSaves(0), all(8, 8, 8), now, now, now},
		{"a little more right is luck", leanSaves(0), all(8, 9, 8), now, now, now},
		{"clearly more right is better", leanSaves(0), all(5, 10, 5), cool, cool, now},
		{"a faster chat memory that answers as well", leanSaves(0.4), all(9, 9, 9), now, lean, lean},
		{"one that answers worse is not suggested", leanSaves(0.4), all(5, 9, 9), now, now, now},
		{"balanced leaves out what is much slower than the fastest", leanSaves(0.4), all(5, 10, 5), cool, lean, lean},
		{"balanced takes the better answers when they cost little speed", leanSaves(0.15), all(5, 10, 5), cool, cool, lean},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			j := &judge{tune: models.ModelTune{BaseArgs: []string{"--jinja"}, LaunchTemperature: 0.8}, seconds: c.seconds, right: c.right}
			steps, goals := j.run(t)
			if goals[models.TuneForQuality] != c.quality || goals[models.TuneForBalance] != c.balanced || goals[models.TuneForPerformance] != c.performance {
				t.Errorf("suggests %q after %q", goals, steps)
			}
		})
	}
}

func TestFullTuneLeavesOut(t *testing.T) {
	flat := func(string) float64 { return 100 }
	steps := func(tune models.ModelTune, right func(string, int) int) (string, map[models.TuneGoal]string) {
		all, goals := (&judge{tune: tune, seconds: flat, right: right}).run(t)
		return strings.Join(all, "\n"), goals
	}
	good := func(string, int) int { return 9 }
	if got, _ := steps(models.ModelTune{Temperature: 0.7}, good); strings.Contains(got, "--temp") {
		t.Errorf("a temperature the app overrules was tried:\n%s", got)
	}
	if got, _ := steps(models.ModelTune{LaunchTemperature: 0.7}, good); strings.Contains(got, "--temp 0.6") || !strings.Contains(got, "--temp 0.2") || !strings.Contains(got, "--temp 1") {
		t.Errorf("only temperatures away from the one in force are tried:\n%s", got)
	}
	if got, _ := steps(models.ModelTune{BaseArgs: []string{"-ctk", "q4_0"}}, good); strings.Contains(got, leanCache) {
		t.Errorf("the owner's own choice of chat memory was replaced:\n%s", got)
	}
	if got, goals := steps(models.ModelTune{}, func(string, int) int { return 0 }); strings.Contains(got, "--temp") || len(goals) != 0 {
		t.Errorf("a model that can do no task was compared: %q\n%s", goals, got)
	}
	if got, goals := steps(models.ModelTune{}, func(string, int) int { return -1 }); strings.Contains(got, "--temp") || len(goals) != 0 {
		t.Errorf("a model that did not load was compared: %q\n%s", goals, got)
	}
}

// What fills the card more than the owner wants is shown, and is never the best for a goal.
func TestGoalsKeepTheCardFree(t *testing.T) {
	full, enough := 50, 4096
	tune := models.ModelTune{BaseArgs: []string{"-ngl", "99"}, KeepFreeMB: 4096, Kind: models.ModelTuneFull, Temperature: 0.7}
	speed := func(args string, seconds float64, free *int) models.TuneMeasurement {
		return models.TuneMeasurement{Args: strings.Fields(args), Points: []models.TunePoint{{Seconds: seconds}}, CardFreeMB: free}
	}
	const fits = "--fit-target 4096"
	known := []models.TuneMeasurement{speed("-ngl 99", 50, &full), speed("-ngl 99", 50, &full), speed(fits, 100, &enough), speed(fits+" --ubatch-size 1024", 100, &enough), speed(fits+" --ubatch-size 256", 100, &enough), speed(fits+" --cache-type-k q8_0 --cache-type-v q8_0", 100, &enough)}
	var checks []models.TuneCheck
	for range roundsPerChoice {
		checks = append(checks, models.TuneCheck{Args: strings.Fields(fits), Passed: []string{"a"}})
	}
	if args, _ := plan(tune, known, checks); args != nil {
		t.Fatalf("still to do: %q", args)
	}
	got := options(tune, known, checks)
	if len(got) != 3 || len(got[0].Goals) != 0 || len(got[1].Goals) != 3 || got[1].Faster != -1 {
		t.Errorf("options %+v", got)
	}
}

// The quality of the arguments of now is known from the tasks done with the fastest ones, which answer the same.
func TestTasksAreNotRepeatedForSpeed(t *testing.T) {
	j := &judge{seconds: func(args string) float64 {
		if strings.Contains(args, "1024") {
			return 50
		}
		return 100
	}, right: func(string, int) int { return 9 }, tune: models.ModelTune{Temperature: 0.7}}
	steps, _ := j.run(t)
	tasks := slices.DeleteFunc(steps, func(s string) bool { return strings.HasPrefix(s, "speed") })
	if len(tasks) != roundsPerChoice || !strings.Contains(tasks[0], "1024") {
		t.Fatalf("tasks %q", tasks)
	}
	for _, o := range options(j.tune, j.known, j.checks)[:2] {
		if o.Asked != 30 || o.Passed != 27 {
			t.Errorf("%q has %d of %d", o.Args, o.Passed, o.Asked)
		}
	}
}

func TestQuickTuneDoesNoTasks(t *testing.T) {
	tune := models.ModelTune{Kind: models.ModelTuneQuick}
	known := []models.TuneMeasurement{}
	for range 20 {
		args, rounds := plan(tune, known, nil)
		if args == nil {
			return
		}
		if rounds > 0 || slices.Contains(args, leanCache) || slices.Contains(args, "--temp") {
			t.Fatalf("%d rounds with %q", rounds, args)
		}
		known = append(known, models.TuneMeasurement{Args: args, Points: []models.TunePoint{{Seconds: 100}}})
	}
	t.Fatal("it does not end")
}
