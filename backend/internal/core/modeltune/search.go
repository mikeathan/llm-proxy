package modeltune

import (
	"math"
	"slices"
	"strconv"

	"llm-proxy/models"
)

// The arguments a tune may change.
var (
	contextFlags     = []string{"-c", "--ctx-size"}
	layerFlags       = []string{"-ngl", "--gpu-layers", "--n-gpu-layers"}
	batchFlags       = []string{"-b", "--batch-size"}
	microBatchFlags  = []string{"-ub", "--ubatch-size"}
	parallelFlags    = []string{"-np", "--parallel"}
	cacheKeyFlags    = []string{"-ctk", "--cache-type-k"}
	cacheValueFlags  = []string{"-ctv", "--cache-type-v"}
	flashFlags       = []string{"-fa", "--flash-attn"}
	fitFlags         = []string{"-fit", "--fit"}
	temperatureFlags = []string{"--temperature", "--temp"}
	defaultBatch     = 2048 // llama-server's own, as is the next
	defaultMicroSize = 512
)

const (
	// leastGain is the smallest share of time saved that counts, when the baseline's own two runs agree better than that.
	leastGain = 0.05
	// baselineRuns is how often the baseline is measured: the difference between the runs is the noise.
	baselineRuns  = 2
	minMicroBatch = 128
	maxMicroBatch = 2048
)

// changeable are the settings a preset's difference is shown for.
var changeable = []setting{
	{settingContext, contextFlags, ""},
	{settingLayers, layerFlags, ""},
	{"batch", batchFlags, ""},
	{"micro_batch", microBatchFlags, ""},
	{"cache_keys", cacheKeyFlags, ""},
	{"cache_values", cacheValueFlags, ""},
	{settingTemperature, temperatureFlags, ""},
}

// search looks at what was measured and returns the arguments to load next, or nil when there is nothing left to try,
// with the best found so far (nil when that is the baseline, or nothing ran). It changes one setting at a time, and
// it holds no state: the same measurements always lead to the same next step, so a tune goes on where it was cut off.
func search(t models.ModelTune, known []models.TuneMeasurement) (next []string, best *models.TunePreset) {
	s := climbed(t, known)
	return s.next, s.preset()
}

func climbed(t models.ModelTune, known []models.TuneMeasurement) *climb {
	s := &climb{known: known, base: append([]string{}, t.BaseArgs...)} // never nil, which means nothing here
	s.baseline()
	if t.ShortContext > 0 {
		s.shortenContext(t.ShortContext)
	}
	s.fitLayers(t.Layers)
	s.sizeMicroBatch()
	return s
}

// climb is one pass over the steps. Each step does nothing once an earlier one still needs a measurement.
type climb struct {
	known []models.TuneMeasurement
	base  []string
	next  []string

	args    []string // the best so far, nil when nothing ran yet
	seconds float64
	// baseSeconds is the baseline's own time, 0 when it did not run.
	baseSeconds float64
	margin      float64
}

func (s *climb) baseline() {
	s.margin = leastGain
	runs := measurementsOf(s.known, s.base)
	if failed(runs) {
		return
	}
	if len(runs) < baselineRuns {
		s.next = s.base
	}
	if len(runs) == 0 {
		return
	}
	first, last := runs[0].Seconds(), runs[len(runs)-1].Seconds()
	s.margin = max(leastGain, math.Abs(first-last)/min(first, last))
	s.baseSeconds = (first + last) / 2
	s.args, s.seconds = s.base, s.baseSeconds
}

// shortenContext is for a baseline whose context does not fit the memory: a shorter one is taken when it runs, whatever its speed.
func (s *climb) shortenContext(tokens int) {
	args := withArg(s.base, contextFlags, strconv.Itoa(tokens))
	if m, ok := s.try(args); ok {
		s.args, s.seconds = args, m.Seconds()
	}
}

// fitLayers leaves the number of layers on the graphics processor to llama-server when the arguments hold some back.
func (s *climb) fitLayers(layers int) {
	set, err := strconv.Atoi(argValue(s.args, layerFlags))
	if err != nil || set < 0 || set >= layers {
		return
	}
	s.keepIfFaster(withArg(s.args, layerFlags, ""))
}

// sizeMicroBatch doubles the micro batch while that helps, or halves it when doubling does not.
func (s *climb) sizeMicroBatch() {
	size, err := strconv.Atoi(argValue(s.args, microBatchFlags))
	if err != nil || size <= 0 {
		size = defaultMicroSize
	}
	grew := false
	for n := size * 2; n <= maxMicroBatch && s.keepIfFaster(withMicroBatch(s.args, n)); n *= 2 {
		grew = true
	}
	for n := size / 2; !grew && n >= minMicroBatch && s.keepIfFaster(withMicroBatch(s.args, n)); n /= 2 {
	}
}

func withMicroBatch(args []string, n int) []string {
	batch, err := strconv.Atoi(argValue(args, batchFlags))
	if err != nil {
		batch = defaultBatch
	}
	if batch < n { // the micro batch is a part of the batch
		args = withArg(args, batchFlags, strconv.Itoa(n))
	}
	return withArg(args, microBatchFlags, strconv.Itoa(n))
}

func (s *climb) keepIfFaster(args []string) bool {
	if s.args == nil {
		return false // nothing ran that it could be better than
	}
	m, ok := s.try(args)
	if !ok || m.Seconds() >= s.seconds*(1-s.margin) {
		return false
	}
	s.args, s.seconds = args, m.Seconds()
	return true
}

// try is the measurement of these arguments. ok is false when they did not run, and when they are still to be measured.
func (s *climb) try(args []string) (models.TuneMeasurement, bool) {
	if s.next != nil {
		return models.TuneMeasurement{}, false
	}
	runs := measurementsOf(s.known, args)
	if len(runs) == 0 {
		s.next = args
	}
	if len(runs) == 0 || failed(runs) {
		return models.TuneMeasurement{}, false
	}
	return runs[0], true
}

func (s *climb) preset() *models.TunePreset {
	if s.args == nil || slices.Equal(s.args, s.base) {
		return nil
	}
	return &models.TunePreset{Args: s.args, Changes: s.changes(s.args), Faster: s.faster(s.seconds)}
}

// changes is what differs from the arguments the tune began with.
func (s *climb) changes(args []string) []models.TuneChange {
	var out []models.TuneChange
	for _, c := range changeable {
		if from, to := argValue(s.base, c.flags), argValue(args, c.flags); from != to {
			out = append(out, models.TuneChange{Setting: c.id, From: from, To: to})
		}
	}
	return out
}

// faster is the share of the baseline's time that is saved, 0 when the baseline did not run.
func (s *climb) faster(seconds float64) float64 {
	if s.baseSeconds <= 0 {
		return 0
	}
	return 1 - seconds/s.baseSeconds
}

func failed(runs []models.TuneMeasurement) bool {
	return slices.ContainsFunc(runs, func(m models.TuneMeasurement) bool { return m.Failure != "" })
}

func measurementsOf(known []models.TuneMeasurement, args []string) []models.TuneMeasurement {
	var out []models.TuneMeasurement
	for _, m := range known {
		if slices.Equal(m.Args, args) {
			out = append(out, m)
		}
	}
	return out
}

// withArg sets one argument and leaves the others where they are: in its place when it is there, else at the end. An
// empty value takes it out.
func withArg(args, flags []string, value string) []string {
	out := make([]string, 0, len(args)+2)
	last := lastFlag(args, flags)
	for i := 0; i < len(args); i++ {
		if !slices.Contains(flags, args[i]) {
			out = append(out, args[i])
			continue
		}
		if i == last && value != "" {
			out = append(out, args[i], value)
		}
		i++ // the value it had
	}
	if last < 0 && value != "" {
		out = append(out, flags[len(flags)-1], value)
	}
	return out
}
