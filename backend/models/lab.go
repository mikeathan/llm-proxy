package models

import "time"

// LabState is where a version is.
type LabState string

const (
	LabBuilding LabState = "building"
	LabReady    LabState = "ready"
	LabFailed   LabState = "failed"
)

// LabPurpose is what an experiment is for, which decides how its page is written: a scene is rich, an explanation is clear.
type LabPurpose string

const (
	// LabAuto leaves it to the model that writes the page. Experiments from before there were purposes have it too.
	LabAuto    LabPurpose = ""
	LabScene   LabPurpose = "scene"
	LabExplain LabPurpose = "explain"
	LabCode    LabPurpose = "code"
)

// Valid says whether p is one of the purposes above.
func (p LabPurpose) Valid() bool {
	switch p {
	case LabAuto, LabScene, LabExplain, LabCode:
		return true
	}
	return false
}

// LabVersion is one request and what came of it. Its code is kept apart, so that a list never reads any.
type LabVersion struct {
	N int `json:"n"`
	// Request is what was asked, in the owner's words; empty for a fix.
	Request string `json:"request,omitempty"`
	// Fix is the error this version was asked to mend.
	Fix *LabFault `json:"fix,omitempty"`
	// From is the version it changes, 0 for one written from nothing.
	From int `json:"from,omitempty"`
	// Seen says that the model was shown a picture of the version it changes. The picture itself is not kept.
	Seen  bool      `json:"seen,omitempty"`
	State LabState  `json:"state"`
	At    time.Time `json:"at"`
	// Build is the id of the build while it runs.
	Build string `json:"build,omitempty"`
	// Sentence says why it failed and Reason is the model's own line about what it cannot do. Detail is what may be wrong with one that is ready, or how far
	// one that failed had got. All three are shown as text only.
	Sentence string `json:"sentence,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Detail   string `json:"detail,omitempty"`
	// Use is what it took of its model; none while it is built, when no model answered, and for one from before this was counted (2026-12-27).
	Use *BuildUse `json:"use,omitempty"`
	// Picture says that there is a small picture of it, which the owner's browser took when it first showed it.
	Picture bool `json:"picture,omitempty"`
}

// LabFault is where the page of an experiment stopped, as the browser reports it: the kind of error and the line of its script, never the error's own words.
type LabFault struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

// LabExperiment is one of the owner's experiments. It is the root of its versions: they are changed only through it.
type LabExperiment struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Pinned bool   `json:"pinned,omitempty"`
	// Model is the model that writes it, "" for the one the owner chose for the assistant.
	Model string `json:"model,omitempty"`
	// Purpose holds for every version that is built from now on.
	Purpose   LabPurpose   `json:"purpose,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
	Versions  []LabVersion `json:"versions"`
}

// State is the last version's; an experiment always has one.
func (e LabExperiment) State() LabState { return e.Versions[len(e.Versions)-1].State }
