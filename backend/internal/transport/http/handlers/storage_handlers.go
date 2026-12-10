package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"llm-proxy/internal/platform/backup"
	"llm-proxy/internal/platform/datausage"
	"llm-proxy/internal/platform/logging"
)

const (
	backupContentType = "application/gzip"
	backupFileFormat  = "llm-proxy-backup-%s.tar.gz"
	backupFileTime    = "20060102-1504"
	// restoreReadWindow is how long an upload may take; the server's own read timeout is for ordinary requests.
	restoreReadWindow = 15 * time.Minute

	msgBackupUnavailable  = "backup is not available"
	msgRestoreFailed      = "the backup could not be unpacked; nothing was changed"
	msgRestoreTooLarge    = "the backup is larger than this service accepts"
	msgRestoreCancelError = "the waiting restore could not be removed"
)

// StorageHandlers serve the data management page: what the service keeps and how big it is, a backup of it to
// download, and a restore from one.
type StorageHandlers struct {
	report func(ctx context.Context) (datausage.Report, error)
	backup BackupSource
}

// BackupSource is what the backup routes call (internal/app/backup.go).
type BackupSource struct {
	Write      func(ctx context.Context, w io.Writer) error
	Stage      func(ctx context.Context, r io.Reader) (backup.Summary, error)
	Pending    func() (backup.Summary, bool)
	Cancel     func() error
	MaxUpload  int64
	TimeSource func() time.Time
}

// pendingRestore answers whether a restore waits for the next start.
type pendingRestore struct {
	Pending bool            `json:"pending"`
	Backup  *backup.Summary `json:"backup,omitempty"`
}

// NewStorageHandlers builds the handlers over the report.
func NewStorageHandlers(report func(ctx context.Context) (datausage.Report, error)) *StorageHandlers {
	return &StorageHandlers{report: report}
}

// WithBackup adds the backup and restore routes' source.
func (h *StorageHandlers) WithBackup(src BackupSource) *StorageHandlers {
	h.backup = src
	return h
}

// Get answers the report. A data folder that cannot be read is a 500 with a fixed message.
func (h *StorageHandlers) Get(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.report == nil {
		respondError(w, http.StatusServiceUnavailable, "the storage report is not available")
		return
	}
	rep, err := h.report(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "the data folder could not be read")
		return
	}
	respondJSON(w, rep)
}

// Backup streams a backup of the data folder as a download. Once the first byte is sent the status cannot change, so a
// failure after that aborts the connection: the browser sees a failed download, never a short file that looks whole.
func (h *StorageHandlers) Backup(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.backup.Write == nil {
		respondError(w, http.StatusServiceUnavailable, msgBackupUnavailable)
		return
	}
	now := time.Now
	if h.backup.TimeSource != nil {
		now = h.backup.TimeSource
	}
	w.Header().Set("Content-Type", backupContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fmt.Sprintf(backupFileFormat, now().Format(backupFileTime))))
	w.Header().Set("Cache-Control", "no-store")
	if err := h.backup.Write(r.Context(), w); err != nil {
		logging.Error("backup: the download stopped", "error", err)
		panic(http.ErrAbortHandler)
	}
}

// Restore unpacks an uploaded backup and checks it. It changes nothing yet: the next start puts it in place.
func (h *StorageHandlers) Restore(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.backup.Stage == nil {
		respondError(w, http.StatusServiceUnavailable, msgBackupUnavailable)
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(restoreReadWindow))
	sum, err := h.backup.Stage(r.Context(), http.MaxBytesReader(w, r.Body, h.backup.MaxUpload))
	if err != nil {
		status, msg := restoreRefusal(err)
		respondError(w, status, msg)
		return
	}
	respondJSON(w, sum)
}

// restoreReasons are the backup package's own reasons for refusing an upload, written for the person.
var restoreReasons = []error{backup.ErrNotBackup, backup.ErrNewerFormat, backup.ErrUnsafeEntry, backup.ErrDamaged}

// restoreRefusal turns a refused upload into a status and fixed words: the package's reason itself, never the wrapped
// error, so the answer carries no file name. Anything else (a disk error) says only that nothing changed.
func restoreRefusal(err error) (int, string) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) || errors.Is(err, backup.ErrTooLarge) {
		return http.StatusRequestEntityTooLarge, msgRestoreTooLarge
	}
	for _, reason := range restoreReasons {
		if errors.Is(err, reason) {
			return http.StatusBadRequest, reason.Error()
		}
	}
	logging.Error("restore: the upload could not be unpacked", "error", err)
	return http.StatusInternalServerError, msgRestoreFailed
}

// PendingRestore answers whether a restore waits for the next start.
func (h *StorageHandlers) PendingRestore(w http.ResponseWriter, _ *http.Request) {
	if h == nil || h.backup.Pending == nil {
		respondError(w, http.StatusServiceUnavailable, msgBackupUnavailable)
		return
	}
	sum, ok := h.backup.Pending()
	if !ok {
		respondJSON(w, pendingRestore{})
		return
	}
	respondJSON(w, pendingRestore{Pending: true, Backup: &sum})
}

// CancelRestore drops a waiting restore.
func (h *StorageHandlers) CancelRestore(w http.ResponseWriter, _ *http.Request) {
	if h == nil || h.backup.Cancel == nil {
		respondError(w, http.StatusServiceUnavailable, msgBackupUnavailable)
		return
	}
	if err := h.backup.Cancel(); err != nil {
		logging.Error("restore: the waiting restore could not be removed", "error", err)
		respondError(w, http.StatusInternalServerError, msgRestoreCancelError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
