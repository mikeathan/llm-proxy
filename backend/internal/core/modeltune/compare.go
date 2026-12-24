package modeltune

import (
	"math"
	"slices"
	"strconv"

	"llm-proxy/models"
)

const (
	// roundsPerChoice is how often the tasks are done with the same arguments; the answers of a model differ each time.
	roundsPerChoice = 3
	// clearlyBetter and maybeWorse are in standard errors of the difference of two scores. A gain must be clear, because several
	// choices are compared and one is easily lucky; a loss counts sooner.
	clearlyBetter = 2.5
	maybeWorse    = 1.0
	// balancedShare is how much of the fastest speed the balanced choice keeps.
	balancedShare = 0.8
	// serverTemperature is llama-server's own default.
	serverTemperature = 0.8
	// leastStep is how far a temperature has to be from the one in force to be worth trying.
	leastStep  = 0.15
	leanCache  = "q8_0"
	plainCache = "f16" // llama-server's own default
)

var temperatures = []float64{0.2, 0.6, 1.0}

// tally is how many tasks were done right in all rounds with the same arguments.
type tally struct{ passed, asked, rounds int }

func (t tally) score() float64 { return float64(t.passed) / float64(max(1, t.asked)) }
func (t tally) complete() bool { return t.rounds >= roundsPerChoice }

// differs is how far a is above b, in standard errors of that difference. One right and one wrong answer are added, so that two
// perfect scores have an error too.
func (t tally) differs(b tally) float64 {
	if t.asked == 0 || b.asked == 0 {
		return 0
	}
	p := float64(t.passed+b.passed+1) / float64(t.asked+b.asked+2)
	return (t.score() - b.score()) / math.Sqrt(p*(1-p)*(1/float64(t.asked)+1/float64(b.asked)))
}

// comparison is what follows the search for speed: settings that can change the answers. Like the search it keeps no state.
type comparison struct {
	*climb
	tune   models.ModelTune
	checks []models.TuneCheck
}

// plan says what to do next: measure the speed of args, or do that many rounds of tasks with them. No args is the end.
func plan(t models.ModelTune, known []models.TuneMeasurement, checks []models.TuneCheck) (args []string, rounds int) {
	c := comparison{climbed(t, known), t, checks}
	if c.next != nil || c.args == nil || t.Kind != models.ModelTuneFull {
		return c.next, 0
	}
	lean, faster := c.lean()
	if c.next != nil {
		return c.next, 0
	}
	choices := [][]string{c.args}
	if faster {
		choices = append(choices, lean)
	}
	return c.nextRounds(append(choices, c.otherTemperatures()...))
}

// nextRounds is the first of the choices whose tasks are not all done. The first choice is what all others are held against, so
// nothing follows it when the model did not run or can do no task.
func (c comparison) nextRounds(choices [][]string) (args []string, rounds int) {
	for i, args := range choices {
		got, failed := c.tally(args)
		if i == 0 && (failed || got.complete() && got.passed == 0) {
			return nil, 0
		}
		if !failed && !got.complete() {
			return args, roundsPerChoice - got.rounds
		}
	}
	return nil, 0
}

// lean is the best arguments with a chat memory of half the size, and whether they are clearly faster. nil when there is no such step.
func (c comparison) lean() (args []string, faster bool) {
	for _, flags := range [][]string{cacheKeyFlags, cacheValueFlags} {
		if v := argValue(c.args, flags); v != "" && v != plainCache {
			return nil, false // the owner chose one
		}
	}
	args = withArg(withArg(c.args, cacheKeyFlags, leanCache), cacheValueFlags, leanCache)
	m, ok := c.try(args)
	return args, ok && c.allows(m) && m.Seconds() < c.seconds*(1-c.margin)
}

// otherTemperatures are the best arguments with a temperature that is not near the one in force. There are none when the app sends its own,
// which wins over the arguments.
func (c comparison) otherTemperatures() [][]string {
	if c.tune.Temperature > 0 {
		return nil
	}
	var out [][]string
	for _, t := range temperatures {
		if math.Abs(t-c.tune.LaunchTemperature) >= leastStep {
			out = append(out, withArg(c.args, temperatureFlags, strconv.FormatFloat(t, 'g', -1, 64)))
		}
	}
	return out
}

// tally adds up the rounds with arguments that give the same answers. failed says that they did not run.
func (c comparison) tally(args []string) (sum tally, failed bool) {
	same := answerArgs(args)
	for _, r := range c.checks {
		if !slices.Equal(answerArgs(r.Args), same) {
			continue
		}
		if r.Failure != "" {
			failed = true
			continue
		}
		sum.rounds++
		sum.passed += len(r.Passed)
		sum.asked += len(r.Passed) + len(r.Missed)
	}
	return sum, failed
}

// answerArgs leaves out what only decides how fast the answers come, so the tasks are not done again for a larger batch.
func answerArgs(args []string) []string {
	for _, flags := range [][]string{layerFlags, fitFlags, fitTargetFlags, batchFlags, microBatchFlags, threadFlags, batchThreadFlags, specTypeFlags, draftModelFlags, draftSizeFlags} {
		args = withArg(args, flags, "")
	}
	return args
}

// choice is an option with its score.
type choice struct {
	models.TuneOption
	tally
	// crowds says that it fills the graphics card more than the owner wants, so it is shown and never named the best.
	crowds bool
}

func (c choice) eligible() bool { return c.complete() && !c.crowds }

// options lists the sets of arguments worth comparing, each with the goals it is the best for. The goals are named once the
// tasks were done with the arguments that change no answers, which all others are held against.
func options(t models.ModelTune, known []models.TuneMeasurement, checks []models.TuneCheck) []models.TuneOption {
	c := comparison{climbed(t, known), t, checks}
	if c.args == nil {
		return nil
	}
	var list []choice
	add := func(args []string, seconds float64) {
		if seconds <= 0 || slices.ContainsFunc(list, func(o choice) bool { return slices.Equal(o.Args, args) }) {
			return
		}
		got, _ := c.tally(args)
		o := models.TuneOption{Args: args, Changes: c.changes(args), Seconds: seconds, Faster: c.faster(seconds), Passed: got.passed, Asked: got.asked}
		runs := measurementsOf(known, args)
		list = append(list, choice{o, got, len(runs) > 0 && !c.allows(runs[0])})
	}
	add(c.base, c.baseSeconds)
	add(c.args, c.seconds)
	if lean, _ := c.lean(); lean != nil {
		if runs := measurementsOf(known, lean); len(runs) > 0 {
			add(lean, runs[0].Seconds())
		}
	}
	for _, args := range c.otherTemperatures() {
		if got, _ := c.tally(args); got.complete() {
			add(args, c.seconds)
		}
	}
	nameGoals(list, slices.IndexFunc(list, func(o choice) bool { return slices.Equal(o.Args, c.args) }))
	out := make([]models.TuneOption, 0, len(list))
	for _, o := range list {
		out = append(out, o.TuneOption)
	}
	return out
}

// nameGoals marks the best option for each goal. safe is the one that changes no answers.
func nameGoals(list []choice, safe int) {
	if safe < 0 || !list[safe].complete() || list[safe].passed == 0 {
		return
	}
	fastest := safe
	for i, o := range list {
		if o.eligible() && o.Seconds < list[fastest].Seconds && list[safe].differs(o.tally) <= maybeWorse {
			fastest = i
		}
	}
	keeps := list[fastest].Seconds / balancedShare
	middle := fastest
	if list[safe].Seconds <= keeps {
		middle = safe
	}
	for _, g := range []struct {
		goal models.TuneGoal
		at   int
	}{
		{models.TuneForQuality, bestAnswers(list, safe, math.Inf(1))},
		{models.TuneForBalance, bestAnswers(list, middle, keeps)},
		{models.TuneForPerformance, fastest},
	} {
		list[g.at].Goals = append(list[g.at].Goals, g.goal)
	}
}

// bestAnswers is the option with clearly better answers than the one at from, among those that take no longer than that many seconds; from when there is none.
func bestAnswers(list []choice, from int, seconds float64) int {
	best := from
	for i, o := range list {
		if o.eligible() && o.Seconds <= seconds && o.differs(list[best].tally) > clearlyBetter {
			best = i
		}
	}
	return best
}
