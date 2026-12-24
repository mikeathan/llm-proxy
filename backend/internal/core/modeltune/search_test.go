package modeltune

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"llm-proxy/models"
)

// machine answers a search with made-up speeds: seconds for the arguments it is given, by how often they were measured.
type machine struct {
	tune     models.ModelTune
	seconds  func(args []string, run int) float64 // 0 is a load that fails
	measured []models.TuneMeasurement
}

// run follows the search to its end and returns the arguments of every load.
func (m *machine) run(t *testing.T) ([]string, *models.TunePreset) {
	t.Helper()
	var loads []string
	for range 20 {
		next, preset := search(m.tune, m.measured)
		if next == nil {
			return loads, preset
		}
		loads = append(loads, strings.Join(next, " "))
		runs := len(measurementsOf(m.measured, next))
		got := models.TuneMeasurement{Args: next}
		if s := m.seconds(next, runs); s > 0 {
			got.Points = []models.TunePoint{{Seconds: s}}
		} else {
			got.Failure = "it did not start"
		}
		m.measured = append(m.measured, got)
	}
	t.Fatalf("the search does not end: %q", loads)
	return nil, nil
}

func number(args []string, fallback int, flags ...string) int {
	if n, err := strconv.Atoi(argValue(args, flags)); err == nil {
		return n
	}
	return fallback
}

func TestSearch(t *testing.T) {
	flat := func([]string, int) float64 { return 100 }
	bigBatches := func(args []string, _ int) float64 {
		return map[int]float64{256: 130, 512: 100, 1024: 80, 2048: 60}[number(args, 512, "-ub", "--ubatch-size")]
	}
	cases := []struct {
		name    string
		tune    models.ModelTune
		seconds func([]string, int) float64
		want    string // the arguments suggested, "" for none
		changes string
	}{
		{"nothing is better than what is set", models.ModelTune{BaseArgs: []string{"--jinja"}}, flat, "", ""},
		{"larger batches help", models.ModelTune{BaseArgs: []string{"--jinja"}}, bigBatches,
			"--jinja --ubatch-size 2048", "micro_batch::2048"},
		{"a model without arguments", models.ModelTune{}, bigBatches, "--ubatch-size 2048", "micro_batch::2048"},
		{"the batch grows with it when it is smaller", models.ModelTune{BaseArgs: []string{"-b", "512"}}, bigBatches,
			"-b 2048 --ubatch-size 2048", "batch:512:2048,micro_batch::2048"},
		{"smaller batches help", models.ModelTune{BaseArgs: []string{"-ub", "1024"}}, func(args []string, _ int) float64 {
			return float64(number(args, 512, "-ub"))
		}, "-ub 128", "micro_batch:1024:128"},
		{"a gain within the noise of the baseline is no gain", models.ModelTune{BaseArgs: []string{"--jinja"}}, func(args []string, run int) float64 {
			if slices.Contains(args, "--ubatch-size") {
				return 88
			}
			return []float64{100, 80}[run]
		}, "", ""},
		{"a context that does not fit is shortened", models.ModelTune{BaseArgs: []string{"-c", "262144"}, ShortContext: 65536}, func(args []string, _ int) float64 {
			if number(args, 0, "-c") > 65536 {
				return 0
			}
			return 100
		}, "-c 65536", "context:262144:65536"},
		{"layers held back are given to llama-server to fit", models.ModelTune{BaseArgs: []string{"-ngl", "10"}, Layers: 40}, func(args []string, _ int) float64 {
			if slices.Contains(args, "-ngl") {
				return 100
			}
			return 50
		}, "", "gpu_layers:10:"},
		{"nothing runs", models.ModelTune{BaseArgs: []string{"--jinja"}}, func([]string, int) float64 { return 0 }, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &machine{tune: c.tune, seconds: c.seconds}
			loads, preset := m.run(t)
			got, changes := "", ""
			if preset != nil {
				got = strings.Join(preset.Args, " ")
				var parts []string
				for _, ch := range preset.Changes {
					parts = append(parts, ch.Setting+":"+ch.From+":"+ch.To)
				}
				changes = strings.Join(parts, ",")
			}
			if got != c.want || changes != c.changes {
				t.Fatalf("suggests %q (%s), want %q (%s); loads %q", got, changes, c.want, c.changes, loads)
			}
		})
	}
}

// A search is told what is known and asks only for what is missing, so one cut off anywhere ends the same way.
func TestSearchGoesOnFromWhatIsKnown(t *testing.T) {
	seconds := func(args []string, _ int) float64 { return 2000 / float64(number(args, 512, "--ubatch-size")) }
	whole := &machine{tune: models.ModelTune{BaseArgs: []string{"--jinja"}}, seconds: seconds}
	loads, preset := whole.run(t)
	nothing := &machine{tune: whole.tune, seconds: func([]string, int) float64 { return 0 }}
	if loads, _ := nothing.run(t); len(loads) != 1 {
		t.Errorf("a baseline that does not run is followed by %q", loads[1:])
	}
	for cut := range whole.measured {
		rest := &machine{tune: whole.tune, seconds: seconds, measured: slices.Clone(whole.measured[:cut])}
		more, again := rest.run(t)
		if !slices.Equal(more, loads[cut:]) || !slices.Equal(again.Args, preset.Args) {
			t.Fatalf("cut after %d: then loads %q and suggests %q", cut, more, again.Args)
		}
	}
}
