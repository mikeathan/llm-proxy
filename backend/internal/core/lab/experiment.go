// Package lab keeps the owner's experiments (ADR-0188): pages with 3D visuals, simulations and other things to try, each written by the one build service
// (core/scriptbuild) from a request, changed by further requests, and kept until the owner deletes it. It never runs one: the owner's browser does, in the
// closed frame of the widgets, and only a version that a build finished.
package lab

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"llm-proxy/models"
)

const (
	// MaxVersions is how many versions one experiment keeps; the oldest go first. There is no limit on how many experiments there are.
	MaxVersions = 30
	// MaxTitleRunes is the longest title.
	MaxTitleRunes = 80
)

// Errors a caller tells apart.
var (
	ErrNotFound = errors.New("that experiment is not there")
	// ErrVersion: the version is not there, or it has no code to start from.
	ErrVersion = errors.New("that version has nothing to start from")
	// ErrBusy: a build is under way, here or for a widget or a script.
	ErrBusy    = errors.New("another build is running: try again when it is done")
	ErrInvalid = errors.New("the request is empty or too long")
	ErrTitle   = errors.New("a title is 1 to 80 characters")
	ErrPurpose = errors.New("that is no category of the Lab")
	// ErrKept: the last version did not fail, so there is nothing to try again.
	ErrKept = errors.New("the last version did not fail")
	// ErrPicture: what was sent is no small JPEG.
	ErrPicture = errors.New("that is no small picture")
)

// PictureOf is the version whose picture stands for an experiment: the newest finished one, 0 when that has none.
func PictureOf(e Experiment) int {
	n := newestReady(&e)
	if v, _ := versionOf(&e, n); !v.Picture {
		return 0
	}
	return n
}

// State, Purpose, Version, Fault and Experiment are the Lab's data (models/lab.go); what may be done with an experiment is here.
type (
	State      = models.LabState
	Purpose    = models.LabPurpose
	Version    = models.LabVersion
	Fault      = models.LabFault
	Experiment = models.LabExperiment
)

const (
	StateBuilding = models.LabBuilding
	StateReady    = models.LabReady
	StateFailed   = models.LabFailed
)

// interrupted is what a version says whose build ended with the service.
const interrupted = "The service was restarted before this was finished. Try again."

func last(e *Experiment) *Version { return &e.Versions[len(e.Versions)-1] }

func versionOf(e *Experiment, n int) (Version, bool) {
	i := slices.IndexFunc(e.Versions, func(v Version) bool { return v.N == n })
	if i < 0 {
		return Version{}, false
	}
	return e.Versions[i], true
}

// begin adds the version a build was started for and returns the numbers of those that made room for it. The newest finished one stays whatever its age, so
// that many failed tries never leave an experiment with nothing to show.
func begin(e *Experiment, v Version) (dropped []int) {
	v.N, v.State = 1, StateBuilding
	if len(e.Versions) > 0 {
		v.N = last(e).N + 1
	}
	e.Versions, e.UpdatedAt = append(e.Versions, v), v.At
	for len(e.Versions) > MaxVersions {
		i := slices.IndexFunc(e.Versions, func(v Version) bool { return v.N != newestReady(e) })
		dropped = append(dropped, e.Versions[i].N)
		e.Versions = slices.Delete(e.Versions, i, i+1)
	}
	return dropped
}

// newestReady is the number of the last finished version, 0 for none.
func newestReady(e *Experiment) int {
	for _, v := range slices.Backward(e.Versions) {
		if v.State == StateReady {
			return v.N
		}
	}
	return 0
}

// settle records what came of version n.
func settle(e *Experiment, n int, at time.Time, apply func(*Version)) {
	for i := range e.Versions {
		if v := &e.Versions[i]; v.N == n {
			v.Build = ""
			apply(v)
			e.UpdatedAt = at
		}
	}
}

// interrupt settles a build that ended with the service; it says whether there was one.
func interrupt(e *Experiment) bool {
	if len(e.Versions) == 0 || last(e).State != StateBuilding {
		return false
	}
	settle(e, last(e).N, e.UpdatedAt, func(v *Version) { v.State, v.Sentence = StateFailed, interrupted })
	return true
}

// clone is a copy whose versions are its own, so that what is handed out never changes under its reader.
func clone(e *Experiment) Experiment {
	out := *e
	out.Versions = slices.Clone(e.Versions)
	return out
}

func cleanTitle(title string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title)), " ")
}

// titleOf is a title made from a request: its first words, cut between two of them.
func titleOf(request string) string {
	title := cleanTitle(request)
	r := []rune(title)
	if len(r) <= MaxTitleRunes {
		return title
	}
	cut := string(r[:MaxTitleRunes-1])
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return cut + "…"
}
