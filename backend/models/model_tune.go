package models

import (
	"slices"
	"time"
)

// ModelTuneState is where a tune of a local model stands.
type ModelTuneState string

const (
	// ModelTuneWaiting: not measuring now, because a model is in use or was a moment ago. It goes on by itself.
	ModelTuneWaiting ModelTuneState = "waiting"
	ModelTuneRunning ModelTuneState = "running"
	ModelTuneDone    ModelTuneState = "done"
	ModelTuneStopped ModelTuneState = "stopped"
	ModelTuneFailed  ModelTuneState = "failed"
)

// Active reports whether the tune still has work to do.
func (s ModelTuneState) Active() bool { return s == ModelTuneWaiting || s == ModelTuneRunning }

// TuneSubject is what a measurement is true for: this model file, on this computer, with this llama.cpp build.
type TuneSubject struct {
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	ModTime   time.Time `json:"mod_time"`
	Computer  string    `json:"computer"`
	Build     string    `json:"build"`
	// Environment is a digest of the variables the server is started with; their values can be secrets.
	Environment string `json:"environment,omitempty"`
}

// Equal compares the times as instants: a stored one has lost its location.
func (s TuneSubject) Equal(o TuneSubject) bool {
	sameTime := s.ModTime.Equal(o.ModTime)
	s.ModTime, o.ModTime = time.Time{}, time.Time{}
	return sameTime && s == o
}

// TunePoint is one question: how fast a chat of this length was read, and how fast the answer to it was written.
type TunePoint struct {
	PromptTokens   int     `json:"prompt_tokens"`
	ReadPerSecond  float64 `json:"read_per_second"`
	WritePerSecond float64 `json:"write_per_second"`
	Seconds        float64 `json:"seconds"`
}

// TuneMeasurement is one load of a model with these arguments. Failure says why there are no points.
type TuneMeasurement struct {
	Model   string      `json:"model"`
	Subject TuneSubject `json:"subject"`
	Args    []string    `json:"args"`
	// Questions is the version of the speed questions; speeds of different ones cannot be compared.
	Questions int `json:"questions,omitempty"`
	// Lengths are the chat lengths that were asked for; only measurements of the same lengths can be compared.
	Lengths  []int     `json:"lengths"`
	At       time.Time `json:"at"`
	Context  int       `json:"context,omitempty"`
	MemoryMB int       `json:"memory_mb,omitempty"`
	// CardFreeMB is what was left free on the graphics card with the model loaded; nil when there is no card that can be read.
	CardFreeMB *int `json:"card_free_mb,omitempty"`
	// BusyPercent is how busy the processor was with other programs just before the load.
	BusyPercent float64     `json:"busy_percent,omitempty"`
	Points      []TunePoint `json:"points,omitempty"`
	Failure     string      `json:"failure,omitempty"`
}

// Seconds is the time all questions took. Every measurement of the same lengths did the same work.
func (m TuneMeasurement) Seconds() float64 {
	total := 0.0
	for _, p := range m.Points {
		total += p.Seconds
	}
	return total
}

// TuneChange is one setting a preset changes; an empty value is llama-server's own choice.
type TuneChange struct {
	Setting string `json:"setting"`
	From    string `json:"from"`
	To      string `json:"to"`
}

// TunePreset is what a tune suggests. It is never applied by itself.
type TunePreset struct {
	Args    []string     `json:"args"`
	Changes []TuneChange `json:"changes"`
	// Faster is the share of the time saved against the arguments the tune began with; 0 when those did not run, and
	// below 0 when it takes longer, which only a wish for free card memory makes it do.
	Faster float64 `json:"faster"`
}

// TuneKind is how far a tune goes.
type TuneKind string

const (
	// ModelTuneQuick looks for the fastest arguments that fit and do not change the answers.
	ModelTuneQuick TuneKind = "quick"
	// ModelTuneFull goes on with settings that can change the answers, and checks those with tasks.
	ModelTuneFull TuneKind = "full"
)

// TuneStep is what a tune is busy with.
type TuneStep string

const (
	TuneMeasuresSpeed TuneStep = "speed"
	TuneChecksAnswers TuneStep = "answers"
)

// TuneCheck is one round of the quality tasks with these arguments. Failure says why there was no round.
type TuneCheck struct {
	Model   string      `json:"model"`
	Subject TuneSubject `json:"subject"`
	Args    []string    `json:"args"`
	// Set is the version of the tasks, and Temperature the one the app sends with each question (0 for none). Rounds
	// that differ in either cannot be compared.
	Set         int       `json:"set"`
	Temperature float64   `json:"temperature,omitempty"`
	At          time.Time `json:"at"`
	Passed      []string  `json:"passed,omitempty"`
	Missed      []string  `json:"missed,omitempty"`
	Failure     string    `json:"failure,omitempty"`
}

// TuneGoal is what the owner wants most of a model.
type TuneGoal string

const (
	TuneForQuality     TuneGoal = "quality"
	TuneForBalance     TuneGoal = "balanced"
	TuneForPerformance TuneGoal = "performance"
)

// TuneOption is one set of arguments worth comparing: its speed, its answers, and the goals it is the best choice for.
type TuneOption struct {
	Args    []string     `json:"args"`
	Changes []TuneChange `json:"changes"`
	// Seconds is the time the speed questions took.
	Seconds float64 `json:"seconds"`
	Faster  float64 `json:"faster"`
	// Passed of Asked tasks were done right; Asked is 0 while the answers are not checked.
	Passed int        `json:"passed"`
	Asked  int        `json:"asked"`
	Goals  []TuneGoal `json:"goals,omitempty"`
}

// ModelTune is one tune of a model: what it began with, how far it is, and what it suggests.
type ModelTune struct {
	Model        string         `json:"model"`
	Kind         TuneKind       `json:"kind"`
	State        ModelTuneState `json:"state"`
	Reason       string         `json:"reason,omitempty"`
	StartedAt    time.Time      `json:"started_at"`
	EndedAt      time.Time      `json:"ended_at,omitzero"`
	LimitMinutes int            `json:"limit_minutes"`
	// KeepFreeMB is what the owner wants left free on the graphics card; 0 is no wish.
	KeepFreeMB int `json:"keep_free_mb"`
	// SpentSeconds is the time it had the model; waiting does not count.
	SpentSeconds float64     `json:"spent_seconds"`
	Subject      TuneSubject `json:"subject"`
	// BaseArgs are the arguments it began with, the recorded baseline and the way back.
	BaseArgs         []string `json:"base_args"`
	BaseFromDefaults bool     `json:"base_from_defaults,omitempty"`
	Prepared         bool     `json:"prepared,omitempty"`
	Lengths          []int    `json:"lengths,omitempty"`
	Layers           int      `json:"layers,omitempty"`
	// DraftLayers is how many layers the model file has for drafting its own next words; 0 when it cannot.
	DraftLayers int `json:"draft_layers,omitempty"`
	// Cores is how many real cores the processor has; 0 when that is not known.
	Cores int `json:"cores,omitempty"`
	// ContextRoom is the longest context the free memory held when the tune began.
	ContextRoom int `json:"context_room,omitempty"`
	// ShortContext is the context to use because the baseline's does not fit; 0 when it fits.
	ShortContext int `json:"short_context,omitempty"`
	// Step is what it is busy with while it runs.
	Step TuneStep `json:"step,omitempty"`
	// Trying are the arguments that step is about.
	Trying []string `json:"trying,omitempty"`
	// Temperature is the one saved for the model in the app, which is sent with every question; 0 for none.
	Temperature float64 `json:"temperature,omitempty"`
	// LaunchTemperature is what holds without that: of the arguments, the model file or llama-server.
	LaunchTemperature float64 `json:"launch_temperature,omitempty"`
	// Preset is the fastest found that does not change the answers.
	Preset  *TunePreset  `json:"preset,omitempty"`
	Options []TuneOption `json:"options,omitempty"`
}

// ModelTunes is everything kept: the last tune of each model, all measurements and all rounds of tasks.
type ModelTunes struct {
	Tunes        []ModelTune       `json:"tunes"`
	Measurements []TuneMeasurement `json:"measurements"`
	Checks       []TuneCheck       `json:"checks,omitempty"`
}

// Clone copies the lists, so a reader never shares them with the tune that goes on.
func (t ModelTunes) Clone() ModelTunes {
	return ModelTunes{Tunes: slices.Clone(t.Tunes), Measurements: slices.Clone(t.Measurements), Checks: slices.Clone(t.Checks)}
}
