package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"llm-proxy/internal/core/llm/metadata"
	"llm-proxy/internal/core/modelhub"
	"llm-proxy/internal/platform/logging"
)

// ModelCatalog searches the model hub. *modelhub.Catalog satisfies it.
type ModelCatalog interface {
	Search(ctx context.Context, ask modelhub.Query) (modelhub.Found, error)
}

// ModelDownloads is the part of the download manager the handlers use. *modelhub.Downloads satisfies it.
type ModelDownloads interface {
	Details(ctx context.Context, id modelhub.RepoID, mem modelhub.Memory) (modelhub.RepoDetails, error)
	List() []modelhub.Download
	Start(ctx context.Context, repo modelhub.RepoID, choiceID string) (modelhub.Download, error)
	Pause(id string) error
	Resume(id string) (modelhub.Download, error)
	Remove(id string) error
	PauseAll()
	ResumeAll() error
	ClearFinished()
	Delete(id string, inUse func(path string) bool) error
	FinishedPath(id string) (string, error)
}

// ModelHubAccount connects the owner's Hugging Face account. *modelhub.Account satisfies it.
type ModelHubAccount interface {
	Status(ctx context.Context) modelhub.AccountStatus
	Connect(ctx context.Context, token string) (modelhub.AccountStatus, error)
	Disconnect() error
}

// ModelHubDeps are what the "Find models" tab reads and does.
type ModelHubDeps struct {
	Catalog   ModelCatalog
	Downloads ModelDownloads
	Hub       ModelHubAccount
	// InUse reports whether one of the owner's models runs from the file.
	InUse func(path string) bool
	// Limit is how many bytes a second a download may take (0: no limit); SetGentle switches the limit on or off and keeps the choice.
	Limit     func() int64
	SetGentle func(gentle bool) error
	// Folder looks at the model folder, and Memory at what this computer can run.
	Folder func() modelhub.Folder
	Memory func() modelhub.Memory
	// Account is the name of the account the service runs as, for the words about a folder it may not write to.
	Account string
}

// ModelHubHandlers serve Models, Find models: searching Hugging Face for GGUF models and downloading them into the model folder. They
// are operator actions behind the admin sign-in like the rest of the admin API. A caller names a repository and one of its files; it can
// never give an address, a size, a checksum or a place on the disk.
type ModelHubHandlers struct{ deps ModelHubDeps }

func NewModelHubHandlers(deps ModelHubDeps) *ModelHubHandlers { return &ModelHubHandlers{deps: deps} }

type modelHubOverview struct {
	Folder  modelhub.Folder `json:"folder"`
	Memory  modelhub.Memory `json:"memory"`
	Limits  modelhub.Limits `json:"limits"`
	Account string          `json:"account,omitempty"`
}

// Overview says whether models can be saved, how much room there is, and what this computer can run.
func (h *ModelHubHandlers) Overview(w http.ResponseWriter, _ *http.Request) {
	memory := h.deps.Memory()
	respondJSON(w, modelHubOverview{Folder: h.deps.Folder(), Memory: memory, Limits: memory.Limits(), Account: h.deps.Account})
}

// Search lists models: `?q=` words, a name or a pasted link (empty for all), `&sort=downloads|trending|updated`, `&limit=`,
// `&open=true` for only those that need no account, `&kind=` for what they do (modelhub.Kind) and `&size=` for how large they are
// (modelhub.Size). A word that is not on the list sets no condition.
func (h *ModelHubHandlers) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit")) // not a number is the default
	found, err := h.deps.Catalog.Search(r.Context(), modelhub.Query{
		Words: q.Get("q"), Sort: modelhub.Sort(q.Get("sort")), Limit: limit, Open: q.Get("open") == "true",
		Kind: modelhub.Kind(q.Get("kind")), Size: modelhub.Size(q.Get("size")), Memory: h.deps.Memory(),
	})
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	respondJSON(w, found)
}

// Repo describes one model and the files it offers: `?id=owner/name`.
func (h *ModelHubHandlers) Repo(w http.ResponseWriter, r *http.Request) {
	id, err := modelhub.ParseRepoID(r.URL.Query().Get("id"))
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	details, err := h.deps.Downloads.Details(r.Context(), id, h.deps.Memory())
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	respondJSON(w, details)
}

// List reports every download and its progress.
func (h *ModelHubHandlers) List(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, map[string]any{"downloads": h.deps.Downloads.List()})
}

// Start queues a download and answers at once; the screen follows it with List.
func (h *ModelHubHandlers) Start(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo   string `json:"repo"`
		Choice string `json:"choice"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	id, err := modelhub.ParseRepoID(req.Repo)
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	d, err := h.deps.Downloads.Start(r.Context(), id, req.Choice)
	h.answerQueued(w, d, err)
}

// Resume queues a stopped or failed download again.
func (h *ModelHubHandlers) Resume(w http.ResponseWriter, r *http.Request) {
	d, err := h.deps.Downloads.Resume(r.PathValue("id"))
	h.answerQueued(w, d, err)
}

func (h *ModelHubHandlers) answerQueued(w http.ResponseWriter, d modelhub.Download, err error) {
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(d)
}

// Pause stops a download and keeps what has arrived.
func (h *ModelHubHandlers) Pause(w http.ResponseWriter, r *http.Request) {
	h.answerList(w, h.deps.Downloads.Pause(r.PathValue("id")))
}

// Remove takes a download off the list. What an unfinished one has fetched is deleted; a finished model stays in the folder.
func (h *ModelHubHandlers) Remove(w http.ResponseWriter, r *http.Request) {
	h.answerList(w, h.deps.Downloads.Remove(r.PathValue("id")))
}

func (h *ModelHubHandlers) answerList(w http.ResponseWriter, err error) {
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	respondJSON(w, map[string]any{"downloads": h.deps.Downloads.List()})
}

// PauseAll stops every download that waits or runs.
func (h *ModelHubHandlers) PauseAll(w http.ResponseWriter, _ *http.Request) {
	h.deps.Downloads.PauseAll()
	h.answerList(w, nil)
}

// ResumeAll queues every stopped or failed download again.
func (h *ModelHubHandlers) ResumeAll(w http.ResponseWriter, _ *http.Request) {
	h.answerList(w, h.deps.Downloads.ResumeAll())
}

type downloadSpeed struct {
	Gentle bool `json:"gentle"`
	// GentleBytesPerSecond is what the limit is when it is on.
	GentleBytesPerSecond int64 `json:"gentle_bytes_per_second"`
}

// Speed says whether downloads leave room for the other devices on the network.
func (h *ModelHubHandlers) Speed(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, downloadSpeed{Gentle: h.deps.Limit() > 0, GentleBytesPerSecond: modelhub.GentleBytesPerSecond})
}

// SetSpeed switches the limit on or off, also for the download that is running: `{"gentle": true}`.
func (h *ModelHubHandlers) SetSpeed(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Gentle *bool `json:"gentle"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.Gentle == nil {
		respondError(w, http.StatusBadRequest, "gentle is true or false")
		return
	}
	if err := h.deps.SetGentle(*req.Gentle); err != nil {
		logging.Error("the download speed could not be saved", "error", err.Error())
		respondError(w, http.StatusInternalServerError, "the choice could not be saved; the server log says why")
		return
	}
	h.Speed(w, r)
}

// ClearFinished takes the finished downloads off the list; their models stay in the folder.
func (h *ModelHubHandlers) ClearFinished(w http.ResponseWriter, _ *http.Request) {
	h.deps.Downloads.ClearFinished()
	h.answerList(w, nil)
}

// DeleteModel deletes the files of a finished download from the model folder, unless one of the owner's models runs from them.
func (h *ModelHubHandlers) DeleteModel(w http.ResponseWriter, r *http.Request) {
	h.answerList(w, h.deps.Downloads.Delete(r.PathValue("id"), h.deps.InUse))
}

// AccountStatus says which Hugging Face account is connected; the token is never answered.
func (h *ModelHubHandlers) AccountStatus(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, h.deps.Hub.Status(r.Context()))
}

// Connect tries an access token and keeps it, encrypted, when Hugging Face accepts it.
func (h *ModelHubHandlers) Connect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	status, err := h.deps.Hub.Connect(r.Context(), req.Token)
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	respondJSON(w, status)
}

// Disconnect deletes the access token.
func (h *ModelHubHandlers) Disconnect(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Hub.Disconnect(); err != nil {
		refuseModelHub(w, err)
		return
	}
	respondJSON(w, h.deps.Hub.Status(r.Context()))
}

// Model reads a finished download's file, in the shape of a file found in the model folder, so that it can be added as a model.
func (h *ModelHubHandlers) Model(w http.ResponseWriter, r *http.Request) {
	path, err := h.deps.Downloads.FinishedPath(r.PathValue("id"))
	if err != nil {
		refuseModelHub(w, err)
		return
	}
	respondJSON(w, describeModelFile(r.Context(), metadata.NewGGUFScanner(), path))
}

// modelHubStatus is the HTTP status of each refusal.
var modelHubStatus = map[error]int{
	modelhub.ErrBadRepo:     http.StatusBadRequest,
	modelhub.ErrNotFound:    http.StatusNotFound,
	modelhub.ErrNoChoice:    http.StatusNotFound,
	modelhub.ErrNoDownload:  http.StatusNotFound,
	modelhub.ErrTokenShape:  http.StatusBadRequest,
	modelhub.ErrGated:       http.StatusConflict,
	modelhub.ErrSignIn:      http.StatusConflict,
	modelhub.ErrToken:       http.StatusConflict, // never a 401: that would sign the owner out of this application
	modelhub.ErrInUse:       http.StatusConflict,
	modelhub.ErrBusy:        http.StatusConflict,
	modelhub.ErrHave:        http.StatusConflict,
	modelhub.ErrTooMany:     http.StatusConflict,
	modelhub.ErrNotNow:      http.StatusConflict,
	modelhub.ErrNoSpace:     http.StatusConflict,
	modelhub.ErrBlocked:     http.StatusConflict,
	modelhub.ErrNotReady:    http.StatusServiceUnavailable,
	modelhub.ErrSlowDown:    http.StatusServiceUnavailable,
	modelhub.ErrUnreachable: http.StatusBadGateway,
}

// refuseModelHub answers with the plain sentence of a known refusal; anything else is logged and said in general words.
func refuseModelHub(w http.ResponseWriter, err error) {
	var folder *modelhub.FolderError
	if errors.As(err, &folder) {
		writeJSONError(w, http.StatusConflict, folder.Error())
		return
	}
	for known, status := range modelHubStatus {
		if errors.Is(err, known) {
			writeJSONError(w, status, known.Error())
			return
		}
	}
	logging.Error("model hub request failed", "error", err.Error())
	writeJSONError(w, http.StatusInternalServerError, "that did not work; the server log says why")
}
