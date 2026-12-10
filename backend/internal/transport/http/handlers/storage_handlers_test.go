package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/platform/backup"
	"llm-proxy/internal/platform/datausage"
)

func TestStorageHandlers_AnswersTheReportOrAFixedError(t *testing.T) {
	h := NewStorageHandlers(func(context.Context) (datausage.Report, error) {
		return datausage.Report{Rows: []datausage.Row{{ID: "runs", Bytes: 5}}, Total: 5, Level: datausage.LevelOK}, nil
	})
	rr := httptest.NewRecorder()
	h.Get(rr, httptest.NewRequest(http.MethodGet, "/admin/api/system/storage", nil))
	var got datausage.Report
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &got) != nil || got.Total != 5 || got.Rows[0].ID != "runs" {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
	h = NewStorageHandlers(func(context.Context) (datausage.Report, error) {
		return datausage.Report{}, errors.New("/secret/path: denied")
	})
	rr = httptest.NewRecorder()
	h.Get(rr, httptest.NewRequest(http.MethodGet, "/admin/api/system/storage", nil))
	if rr.Code != http.StatusInternalServerError || !json.Valid(rr.Body.Bytes()) || string(rr.Body.Bytes()) == "" || containsPath(rr.Body.String()) {
		t.Errorf("%d %s: a failure says a fixed thing, never the path", rr.Code, rr.Body.String())
	}
}

func containsPath(s string) bool {
	for i := 0; i+7 <= len(s); i++ {
		if s[i:i+7] == "/secret" {
			return true
		}
	}
	return false
}

func TestStorageHandlers_RestoreRefusalsSayFixedWords(t *testing.T) {
	cases := []struct {
		err    error
		status int
		want   string
	}{
		{fmt.Errorf("/data/meta/x: %w", backup.ErrUnsafeEntry), http.StatusBadRequest, backup.ErrUnsafeEntry.Error()},
		{fmt.Errorf("%w: orchestrator.db", backup.ErrDamaged), http.StatusBadRequest, backup.ErrDamaged.Error()},
		{backup.ErrTooLarge, http.StatusRequestEntityTooLarge, msgRestoreTooLarge},
		{&http.MaxBytesError{Limit: 1}, http.StatusRequestEntityTooLarge, msgRestoreTooLarge},
		{errors.New("/secret/disk full"), http.StatusInternalServerError, msgRestoreFailed},
	}
	for _, tc := range cases {
		h := NewStorageHandlers(nil).WithBackup(BackupSource{
			Stage:     func(context.Context, io.Reader) (backup.Summary, error) { return backup.Summary{}, tc.err },
			MaxUpload: 1 << 20,
		})
		rr := httptest.NewRecorder()
		h.Restore(rr, httptest.NewRequest(http.MethodPost, "/admin/api/system/restore", strings.NewReader("x")))
		var body map[string]string
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		if rr.Code != tc.status || body["error"] != tc.want {
			t.Errorf("%v → %d %q, want %d %q", tc.err, rr.Code, body["error"], tc.status, tc.want)
		}
	}
}

func TestStorageHandlers_BackupIsAnAttachment(t *testing.T) {
	when := time.Date(2026, 12, 9, 20, 15, 0, 0, time.UTC)
	h := NewStorageHandlers(nil).WithBackup(BackupSource{
		Write:      func(_ context.Context, w io.Writer) error { _, err := w.Write([]byte("gz")); return err },
		TimeSource: func() time.Time { return when },
	})
	rr := httptest.NewRecorder()
	h.Backup(rr, httptest.NewRequest(http.MethodPost, "/admin/api/system/backup", nil))
	if rr.Code != http.StatusOK || rr.Body.String() != "gz" {
		t.Fatalf("%d %q", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Content-Disposition"); got != `attachment; filename="llm-proxy-backup-20261209-2015.tar.gz"` {
		t.Errorf("Content-Disposition = %q", got)
	}
}

func TestStorageHandlers_BackupFailureAbortsTheDownload(t *testing.T) {
	h := NewStorageHandlers(nil).WithBackup(BackupSource{
		Write: func(context.Context, io.Writer) error { return errors.New("disk") },
	})
	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Fatalf("recover = %v, want http.ErrAbortHandler so the client never keeps a short file", r)
		}
	}()
	h.Backup(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/admin/api/system/backup", nil))
}

func TestStorageHandlers_PendingRestore(t *testing.T) {
	h := NewStorageHandlers(nil).WithBackup(BackupSource{
		Pending: func() (backup.Summary, bool) { return backup.Summary{Files: 3}, true },
	})
	rr := httptest.NewRecorder()
	h.PendingRestore(rr, httptest.NewRequest(http.MethodGet, "/admin/api/system/restore", nil))
	if !strings.Contains(rr.Body.String(), `"pending":true`) || !strings.Contains(rr.Body.String(), `"files":3`) {
		t.Fatalf("%s", rr.Body.String())
	}
}
