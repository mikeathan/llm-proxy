package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/lab"
	"llm-proxy/internal/core/scriptbuild"
)

type fakeLab struct {
	said []string
	err  error
}

func (f *fakeLab) one(said string) (lab.Experiment, error) {
	f.said = append(f.said, said)
	return lab.Experiment{ID: "e1", Title: "A globe", Purpose: "explain", UpdatedAt: time.Unix(0, 0).UTC(), Versions: []lab.Version{{N: 1, Request: "a globe", State: lab.StateBuilding}}}, f.err
}
func (f *fakeLab) List() []lab.Experiment { e, _ := f.one("list"); return []lab.Experiment{e} }
func (f *fakeLab) Get(id string) (lab.Experiment, *scriptbuild.View, error) {
	e, err := f.one("get " + id)
	return e, &scriptbuild.View{Stage: scriptbuild.StageThinking}, err
}
func (f *fakeLab) Code(id string, _ int) (string, error) {
	_, err := f.one("code " + id)
	return "<p>", err
}
func (f *fakeLab) Written(id string, reply, from int) (scriptbuild.Written, error) {
	_, err := f.one(fmt.Sprintf("written %s %d %d", id, reply, from))
	return scriptbuild.Written{Reply: 1, Text: "<p>"}, err
}
func (f *fakeLab) Picture(id string, n int) ([]byte, error) {
	_, err := f.one(fmt.Sprintf("picture %s %d", id, n))
	return []byte("jpg"), err
}
func (f *fakeLab) SavePicture(id string, n int, sent []byte) error {
	_, err := f.one(fmt.Sprintf("save picture %s %d %s", id, n, sent))
	return err
}
func (f *fakeLab) Create(request, model string, purpose lab.Purpose) (lab.Experiment, error) {
	return f.one("create " + request + " " + model + " " + string(purpose))
}
func (f *fakeLab) Change(id string, _ int, request string, picture []byte) (lab.Experiment, error) {
	return f.one(strings.TrimSpace("change " + id + " " + request + " " + string(picture)))
}
func (f *fakeLab) Fix(id string, _ int, fault lab.Fault) (lab.Experiment, error) {
	return f.one("fix " + id + " " + fault.Name)
}
func (f *fakeLab) ReportFault(id string, version int, fault lab.Fault) error {
	_, err := f.one(fmt.Sprintf("fault %s %d %s %d", id, version, fault.Name, fault.Line))
	return err
}
func (f *fakeLab) Retry(id string) (lab.Experiment, error) { return f.one("retry " + id) }
func (f *fakeLab) Stop(id string) error                    { _, err := f.one("stop " + id); return err }
func (f *fakeLab) Update(id string, edit lab.Edit) (lab.Experiment, error) {
	return f.one("update " + id + " " + *edit.Title)
}
func (f *fakeLab) Delete(id string) error { _, err := f.one("delete " + id); return err }
func (f *fakeLab) DeleteAll() error       { _, err := f.one("delete all"); return err }

func labCall(call http.HandlerFunc, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/?reply=2&from=30", strings.NewReader(body))
	r.SetPathValue(LabIDParam, "e1")
	r.SetPathValue(LabVersionParam, "1")
	w := httptest.NewRecorder()
	call(w, r)
	return w
}

func TestLabHandlers_PassOnWhatWasAsked(t *testing.T) {
	f := &fakeLab{}
	h := NewLabHandlers(f)
	for _, c := range []struct {
		call              http.HandlerFunc
		body, said, holds string
	}{
		{h.List, "", "list", `"experiments":[{"id":"e1","title":"A globe","pinned":false,"purpose":"explain","state":"building"`},
		{h.List, "", "list", `"models":[]`},
		{h.Get, "", "get e1", `"stage":"thinking"`},
		{h.Code, "", "code e1", `"code":`},
		{h.Written, "", "written e1 2 30", `"reply":1,"from":0,"next":0,"text":`},
		{h.Create, `{"request":"a globe","model":"m","purpose":"scene"}`, "create a globe m scene", `"versions":[`},
		{h.Change, `{"from":1,"request":"red"}`, "change e1 red", `"id":"e1"`},
		{h.Change, `{"from":1,"request":"red","picture":"anBn"}`, "change e1 red jpg", `"id":"e1"`},
		{h.Change, `{"from":1,"error":{"name":"TypeError","line":3}}`, "fix e1 TypeError", `"id":"e1"`},
		{h.Retry, "", "retry e1", `"id":"e1"`},
		{h.Fault, `{"name":"TypeError","line":3}`, "fault e1 1 TypeError 3", "noted"},
		{h.Stop, "", "stop e1", "stopped"},
		{h.Picture, "", "picture e1 1", "jpg"},
		{h.SavePicture, "JPG", "save picture e1 1 JPG", "saved"},
		{h.Update, `{"title":"New"}`, "update e1 New", `"id":"e1"`},
		{h.Delete, "", "delete e1", "deleted"},
		{h.DeleteAll, "", "delete all", "deleted"},
	} {
		f.said = nil
		w := labCall(c.call, c.body)
		if w.Code != http.StatusOK || len(f.said) != 1 || f.said[0] != c.said || !strings.Contains(w.Body.String(), c.holds) {
			t.Errorf("%s: %d, %v, %s", c.said, w.Code, f.said, w.Body)
		}
	}
}

func TestLabHandlers_SayWhyInFixedWords(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{{lab.ErrNotFound, 404}, {lab.ErrBusy, 409}, {lab.ErrVersion, 409}, {lab.ErrKept, 409}, {lab.ErrInvalid, 400}, {lab.ErrTitle, 400}, {lab.ErrPurpose, 400}, {lab.ErrPicture, 400}, {errors.New("open /home/someone/x: no"), 500}} {
		h := NewLabHandlers(&fakeLab{err: c.err})
		w := labCall(h.Get, "")
		if w.Code != c.want || strings.Contains(w.Body.String(), "/home/") {
			t.Errorf("%v: %d %s", c.err, w.Code, w.Body)
		}
	}
	h := NewLabHandlers(&fakeLab{})
	for name, call := range map[string]http.HandlerFunc{"create": h.Create, "change": h.Change, "update": h.Update} {
		if w := labCall(call, "{"); w.Code != http.StatusBadRequest {
			t.Errorf("%s with bad JSON: %d", name, w.Code)
		}
	}
	if w := labCall(h.SavePicture, strings.Repeat("x", lab.MaxPictureBytes+1)); w.Code != http.StatusBadRequest {
		t.Errorf("a picture that is too large: %d", w.Code)
	}
	if w := labCall(h.Picture, ""); w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("a picture is sent as %v", w.Header())
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.SetPathValue(LabVersionParam, "x")
	w := httptest.NewRecorder()
	h.Code(w, r)
	if w.Code != http.StatusConflict {
		t.Errorf("a version that is no number: %d", w.Code)
	}
}
