package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"llm-proxy/internal/core/lab"
	"llm-proxy/internal/core/scriptbuild"
)

// Path parameters of the Lab's routes.
const (
	LabIDParam      = "experiment"
	LabVersionParam = "version"
)

// maxLabBody is far above the longest request, in any script.
const maxLabBody = 1 << 16

// maxLabChange leaves room for the picture that may come with a change, which is a third longer as text.
const maxLabChange = maxLabBody + lab.MaxPictureBytes*4/3

// Experiments are the owner's experiments: *lab.Service.
type Experiments interface {
	List() []lab.Experiment
	Get(id string) (lab.Experiment, *scriptbuild.View, error)
	Code(id string, version int) (string, error)
	Written(id string, reply, from int) (scriptbuild.Written, error)
	Create(request, model string, purpose lab.Purpose) (lab.Experiment, error)
	Change(id string, from int, request string, picture []byte) (lab.Experiment, error)
	Fix(id string, from int, fault lab.Fault) (lab.Experiment, error)
	ReportFault(id string, version int, fault lab.Fault) error
	Retry(id string) (lab.Experiment, error)
	Stop(id string) error
	Update(id string, edit lab.Edit) (lab.Experiment, error)
	Picture(id string, version int) ([]byte, error)
	SavePicture(id string, version int, sent []byte) error
	Delete(id string) error
	DeleteAll() error
}

// LabHandlers serve /admin/api/lab/experiments (ADR-0188). None of them takes code: a page is only ever what a build finished.
type LabHandlers struct{ experiments Experiments }

func NewLabHandlers(experiments Experiments) *LabHandlers {
	return &LabHandlers{experiments: experiments}
}

// labBrief is an experiment in the list.
type labBrief struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Pinned    bool        `json:"pinned"`
	Purpose   lab.Purpose `json:"purpose,omitempty"`
	State     lab.State   `json:"state"`
	UpdatedAt time.Time   `json:"updated_at"`
	// Picture is the version whose picture stands for it, 0 for none.
	Picture int `json:"picture,omitempty"`
}

// labView is an experiment that is open, with how far its build has got while one runs.
type labView struct {
	lab.Experiment
	Build *scriptbuild.View `json:"build,omitempty"`
}

// labStatus is the status of each reason the Lab gives.
var labStatus = []struct {
	is     error
	status int
}{
	{lab.ErrNotFound, http.StatusNotFound},
	{lab.ErrVersion, http.StatusConflict},
	{lab.ErrBusy, http.StatusConflict},
	{lab.ErrKept, http.StatusConflict},
	{lab.ErrInvalid, http.StatusBadRequest},
	{lab.ErrTitle, http.StatusBadRequest},
	{lab.ErrPurpose, http.StatusBadRequest},
	{lab.ErrPicture, http.StatusBadRequest},
}

func labFailed(w http.ResponseWriter, err error) {
	for _, known := range labStatus {
		if errors.Is(err, known.is) {
			writeJSONError(w, known.status, known.is.Error())
			return
		}
	}
	writeJSONError(w, http.StatusInternalServerError, "the experiment could not be read or saved on this computer")
}

func labAnswer(w http.ResponseWriter, value any, err error) {
	if err != nil {
		labFailed(w, err)
		return
	}
	respondJSON(w, value)
}

func readLabBody(w http.ResponseWriter, r *http.Request, into any) bool {
	return readLabBodyOf(w, r, into, maxLabBody)
}

func readLabBodyOf(w http.ResponseWriter, r *http.Request, into any, most int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(into); err != nil {
		writeJSONError(w, http.StatusBadRequest, "the request is not valid JSON")
		return false
	}
	return true
}

// List answers with every experiment, the last changed first, without their versions, and with what each model took for all of them.
func (h *LabHandlers) List(w http.ResponseWriter, _ *http.Request) {
	briefs := []labBrief{}
	all := h.experiments.List()
	for _, e := range all {
		briefs = append(briefs, labBrief{ID: e.ID, Title: e.Title, Pinned: e.Pinned, Purpose: e.Purpose, State: e.State(), UpdatedAt: e.UpdatedAt, Picture: lab.PictureOf(e)})
	}
	respondJSON(w, map[string]any{"experiments": briefs, "models": lab.ModelTotals(all)})
}

// Get answers with one experiment and its versions, without code.
func (h *LabHandlers) Get(w http.ResponseWriter, r *http.Request) {
	e, build, err := h.experiments.Get(r.PathValue(LabIDParam))
	labAnswer(w, labView{Experiment: e, Build: build}, err)
}

// Code answers with the page of one finished version.
func (h *LabHandlers) Code(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue(LabVersionParam))
	if err != nil {
		labFailed(w, lab.ErrVersion)
		return
	}
	code, err := h.experiments.Code(r.PathValue(LabIDParam), n)
	labAnswer(w, map[string]string{"code": code}, err)
}

// Fault notes the error a finished page stopped with: {"name", "line"}.
func (h *LabHandlers) Fault(w http.ResponseWriter, r *http.Request) {
	var fault lab.Fault
	if !readLabBody(w, r, &fault) {
		return
	}
	n, _ := strconv.Atoi(r.PathValue(LabVersionParam))
	labAnswer(w, map[string]bool{"noted": true}, h.experiments.ReportFault(r.PathValue(LabIDParam), n, fault))
}

// Picture answers with the small picture of a version. A version never changes once it is finished, so a browser may keep it.
func (h *LabHandlers) Picture(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.PathValue(LabVersionParam))
	picture, err := h.experiments.Picture(r.PathValue(LabIDParam), n)
	if err != nil {
		labFailed(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(picture)
}

// SavePicture keeps the picture the owner's browser took of a version: the body is a small JPEG.
func (h *LabHandlers) SavePicture(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.PathValue(LabVersionParam))
	sent, err := io.ReadAll(http.MaxBytesReader(w, r.Body, lab.MaxPictureBytes))
	if err != nil {
		labFailed(w, lab.ErrPicture)
		return
	}
	labAnswer(w, map[string]bool{"saved": true}, h.experiments.SavePicture(r.PathValue(LabIDParam), n, sent))
}

// Written answers with what the model has written so far of the build that runs, after the place ("reply", "from") the reader holds. A place that is not a
// number is the start.
func (h *LabHandlers) Written(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	reply, _ := strconv.Atoi(q.Get("reply"))
	from, _ := strconv.Atoi(q.Get("from"))
	written, err := h.experiments.Written(r.PathValue(LabIDParam), reply, from)
	labAnswer(w, written, err)
}

// Create starts an experiment: {"request", "model", "purpose"}. Without a model it is the one chosen for the assistant, and without a purpose the model
// that writes it finds one in the request.
func (h *LabHandlers) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Request string      `json:"request"`
		Model   string      `json:"model"`
		Purpose lab.Purpose `json:"purpose"`
	}
	if !readLabBody(w, r, &body) {
		return
	}
	e, err := h.experiments.Create(body.Request, body.Model, body.Purpose)
	labAnswer(w, labView{Experiment: e}, err)
}

// Change starts a new version from the finished one "from": in the owner's words ("request"), with the picture
// they chose to send ("picture", a JPEG in base64), or to mend the error its page stopped with ("error").
func (h *LabHandlers) Change(w http.ResponseWriter, r *http.Request) {
	var body struct {
		From    int        `json:"from"`
		Request string     `json:"request"`
		Error   *lab.Fault `json:"error"`
		Picture []byte     `json:"picture"`
	}
	if !readLabBodyOf(w, r, &body, maxLabChange) {
		return
	}
	id := r.PathValue(LabIDParam)
	var e lab.Experiment
	var err error
	if body.Error != nil {
		e, err = h.experiments.Fix(id, body.From, *body.Error)
	} else {
		e, err = h.experiments.Change(id, body.From, body.Request, body.Picture)
	}
	labAnswer(w, labView{Experiment: e}, err)
}

// Retry asks again for what the last version failed at.
func (h *LabHandlers) Retry(w http.ResponseWriter, r *http.Request) {
	e, err := h.experiments.Retry(r.PathValue(LabIDParam))
	labAnswer(w, labView{Experiment: e}, err)
}

// Stop ends the build that runs; the experiment stays.
func (h *LabHandlers) Stop(w http.ResponseWriter, r *http.Request) {
	labAnswer(w, map[string]bool{"stopped": true}, h.experiments.Stop(r.PathValue(LabIDParam)))
}

// Update renames, pins or sets what it is for: {"title", "pinned", "purpose"}, each may be left out.
func (h *LabHandlers) Update(w http.ResponseWriter, r *http.Request) {
	var edit lab.Edit
	if !readLabBody(w, r, &edit) {
		return
	}
	e, err := h.experiments.Update(r.PathValue(LabIDParam), edit)
	labAnswer(w, labView{Experiment: e}, err)
}

// Delete removes one experiment with all its versions.
func (h *LabHandlers) Delete(w http.ResponseWriter, r *http.Request) {
	labAnswer(w, map[string]bool{"deleted": true}, h.experiments.Delete(r.PathValue(LabIDParam)))
}

// DeleteAll removes every experiment.
func (h *LabHandlers) DeleteAll(w http.ResponseWriter, _ *http.Request) {
	labAnswer(w, map[string]bool{"deleted": true}, h.experiments.DeleteAll())
}
