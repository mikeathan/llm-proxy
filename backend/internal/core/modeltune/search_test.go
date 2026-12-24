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
	card     func(args []string) int              // MB left free on the card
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
			if m.card != nil {
				got.CardFreeMB = new(m.card(next))
			}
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

// A card too small for the layers that are set: the model runs once llama-server divides it.
func TestSearchFitsAModelThatDoesNotStart(t *testing.T) {
	seconds := func(args []string, _ int) float64 {
		if slices.Contains(args, "-ngl") || number(args, 16384, "-c") > 8192 {
			return 0
		}
		return 100
	}
	for _, c := range []struct {
		tune models.ModelTune
		want string
	}{
		{models.ModelTune{BaseArgs: []string{"-c", "8192", "-ngl", "99"}, KeepFreeMB: 1024}, "-c 8192 --fit-target 1024"},
		{models.ModelTune{BaseArgs: []string{"-c", "32768", "-ngl", "99"}, ShortContext: 8192}, "-c 8192"},
		{models.ModelTune{BaseArgs: []string{"-c", "32768"}, KeepFreeMB: 1024}, ""}, // the layers are not to blame
	} {
		m := &machine{tune: c.tune, seconds: seconds}
		loads, preset := m.run(t)
		got := ""
		if preset != nil {
			got = strings.Join(preset.Args, " ")
		}
		if got != c.want {
			t.Errorf("%q suggests %q after %q", c.tune.BaseArgs, got, loads)
		}
	}
}

func TestSearchKeepsTheCardFree(t *testing.T) {
	// The more is left free the slower it is, and a larger micro batch takes some of it.
	card := func(args []string) int {
		free := 50
		if !slices.Contains(args, "-ngl") {
			free = number(args, 1024, "--fit-target")
		}
		return free - (number(args, 512, "--ubatch-size")-512)/2
	}
	seconds := func(args []string, _ int) float64 {
		s := 100.0
		if !slices.Contains(args, "-ngl") {
			s = 120
		}
		return s * 512 / float64(number(args, 512, "--ubatch-size"))
	}
	for _, c := range []struct {
		name string
		args []string
		keep int
		want string
	}{
		{"no wish looks only at speed", []string{"-ngl", "99"}, 0, "-ngl 99 --ubatch-size 2048"},
		{"a wish holds although it is slower, for what follows too", []string{"-ngl", "99"}, 4096, "--fit-target 4096 --ubatch-size 1024"},
		{"a fit that was switched off is needed", []string{"-ngl", "99", "--fit", "off"}, 4096, "--fit on --fit-target 4096 --ubatch-size 1024"},
		{"arguments that leave enough stay", []string{"--fit-target", "8192"}, 4096, "--fit-target 8192 --ubatch-size 2048"},
	} {
		m := &machine{tune: models.ModelTune{BaseArgs: c.args, Layers: 40, KeepFreeMB: c.keep}, card: card, seconds: seconds}
		loads, preset := m.run(t)
		if preset == nil || strings.Join(preset.Args, " ") != c.want {
			t.Errorf("%s: suggests %+v after %q", c.name, preset, loads)
		}
	}
	m := &machine{tune: models.ModelTune{BaseArgs: []string{"-ngl", "99"}, KeepFreeMB: 4096}, card: func([]string) int { return 50 }, seconds: seconds}
	if loads, preset := m.run(t); preset != nil || len(loads) != 3 || !climbed(m.tune, m.measured).crowded {
		t.Errorf("nothing leaves enough free: suggests %+v after %q", preset, loads)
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
