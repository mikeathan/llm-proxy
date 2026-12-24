package modelhub

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"llm-proxy/models"
)

// Quality is how much of the original model a file keeps, judged by its size: the bits it spends per parameter. The publisher's label
// (Q4_K_M and so on) is shown beside it but never read, because a file name is not metadata (Constitution III.1).
type Quality string

const (
	QualityUnknown Quality = ""
	QualityLow     Quality = "low"
	QualityFair    Quality = "fair"
	QualityGood    Quality = "good"
	QualityHigh    Quality = "high"
	QualityFull    Quality = "full"
)

// Bits per parameter where each quality begins. A common 4-bit file spends 4.5 to 5, an 8-bit one 8.5, an original 16.
const (
	fairFromBits     = 3.0
	goodFromBits     = 4.4
	highFromBits     = 6.0
	fullFromBits     = 9.0
	saneBits         = 40.0 // more than this and the parameter count is not this file's
	helperBelowBits  = 1.0  // no whole model is this small: a vision or draft part
	recommendMaxBits = 5.2  // above this a file grows faster than its answers improve
	bitsPerByte      = 8
)

// Fit is whether a model of this size runs on this computer.
type Fit string

const (
	FitUnknown Fit = ""
	// FitGPU: all of it fits in the graphics memory, so it is fast.
	FitGPU Fit = "gpu"
	// FitShared: it runs partly from the main memory, so it is slower.
	FitShared Fit = "shared"
	// FitTooBig: it needs more memory than the computer has.
	FitTooBig Fit = "too_big"
)

// Memory is what this computer can hold a model in, in bytes; zero is not known.
type Memory struct {
	GPUBytes int64 `json:"gpu_bytes"`
	// SharedBytes is what the GPU and the main memory hold together, less what the system itself needs.
	SharedBytes int64 `json:"shared_bytes"`
}

// A running model needs its file's size plus the conversation it holds.
const (
	contextReserve    = 1 << 30
	workingShareRatio = 0.05
)

func needBytes(size int64) int64 {
	return size + int64(float64(size)*workingShareRatio) + contextReserve
}

// Fit judges a model file of this size. It is a hint and never refuses anything: the context size and the arguments decide the rest.
func (m Memory) Fit(size int64) Fit {
	need := needBytes(size)
	switch {
	case m.SharedBytes <= 0:
		return FitUnknown
	case need <= m.GPUBytes:
		return FitGPU
	case need <= m.SharedBytes:
		return FitShared
	}
	return FitTooBig
}

// Choice is one thing to download from a repository: a model file, or a model split over several files that belong together.
type Choice struct {
	// ID is the path of its first file; a download asks for the choice by it.
	ID        string                     `json:"id"`
	Label     string                     `json:"label"`
	Files     []models.ModelDownloadFile `json:"files"`
	SizeBytes int64                      `json:"size_bytes"`
	// NeedBytes is about how much memory it takes when it runs.
	NeedBytes   int64   `json:"need_bytes,omitempty"`
	Quality     Quality `json:"quality,omitempty"`
	Fit         Fit     `json:"fit,omitempty"`
	Recommended bool    `json:"recommended,omitempty"`
	// Helper is a part another model uses (vision, draft, calibration), not a model by itself.
	Helper bool `json:"helper,omitempty"`
	// Downloaded says the model folder already holds a file of this name.
	Downloaded bool `json:"downloaded,omitempty"`
}

// splitName is llama.cpp's fixed name for the parts of a split model: name-00001-of-00003.gguf.
var splitName = regexp.MustCompile(`(?i)^(.+)-(\d{5})-of-(\d{5})\.gguf$`)

// SplitPart reads the number of a split model's part and the name its parts share; ok is false for a file that is not a part.
func SplitPart(filename string) (base string, first, ok bool) {
	m := splitName.FindStringSubmatch(filename)
	if m == nil {
		return "", false, false
	}
	return m[1] + "-of-" + m[3], m[2] == "00001", true
}

// buildChoices groups a repository's files into what a person can pick, smallest first, and marks the one that suits this computer.
func buildChoices(files []models.ModelDownloadFile, parameters int64, mem Memory) []Choice {
	byKey := map[string]*Choice{}
	var keys []string
	for _, f := range files {
		key := f.Path
		if base, _, ok := SplitPart(path.Base(f.Path)); ok {
			key = path.Join(path.Dir(f.Path), base)
		}
		c := byKey[key]
		if c == nil {
			c = &Choice{}
			byKey[key] = c
			keys = append(keys, key)
		}
		c.Files = append(c.Files, f)
		c.SizeBytes += f.SizeBytes
	}
	out := make([]Choice, 0, len(keys))
	for _, key := range keys {
		c := byKey[key]
		slices.SortFunc(c.Files, func(a, b models.ModelDownloadFile) int { return strings.Compare(a.Path, b.Path) })
		c.ID = c.Files[0].Path
		bits := bitsPerParameter(c.SizeBytes, parameters)
		c.Helper = isHelper(c.ID, bits)
		if !c.Helper {
			c.Quality, c.Fit, c.NeedBytes = qualityOf(bits), mem.Fit(c.SizeBytes), needBytes(c.SizeBytes)
		}
		out = append(out, *c)
	}
	slices.SortStableFunc(out, func(a, b Choice) int { return cmp.Compare(a.SizeBytes, b.SizeBytes) })
	labelChoices(out)
	if i := recommended(out, parameters); i >= 0 {
		out[i].Recommended = true
	}
	return out
}

// bitsPerParameter is zero when it cannot be worked out.
func bitsPerParameter(size, parameters int64) float64 {
	if parameters <= 0 {
		return 0
	}
	bits := float64(size) * bitsPerByte / float64(parameters)
	if bits > saneBits {
		return 0
	}
	return bits
}

func qualityOf(bits float64) Quality {
	switch {
	case bits <= 0:
		return QualityUnknown
	case bits < fairFromBits:
		return QualityLow
	case bits < goodFromBits:
		return QualityFair
	case bits < highFromBits:
		return QualityGood
	case bits < fullFromBits:
		return QualityHigh
	}
	return QualityFull
}

// helperNames are the names llama.cpp's own tools give the parts that go with a model.
var helperNames = []string{"mmproj", "imatrix"}

const draftPrefix = "mtp-"

func isHelper(p string, bits float64) bool {
	name := strings.ToLower(path.Base(p))
	if strings.HasPrefix(name, draftPrefix) || slices.ContainsFunc(helperNames, func(h string) bool { return strings.Contains(name, h) }) {
		return true
	}
	return bits > 0 && bits < helperBelowBits
}

// recommended is the index of the choice to suggest: the largest file of good quality that runs from the graphics memory, else the largest
// that runs at all; with no such file, the largest of fair quality that runs. It is -1 when nothing can be suggested honestly.
func recommended(choices []Choice, parameters int64) int {
	best := func(fits func(Fit) bool, quality Quality) int {
		found := -1
		for i, c := range choices { // smallest first, so the last that qualifies is the largest
			if !c.Helper && c.Quality == quality && fits(c.Fit) && bitsPerParameter(c.SizeBytes, parameters) <= recommendMaxBits {
				found = i
			}
		}
		return found
	}
	onGPU := func(f Fit) bool { return f == FitGPU }
	runs := func(f Fit) bool { return f == FitGPU || f == FitShared }
	for _, i := range []int{best(onGPU, QualityGood), best(runs, QualityGood), best(runs, QualityFair)} {
		if i >= 0 {
			return i
		}
	}
	return -1
}

// labelChoices gives each choice a short label: its file name without what every model file in the repository starts with. It is only a
// shorter way to show the publisher's own name.
func labelChoices(choices []Choice) {
	names := make([]string, len(choices))
	var models []string
	for i, c := range choices {
		names[i] = plainName(c.ID)
		if !c.Helper {
			models = append(models, names[i])
		}
	}
	prefix := sharedPrefix(models)
	for i := range choices {
		choices[i].Label = names[i]
		if short := strings.TrimPrefix(names[i], prefix); !choices[i].Helper && short != "" {
			choices[i].Label = short
		}
	}
}

func plainName(p string) string {
	name := path.Base(p)
	if m := splitName.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return name[:len(name)-len(path.Ext(name))]
}

// sharedPrefix is what all names start with, cut back to the last "-" or "." so that a label never starts in the middle of a word.
func sharedPrefix(names []string) string {
	if len(names) == 0 {
		return ""
	}
	prefix := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	return prefix[:strings.LastIndexAny(prefix, "-.")+1]
}
