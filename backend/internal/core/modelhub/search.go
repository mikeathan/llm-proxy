package modelhub

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Kind is what a model is for, in this program's words. The hub's own words (pipeline tags) are many and often missing.
type Kind string

const (
	KindUnknown    Kind = ""
	KindChat       Kind = "chat"
	KindVision     Kind = "vision" // chats, and reads pictures
	KindTranscribe Kind = "transcribe"
	KindSpeak      Kind = "speak"
	KindImage      Kind = "image"
	KindVideo      Kind = "video"
	KindEmbed      Kind = "embed"
)

// kindSearch is the one condition the hub is asked for each kind. Two pipeline tags at once find nothing (asked on 2026-12-24), and a chat
// model is found by the tag the hub itself gives to a model with a chat template, because many have no pipeline tag.
var kindSearch = map[Kind]struct{ key, value string }{
	KindChat:       {"filter", conversationalTag},
	KindVision:     {"pipeline_tag", "image-text-to-text"},
	KindTranscribe: {"pipeline_tag", "automatic-speech-recognition"},
	KindSpeak:      {"pipeline_tag", "text-to-speech"},
	KindImage:      {"pipeline_tag", "text-to-image"},
	KindVideo:      {"pipeline_tag", "text-to-video"},
	KindEmbed:      {"pipeline_tag", "feature-extraction"},
}

const conversationalTag = "conversational"

// taskKind reads the hub's pipeline tags.
var taskKind = map[string]Kind{
	"text-generation": KindChat, "text2text-generation": KindChat, "conversational": KindChat, "audio-text-to-text": KindChat,
	"image-text-to-text": KindVision, "any-to-any": KindVision, "video-text-to-text": KindVision,
	"automatic-speech-recognition": KindTranscribe,
	"text-to-speech":               KindSpeak, "text-to-audio": KindSpeak,
	"text-to-image": KindImage, "image-to-image": KindImage, "image-text-to-image": KindImage,
	"text-to-video": KindVideo, "image-to-video": KindVideo, "image-text-to-video": KindVideo,
	"feature-extraction": KindEmbed, "sentence-similarity": KindEmbed,
}

func kindOf(task string, tags []string) Kind {
	if k := taskKind[task]; k != KindUnknown {
		return k
	}
	if task == "" && slices.Contains(tags, conversationalTag) {
		return KindChat
	}
	return KindUnknown
}

// chats reports whether llama-server can hold a conversation with a model of this kind.
func (k Kind) chats() bool { return k == KindChat || k == KindVision }

// Size narrows a search to models of a size, or to what this computer can hold.
type Size string

const (
	SizeAny    Size = ""
	SizeGPU    Size = "gpu"    // held by the graphics memory alone
	SizeMemory Size = "memory" // held by this computer at all
	SizeSmall  Size = "small"
	SizeMedium Size = "medium"
	SizeLarge  Size = "large"
	SizeHuge   Size = "huge"
)

const billion = 1_000_000_000

// Where the sizes begin and end, in parameters.
const (
	mediumFrom = 4 * billion
	largeFrom  = 15 * billion
	hugeFrom   = 40 * billion
)

// commonBits is what the usual 4-bit file (Q4_K_M) spends per parameter: the file most people take, and near what is suggested here.
const commonBits = 4.8

// aboutBytes estimates the usual 4-bit file of a model with this many parameters.
func aboutBytes(parameters int64) int64 { return int64(float64(parameters) * commonBits / bitsPerByte) }

// Limits is the largest model, in parameters, whose usual 4-bit file this computer can hold; zero is none or not known.
type Limits struct {
	GPUParameters    int64 `json:"gpu_parameters"`
	SharedParameters int64 `json:"shared_parameters"`
}

func (m Memory) Limits() Limits {
	return Limits{GPUParameters: largest(m.GPUBytes), SharedParameters: largest(m.SharedBytes)}
}

// largest turns Memory.Need around.
func largest(memory int64) int64 {
	file := float64(memory-contextReserve) / (1 + workingShareRatio)
	return max(0, int64(file*bitsPerByte/commonBits))
}

// bounds are the fewest and the most parameters of a size; most is zero for no limit. ok is false when the size sets no condition: it is
// not one of the list, or what this computer holds is not known.
func (s Size) bounds(m Memory) (fewest, most int64, ok bool) {
	limits := m.Limits()
	switch s {
	case SizeGPU:
		return 0, limits.GPUParameters, limits.GPUParameters > 0
	case SizeMemory:
		return 0, limits.SharedParameters, limits.SharedParameters > 0
	case SizeSmall:
		return 0, mediumFrom, true
	case SizeMedium:
		return mediumFrom, largeFrom, true
	case SizeLarge:
		return largeFrom, hugeFrom, true
	case SizeHuge:
		return hugeFrom, 0, true
	}
	return 0, 0, false
}

// Query is what to look for. The zero value lists the whole hub, the most downloaded first.
type Query struct {
	// Words are a name or a pasted link to a model.
	Words string
	Sort  Sort
	Limit int
	// Open leaves out the models whose publisher asks for an account and accepted terms.
	Open bool
	Kind Kind
	Size Size
	// Memory is what each model found is judged against.
	Memory Memory
}

// Found is what a search answers.
type Found struct {
	Models []Repo `json:"models"`
	// More: the hub has more than were asked for. The number answered does not say it, because some are left out.
	More bool `json:"more"`
}

// Search lists GGUF repositories. No words lists the whole hub in the order asked for; a pasted link finds the model it points at.
func (c *Catalog) Search(ctx context.Context, ask Query) (Found, error) {
	ask = ask.plain()
	var wire []wireRepo
	header, err := c.get(ctx, c.base+"/api/models?"+ask.values().Encode(), &wire)
	if err != nil {
		return Found{}, err
	}
	out := make([]Repo, 0, len(wire))
	for _, w := range wire {
		if _, err := ParseRepoID(w.ID); err != nil {
			continue
		}
		if r := w.repo().judged(ask.Memory); ask.takes(r) {
			out = append(out, r)
		}
	}
	return Found{Models: out, More: ask.Limit < maxResults && nextPage(header.Get("Link"), c.base) != ""}, nil
}

// plain fills in what was left out. A pasted link names one model, so no other condition may hide it.
func (q Query) plain() Query {
	if !q.Sort.Valid() {
		q.Sort = SortDownloads
	}
	if q.Limit <= 0 {
		q.Limit = defaultResults
	}
	q.Limit = min(q.Limit, maxResults)
	q.Words = strings.TrimSpace(q.Words)
	if len(q.Words) > maxQueryLen {
		q.Words = strings.ToValidUTF8(q.Words[:maxQueryLen], "")
	}
	if id, ok := repoFromLink(q.Words); ok {
		q.Words, q.Open, q.Kind, q.Size = id.String(), false, KindUnknown, SizeAny
	}
	return q
}

// values is the question in the hub's words.
func (q Query) values() url.Values {
	v := expand(repoFields...)
	v.Set("filter", "gguf")
	v.Set("sort", hubSort[q.Sort])
	v.Set("limit", strconv.Itoa(q.Limit))
	if q.Words != "" {
		v.Set("search", q.Words)
	}
	if q.Open {
		v.Set("gated", "false")
	}
	if k, ok := kindSearch[q.Kind]; ok {
		v.Add(k.key, k.value) // beside the format's own filter: both must hold
	}
	if fewest, most, ok := q.Size.bounds(q.Memory); ok {
		v.Set("num_parameters", parameterRange(fewest, most))
	}
	return v
}

func parameterRange(fewest, most int64) string {
	if most == 0 {
		return fmt.Sprintf("min:%d", fewest)
	}
	return fmt.Sprintf("min:%d,max:%d", fewest, most)
}

// takes drops what the hub's own conditions let through: speech recognition models that carry the chat tag, and, when a size is asked for,
// models whose size is not known (the hub measured a small part of them).
func (q Query) takes(r Repo) bool {
	if q.Kind == KindChat && !r.Kind.chats() {
		return false
	}
	_, _, sized := q.Size.bounds(q.Memory)
	return !sized || r.Parameters > 0
}

// judged adds about how large the usual file is and whether it runs here. Only for what llama-server runs: whether a picture or speech
// model works is up to another program.
func (r Repo) judged(m Memory) Repo {
	if r.Parameters <= 0 || !(r.Kind.chats() || r.Kind == KindEmbed) {
		return r
	}
	r.AboutBytes = aboutBytes(r.Parameters)
	r.Fit = m.Fit(r.AboutBytes)
	return r
}

// A chat template that handles tools or thinking names them. Only that is read from it; the text itself goes nowhere.
func templateNames(template []byte, words ...string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return bytes.Contains(template, []byte(w)) })
}
