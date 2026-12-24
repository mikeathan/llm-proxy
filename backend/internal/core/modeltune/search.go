package modeltune

import (
	"math"
	"slices"
	"strconv"
	"strings"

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
	fitTargetFlags   = []string{"-fitt", "--fit-target"}
	temperatureFlags = []string{"--temperature", "--temp"}
	threadFlags      = []string{"-t", "--threads"}
	batchThreadFlags = []string{"-tb", "--threads-batch"}
	specTypeFlags    = []string{"--spec-type"}
	draftModelFlags  = []string{"-md", "--spec-draft-model", "--model-draft"}
	draftSizeFlags   = []string{"--spec-draft-n-max"}
	defaultBatch     = 2048 // llama-server's own, as is the next
	defaultMicroSize = 512
)

const (
	// leastGain is the smallest share of time saved that counts, when the baseline's own two runs agree better than that.
	leastGain = 0.05
	// baselineRuns is how often the baseline is measured: the difference between the runs is the noise.
	baselineRuns = 2
	// cardSlackMB is how far llama-server's own estimate may miss what is to stay free.
	cardSlackMB   = 256
	minMicroBatch = 128
	maxMicroBatch = 2048
	// ownDrafting is the kind that uses the layers a model file has for it (multi-token prediction).
	ownDrafting = "draft-mtp"
	// defaultDraftSize is llama-server's own; maxDraftSize is where more guesses are mostly wrong ones.
	defaultDraftSize = 3
	maxDraftSize     = 6
)

// changeable are the settings a preset's difference is shown for.
var changeable = []setting{
	{settingContext, contextFlags, ""},
	{settingLayers, layerFlags, ""},
	{"fit", fitFlags, ""},
	{"fit_target", fitTargetFlags, ""},
	{"batch", batchFlags, ""},
	{"micro_batch", microBatchFlags, ""},
	{"cache_keys", cacheKeyFlags, ""},
	{"cache_values", cacheValueFlags, ""},
	{"threads", threadFlags, ""},
	{"batch_threads", batchThreadFlags, ""},
	{"drafting", specTypeFlags, ""},
	{"draft_model", draftModelFlags, ""},
	{"draft_size", draftSizeFlags, ""},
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
	s := &climb{known: known, keepFree: t.KeepFreeMB, base: append([]string{}, t.BaseArgs...)} // never nil, which means nothing here
	s.baseline()
	if t.ShortContext > 0 {
		s.shortenContext(t.ShortContext)
	}
	s.fitOntoCard(t.ShortContext)
	s.leaveCardFree()
	// What can change the speed most comes first, because the time of a quick tune holds about eight loads.
	s.fitLayers(t.Layers)
	s.draft(t.DraftLayers)
	s.setThreads(t.Cores, t.Layers)
	s.growMicroBatch()
	s.sizeDraft()
	s.shrinkMicroBatch()
	return s
}

// climb is one pass over the steps. Each step does nothing once an earlier one still needs a measurement.
type climb struct {
	known []models.TuneMeasurement
	base  []string
	next  []string
	// keepFree is what is to stay free on the graphics card; crowded says that nothing which ran does that.
	keepFree int
	crowded  bool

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

// fitOntoCard is for arguments that set the layers and did not run: the card may be too small for that many, so llama-server divides them.
func (s *climb) fitOntoCard(shortContext int) {
	if s.next != nil || s.args != nil || argValue(s.base, layerFlags) == "" {
		return
	}
	args := s.fitted(s.base)
	if shortContext > 0 {
		args = withArg(args, contextFlags, strconv.Itoa(shortContext))
	}
	if m, ok := s.try(args); ok {
		s.args, s.seconds = args, m.Seconds()
	}
}

// allows reports whether a measurement left enough of the graphics card free. One that says nothing of a card does.
func (s *climb) allows(m models.TuneMeasurement) bool {
	return s.keepFree == 0 || m.CardFreeMB == nil || *m.CardFreeMB >= s.keepFree-cardSlackMB
}

// leaveCardFree hands the split between the card and the main memory to llama-server when the arguments fill the card more than
// the owner wants. That is taken when it runs, whatever its speed.
func (s *climb) leaveCardFree() {
	if s.next != nil || s.args == nil || s.allows(measurementsOf(s.known, s.args)[0]) {
		return
	}
	args := s.fitted(s.args)
	m, ok := s.try(args)
	switch {
	case ok && s.allows(m):
		s.args, s.seconds = args, m.Seconds()
	case s.next == nil:
		s.args, s.crowded = nil, true
	}
}

// fitted leaves the layers to llama-server, which looks at the free memory of the card only for what is not set.
func (s *climb) fitted(args []string) []string {
	args = withArg(args, layerFlags, "")
	if argValue(args, fitFlags) == "off" {
		args = withArg(args, fitFlags, "on")
	}
	if s.keepFree == 0 {
		return args
	}
	return withArg(args, fitTargetFlags, strconv.Itoa(s.keepFree))
}

// fitLayers leaves the number of layers on the graphics processor to llama-server when the arguments hold some back, or when they fill the
// card to the brim: what did not fit is then read from the main memory by the card, which can be slower than leaving it to the processor.
func (s *climb) fitLayers(layers int) {
	set, err := strconv.Atoi(argValue(s.args, layerFlags))
	free, known := s.cardFree()
	full := known && free < cardSlackMB
	if err != nil || set < 0 || set >= layers && !full {
		return
	}
	s.keepIfFaster(s.fitted(s.args))
}

// draft leaves out a drafting that does not pay, or uses the layers the model file has for it. Drafting changes how fast an answer
// comes and not which one. Another kind that the owner chose stays.
func (s *climb) draft(layers int) {
	switch {
	case drafts(s.args):
		s.keepIfFaster(withArg(withArg(s.args, specTypeFlags, ""), draftModelFlags, ""))
	case layers > 0 && argValue(s.args, specTypeFlags) == "":
		s.keepIfFaster(withArg(s.args, specTypeFlags, ownDrafting))
	}
}

// drafts reports whether a model, or layers of the model itself, guess the next words.
func drafts(args []string) bool {
	kind := argValue(args, specTypeFlags)
	return strings.HasPrefix(kind, "draft-") || kind == "" && argValue(args, draftModelFlags) != ""
}

// sizeDraft guesses more words at a time while that helps, or fewer when it does not.
func (s *climb) sizeDraft() {
	if !drafts(s.args) {
		return
	}
	size := argNumber(s.args, draftSizeFlags)
	if size <= 0 {
		size = defaultDraftSize
	}
	sized := func(n int) bool { return s.keepIfFaster(withArg(s.args, draftSizeFlags, strconv.Itoa(n))) }
	grew := false
	for n := size + 1; n <= maxDraftSize && sized(n); n++ {
		grew = true
	}
	for n := size - 1; !grew && n >= 1 && sized(n); n-- {
	}
}

// setThreads tries one thread for each real core, or fewer when that is what there is: the memory is often what holds the processor up.
// It says nothing of a model that is on the card as a whole.
func (s *climb) setThreads(cores, layers int) {
	if cores <= 0 || s.onCard(layers) {
		return
	}
	threads := cores
	if set := argNumber(s.args, threadFlags); set <= 0 || set == cores {
		threads = cores * 3 / 4
	}
	if threads < 1 {
		return
	}
	args := withArg(s.args, threadFlags, strconv.Itoa(threads))
	if argValue(args, batchThreadFlags) != "" {
		args = withArg(args, batchThreadFlags, strconv.Itoa(threads))
	}
	s.keepIfFaster(args)
}

// onCard reports whether all layers are on a card that had room for them.
func (s *climb) onCard(layers int) bool {
	free, known := s.cardFree()
	return known && free >= cardSlackMB && layers > 0 && argNumber(s.args, layerFlags) >= layers
}

// cardFree is what the best arguments so far left free on the card.
func (s *climb) cardFree() (mb int, known bool) {
	if s.args == nil {
		return 0, false
	}
	runs := measurementsOf(s.known, s.args)
	if len(runs) == 0 || runs[0].CardFreeMB == nil {
		return 0, false
	}
	return *runs[0].CardFreeMB, true
}

func (s *climb) microBatch() int {
	if size := argNumber(s.args, microBatchFlags); size > 0 {
		return size
	}
	return defaultMicroSize
}

// growMicroBatch doubles the micro batch while that helps.
func (s *climb) growMicroBatch() {
	for n := s.microBatch() * 2; n <= maxMicroBatch && s.keepIfFaster(withMicroBatch(s.args, n)); n *= 2 {
	}
}

// shrinkMicroBatch halves it while that helps, when doubling did not.
func (s *climb) shrinkMicroBatch() {
	if argValue(s.args, microBatchFlags) != argValue(s.base, microBatchFlags) {
		return
	}
	for n := s.microBatch() / 2; n >= minMicroBatch && s.keepIfFaster(withMicroBatch(s.args, n)); n /= 2 {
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
	if !ok || !s.allows(m) || m.Seconds() >= s.seconds*(1-s.margin) {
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
