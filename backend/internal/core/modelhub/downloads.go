package modelhub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

const (
	// maxDownloads bounds the list, finished ones included.
	maxDownloads = 50
	// spareGiB is the disk space a download leaves free.
	spareGiB = 2
	idLength = 16

	reasonUnknown = "The service stopped before this finished. What has arrived is kept."
)

var (
	// ErrNotReady means the application has not finished starting.
	ErrNotReady = errors.New("the application is still starting; try again in a moment")
	// ErrBusy means the model is on its way already.
	ErrBusy = errors.New("this is already being downloaded")
	// ErrHave means the model folder already holds the file.
	ErrHave = errors.New("a file with this name is already in your model folder")
	// ErrTooMany means the list of downloads is full.
	ErrTooMany = errors.New("the list of downloads is full; remove some that are finished")
	// ErrNoDownload means no download has that id.
	ErrNoDownload = errors.New("that download is no longer in the list")
	// ErrNotNow means the download is not in a state where the action applies.
	ErrNotNow = errors.New("that is not possible for this download now")
	// ErrInUse means one of the owner's models runs from the file.
	ErrInUse = errors.New("one of your models uses this file; remove that model first")
	// ErrNoSpace means the disk cannot hold the model.
	ErrNoSpace = errors.New("there is not enough free disk space for this model")
)

// FolderError means models cannot be saved in the model folder, and why.
type FolderError struct{ State FolderState }

func (e *FolderError) Error() string {
	switch e.State {
	case FolderUnset:
		return "no model folder is set yet; choose one on the Engine tab"
	case FolderMissing:
		return "the model folder does not exist"
	}
	return "the service may not save files in the model folder"
}

// Store keeps the list of downloads between runs.
type Store interface {
	Read() ([]models.ModelDownload, error)
	Write([]models.ModelDownload) error
	Delete() error
}

// Download is one download as a screen shows it.
type Download struct {
	ID     string                    `json:"id"`
	Repo   string                    `json:"repo"`
	Label  string                    `json:"label"`
	Helper bool                      `json:"helper,omitempty"`
	State  models.ModelDownloadState `json:"state"`
	Reason string                    `json:"reason,omitempty"`
	// Path is where the (first) file is or will be.
	Path           string    `json:"path"`
	SizeBytes      int64     `json:"size_bytes"`
	HeldBytes      int64     `json:"held_bytes"`
	BytesPerSecond int64     `json:"bytes_per_second,omitempty"`
	AddedAt        time.Time `json:"added_at"`
}

// download is one entry of the list. Its record changes only under the manager's lock.
type download struct {
	models.ModelDownload
	meter  meter
	cancel context.CancelFunc // set while it runs
	ended  chan struct{}      // closed when the run is over
	paused bool               // the owner stopped it, not a restart
}

func (d *download) size() int64 {
	var total int64
	for _, f := range d.Files {
		total += f.SizeBytes
	}
	return total
}

func (d *download) remaining() int64 {
	held, _ := d.meter.read(time.Time{})
	return max(d.size()-held, 0)
}

// Downloads brings models into the model folder, one after the other.
type Downloads struct {
	catalog  *Catalog
	store    Store
	modelDir func() string
	fetcher  *fetcher
	now      func() time.Time

	ctx  context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	mu     sync.Mutex
	list   []*download
	active *download
}

// NewDownloads returns a manager that can start nothing until Attach gives it the application's lifecycle.
func NewDownloads(catalog *Catalog, store Store, modelDir func() string) *Downloads {
	return &Downloads{catalog: catalog, store: store, modelDir: modelDir, fetcher: newFetcher(catalog), now: time.Now}
}

// GentleBytesPerSecond is the speed of a download that leaves room for the other devices. A download without a limit took all of a Wi-Fi link,
// and the page that could have paused it no longer opened on a phone (2026-12-23).
const GentleBytesPerSecond int64 = 5 << 20

// LimitTo has every download ask limit how many bytes a second it may take (0: as many as come). Call it before Attach.
func (m *Downloads) LimitTo(limit func() int64) { m.fetcher.limit = limit }

// Attach ties every download to parent and reads the saved list. A download that a restart of the service cut short goes on by itself: the
// owner started it and did not stop it. One the owner paused, and one that failed, wait for a press.
func (m *Downloads) Attach(parent context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ctx, m.stop = context.WithCancel(parent)
	saved, err := m.store.Read()
	if err != nil {
		logging.Warn("the list of model downloads could not be read; starting with an empty one", "error", err.Error())
	}
	m.list = nil
	for _, rec := range saved {
		if !usable(rec) {
			continue
		}
		switch {
		case !rec.State.Valid():
			rec.State, rec.Reason = models.ModelDownloadStopped, reasonUnknown
		case rec.State.Unfinished():
			rec.State = models.ModelDownloadQueued
		}
		d := &download{ModelDownload: rec}
		d.meter.set(bytesOnDisk(rec))
		m.list = append(m.list, d)
	}
	m.nextLocked()
}

// usable reports whether a saved record names what a download can work with: its names become paths, so they are checked again here.
func usable(rec models.ModelDownload) bool {
	_, err := ParseRepoID(rec.Repo)
	return err == nil && rec.Dir != "" && len(rec.Files) > 0 &&
		!slices.ContainsFunc(rec.Files, func(f models.ModelDownloadFile) bool { return !safeFilePath(f.Path) || !isGGUF(f.Path) })
}

// Close stops the running download, keeping what has arrived, and waits for it to end.
func (m *Downloads) Close() {
	m.mu.Lock()
	stop := m.stop
	m.mu.Unlock()
	if stop != nil {
		stop()
	}
	m.wg.Wait()
}

// Clear forgets the list of downloads (a factory reset). The files in the model folder are the owner's and stay.
func (m *Downloads) Clear() error {
	for {
		m.mu.Lock()
		for _, d := range m.list {
			if d.State == models.ModelDownloadQueued {
				d.State = models.ModelDownloadStopped // so that the end of the running one starts nothing
			}
		}
		if m.active == nil {
			defer m.mu.Unlock()
			m.list = nil
			return m.store.Delete()
		}
		wait := m.haltLocked(m.active)
		m.mu.Unlock()
		wait() // another page may start one meanwhile, so look again
	}
}

// haltLocked ends a running download, if there is one. The caller releases the lock and then calls wait, which returns once the download
// has let go of its files. It holds on to this run: another page may resume the download as soon as the lock is free.
func (m *Downloads) haltLocked(d *download) (wait func()) {
	if d == nil {
		return func() {}
	}
	d.cancel()
	ended := d.ended
	return func() { <-ended }
}

// List is every download, in the order they were added.
func (m *Downloads) List() []Download {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Download, 0, len(m.list))
	for _, d := range m.list {
		out = append(out, m.viewLocked(d))
	}
	return out
}

func (m *Downloads) viewLocked(d *download) Download {
	held, speed := d.meter.read(m.now())
	v := Download{
		ID: d.ID, Repo: d.Repo, Label: d.Label, Helper: d.Helper, State: d.State, Reason: d.Reason, AddedAt: d.AddedAt,
		Path: filepath.Join(d.Dir, filepath.FromSlash(localPath(d.Repo, d.Files[0].Path))), SizeBytes: d.size(), HeldBytes: held,
	}
	if d.State == models.ModelDownloadRunning {
		v.BytesPerSecond = speed
	}
	return v
}

// Details is Catalog.Details with the choices the model folder already holds marked.
func (m *Downloads) Details(ctx context.Context, id RepoID, mem Memory) (RepoDetails, error) {
	details, err := m.catalog.Details(ctx, id, mem)
	if err != nil {
		return RepoDetails{}, err
	}
	dir := m.modelDir()
	held := heldNames(dir)
	for i, c := range details.Choices {
		details.Choices[i].Downloaded = isHeld(c, dir, details.ID, held)
	}
	return details, nil
}

// isHeld reports whether the folder has the choice already. A model file counts wherever it is, by name; the parts that go with a model
// have the same few names in every repository, so for them only the exact place counts.
func isHeld(c Choice, dir, repo string, held map[string]bool) bool {
	if !c.Helper {
		return slices.ContainsFunc(c.Files, func(f models.ModelDownloadFile) bool { return held[path.Base(f.Path)] })
	}
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(localPath(repo, c.ID))))
	return err == nil
}

// Start queues a choice of a repository. What is fetched, its size and its checksum are read from the hub here, never taken from the caller.
func (m *Downloads) Start(ctx context.Context, repo RepoID, choiceID string) (Download, error) {
	dir := m.modelDir()
	folder := LookAtFolder(dir)
	if folder.State != FolderReady {
		return Download{}, &FolderError{State: folder.State}
	}
	if d, ok, err := m.again(repo, choiceID); ok || err != nil {
		return d, err
	}
	details, err := m.Details(ctx, repo, Memory{})
	if err != nil {
		return Download{}, err
	}
	if refusal := accessErrors[details.Access]; refusal != nil {
		return Download{}, refusal
	}
	i := slices.IndexFunc(details.Choices, func(c Choice) bool { return c.ID == choiceID })
	switch {
	case i < 0:
		return Download{}, ErrNoChoice
	case details.Choices[i].Downloaded:
		return Download{}, ErrHave
	}
	c := details.Choices[i]
	return m.enqueue(models.ModelDownload{
		ID: downloadID(details.ID, c.ID), Repo: details.ID, Revision: details.Revision, Label: c.Label, Helper: c.Helper,
		Dir: dir, Files: c.Files, State: models.ModelDownloadQueued, AddedAt: m.now().UTC(),
	}, folder.FreeBytes)
}

// again resumes the download of the same choice when the list has one that did not finish; ok is false when there is none.
func (m *Downloads) again(repo RepoID, choiceID string) (Download, bool, error) {
	m.mu.Lock()
	d := m.findLocked(downloadID(repo.String(), choiceID))
	unfinished := d != nil && d.State.Unfinished()
	resumable := d != nil && !unfinished && d.State != models.ModelDownloadDone
	m.mu.Unlock()
	if unfinished {
		return Download{}, false, ErrBusy
	}
	if !resumable {
		return Download{}, false, nil
	}
	v, err := m.Resume(d.ID)
	return v, true, err
}

// downloadID is the same for the same choice, so asking twice finds the first.
func downloadID(repo, choice string) string {
	sum := sha256.Sum256([]byte(repo + "\n" + choice))
	return hex.EncodeToString(sum[:])[:idLength]
}

func (m *Downloads) enqueue(rec models.ModelDownload, free int64) (Download, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx == nil {
		return Download{}, ErrNotReady
	}
	if old := m.findLocked(rec.ID); old != nil {
		if old.State.Unfinished() {
			return Download{}, ErrBusy
		}
		m.dropLocked(old) // finished once, and its file has been removed since
	}
	switch {
	case len(m.list) >= maxDownloads:
		return Download{}, ErrTooMany
	case m.nameTakenLocked(rec):
		return Download{}, ErrHave
	}
	d := &download{ModelDownload: rec}
	d.meter.set(bytesOnDisk(rec))
	if !m.roomLocked(d, free) {
		return Download{}, ErrNoSpace
	}
	m.list = append(m.list, d)
	m.saveLocked()
	m.nextLocked()
	return m.viewLocked(d), nil
}

// nameTakenLocked reports whether a download on its way will put a model file of the same name in the folder.
func (m *Downloads) nameTakenLocked(rec models.ModelDownload) bool {
	if rec.Helper {
		return false
	}
	names := map[string]bool{}
	for _, f := range rec.Files {
		names[path.Base(f.Path)] = true
	}
	return slices.ContainsFunc(m.list, func(d *download) bool {
		return !d.Helper && d.State != models.ModelDownloadDone &&
			slices.ContainsFunc(d.Files, func(f models.ModelDownloadFile) bool { return names[path.Base(f.Path)] })
	})
}

// roomLocked reports whether the disk holds the rest of d and of everything waiting before it.
func (m *Downloads) roomLocked(d *download, free int64) bool {
	need := d.remaining() + units.GiB(spareGiB)
	for _, other := range m.list {
		if other != d && other.State.Unfinished() {
			need += other.remaining()
		}
	}
	return need <= free
}

// Pause stops a download that waits or runs. What has arrived is kept.
func (m *Downloads) Pause(id string) error {
	m.mu.Lock()
	d := m.findLocked(id)
	switch {
	case d == nil:
		m.mu.Unlock()
		return ErrNoDownload
	case d.State == models.ModelDownloadQueued:
		d.State, d.Reason = models.ModelDownloadStopped, ""
		m.saveLocked()
		m.mu.Unlock()
		return nil
	case m.active != d:
		m.mu.Unlock()
		return ErrNotNow
	}
	d.paused = true
	wait := m.haltLocked(d)
	m.mu.Unlock()
	wait()
	return nil
}

// PauseAll stops every download that waits or runs.
func (m *Downloads) PauseAll() {
	m.mu.Lock()
	for _, d := range m.list {
		if d.State == models.ModelDownloadQueued {
			d.State, d.Reason = models.ModelDownloadStopped, ""
		}
	}
	if m.active != nil {
		m.active.paused = true
	}
	wait := m.haltLocked(m.active)
	m.saveLocked()
	m.mu.Unlock()
	wait()
}

// ResumeAll queues every stopped or failed download again, in the order of the list. One that cannot go on stays as it is; the error says
// why when none could.
func (m *Downloads) ResumeAll() error {
	var first error
	resumed := false
	for _, d := range m.List() {
		if d.State != models.ModelDownloadStopped && d.State != models.ModelDownloadFailed {
			continue
		}
		if _, err := m.Resume(d.ID); err == nil {
			resumed = true
		} else if first == nil {
			first = err
		}
	}
	if resumed {
		return nil
	}
	return first
}

// Resume queues a stopped or failed download again; it goes on from what has arrived.
func (m *Downloads) Resume(id string) (Download, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.findLocked(id)
	switch {
	case d == nil:
		return Download{}, ErrNoDownload
	case m.ctx == nil:
		return Download{}, ErrNotReady
	case d.State != models.ModelDownloadStopped && d.State != models.ModelDownloadFailed:
		return Download{}, ErrNotNow
	}
	folder := LookAtFolder(d.Dir)
	if folder.State != FolderReady {
		return Download{}, &FolderError{State: folder.State}
	}
	d.meter.set(bytesOnDisk(d.ModelDownload))
	if !m.roomLocked(d, folder.FreeBytes) {
		return Download{}, ErrNoSpace
	}
	d.State, d.Reason = models.ModelDownloadQueued, ""
	m.saveLocked()
	m.nextLocked()
	return m.viewLocked(d), nil
}

// Remove takes a download off the list. One that is not finished is stopped and what has arrived is deleted; a finished model stays in
// the model folder.
func (m *Downloads) Remove(id string) error {
	m.mu.Lock()
	d := m.findLocked(id)
	if d == nil {
		m.mu.Unlock()
		return ErrNoDownload
	}
	var running *download
	if m.active == d {
		running = d
	} else if d.State == models.ModelDownloadQueued {
		d.State = models.ModelDownloadStopped
	}
	wait := m.haltLocked(running)
	m.mu.Unlock()
	wait()

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.findLocked(id) != d || d.State.Unfinished() {
		return ErrNotNow // resumed or removed by another page in the meantime
	}
	if d.State != models.ModelDownloadDone {
		if err := deleteFiles(d.ModelDownload, false); err != nil {
			return fmt.Errorf("the unfinished files could not be deleted: %w", err)
		}
	}
	m.dropLocked(d)
	m.saveLocked()
	return nil
}

// ClearFinished takes the finished downloads off the list; their models stay in the model folder.
func (m *Downloads) ClearFinished() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = slices.DeleteFunc(m.list, func(d *download) bool { return d.State == models.ModelDownloadDone })
	m.saveLocked()
}

// Delete deletes the files of a finished download from the model folder and takes it off the list. inUse says whether one of the owner's
// models runs from a file; such a download is left alone. Only files this list brought, at the size they came, are ever deleted.
func (m *Downloads) Delete(id string, inUse func(path string) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.findLocked(id)
	switch {
	case d == nil:
		return ErrNoDownload
	case d.State != models.ModelDownloadDone:
		return ErrNotNow
	}
	for _, f := range d.Files {
		if inUse(filepath.Join(d.Dir, filepath.FromSlash(localPath(d.Repo, f.Path)))) {
			return ErrInUse
		}
	}
	if err := deleteFiles(d.ModelDownload, true); err != nil {
		return fmt.Errorf("the model could not be deleted: %w", err)
	}
	m.dropLocked(d)
	m.saveLocked()
	return nil
}

// FinishedPath is where the model of a finished download is: the file, or the first of its parts, that a model is added by.
func (m *Downloads) FinishedPath(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.findLocked(id)
	switch {
	case d == nil:
		return "", ErrNoDownload
	case d.State != models.ModelDownloadDone || d.Helper:
		return "", ErrNotNow
	}
	return m.viewLocked(d).Path, nil
}

func (m *Downloads) findLocked(id string) *download {
	if i := slices.IndexFunc(m.list, func(d *download) bool { return d.ID == id }); i >= 0 {
		return m.list[i]
	}
	return nil
}

func (m *Downloads) dropLocked(d *download) {
	m.list = slices.DeleteFunc(m.list, func(o *download) bool { return o == d })
}

// saveLocked writes the list. A list that cannot be saved costs only the resume after a restart, so it is logged and the download goes on.
func (m *Downloads) saveLocked() {
	recs := make([]models.ModelDownload, 0, len(m.list))
	for _, d := range m.list {
		recs = append(recs, d.ModelDownload)
	}
	if err := m.store.Write(recs); err != nil {
		logging.Warn("the list of model downloads could not be saved", "error", err.Error())
	}
}

// nextLocked starts the first waiting download when none runs.
func (m *Downloads) nextLocked() {
	if m.active != nil || m.ctx.Err() != nil {
		return
	}
	i := slices.IndexFunc(m.list, func(d *download) bool { return d.State == models.ModelDownloadQueued })
	if i < 0 {
		return
	}
	d := m.list[i]
	ctx, cancel := context.WithCancel(m.ctx)
	d.State, d.cancel, d.ended, d.paused = models.ModelDownloadRunning, cancel, make(chan struct{}), false
	m.active = d
	m.wg.Add(1)
	go m.run(ctx, d)
}

func (m *Downloads) run(ctx context.Context, d *download) {
	defer m.wg.Done()
	m.mu.Lock()
	rec := d.ModelDownload
	m.mu.Unlock()
	err := m.fetchAll(ctx, rec, d)

	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case err == nil:
		d.State = models.ModelDownloadDone
	case m.ctx.Err() != nil && !d.paused:
		d.State = models.ModelDownloadQueued // the service is stopping: the next start goes on with it
	case ctx.Err() != nil:
		d.State = models.ModelDownloadStopped
	default:
		logging.Warn("model download failed", "repo", d.Repo, "error", err.Error())
		d.State, d.Reason = models.ModelDownloadFailed, m.fetcher.reasonFor(err)
		d.meter.set(bytesOnDisk(rec))
	}
	d.cancel()
	m.active = nil
	m.saveLocked()
	m.nextLocked()
	close(d.ended)
}

func (m *Downloads) fetchAll(ctx context.Context, rec models.ModelDownload, d *download) error {
	root, err := os.OpenRoot(rec.Dir)
	if err != nil {
		return &diskError{err}
	}
	defer root.Close()
	job := fetchJob{repo: rec.Repo, revision: rec.Revision, root: root, meter: &d.meter, phase: func(checking bool) {
		m.mu.Lock()
		defer m.mu.Unlock()
		d.State = models.ModelDownloadRunning
		if checking {
			d.State = models.ModelDownloadChecking
		}
	}}
	for _, f := range rec.Files {
		// A part of a split model gets its real name only once it is checked, so one that is there is done.
		if info, err := root.Stat(localPath(rec.Repo, f.Path)); err == nil && info.Size() == f.SizeBytes {
			continue
		}
		if err := m.fetcher.fetch(ctx, job, f); err != nil {
			return err
		}
	}
	return nil
}

// bytesOnDisk is how much of a download the model folder holds, finished parts and the unfinished one.
func bytesOnDisk(rec models.ModelDownload) int64 {
	var total int64
	for _, f := range rec.Files {
		full := filepath.Join(rec.Dir, filepath.FromSlash(localPath(rec.Repo, f.Path)))
		for _, p := range []string{full, full + partSuffix} {
			if info, err := os.Stat(p); err == nil {
				total += min(info.Size(), f.SizeBytes)
				break
			}
		}
	}
	return total
}

// deleteFiles removes what a download has put in the model folder, and its folders when nothing else is in them. finished says that the
// files with their real names are this download's too.
func deleteFiles(rec models.ModelDownload, finished bool) error {
	root, err := os.OpenRoot(rec.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range rec.Files {
		full := localPath(rec.Repo, f.Path)
		ours := []string{full + partSuffix}
		if finished || len(rec.Files) > 1 { // a finished part of a split model; an unfinished single file never got its real name
			if info, err := root.Stat(full); err == nil && info.Size() == f.SizeBytes {
				ours = append(ours, full)
			}
		}
		for _, p := range ours {
			if err := root.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		removeEmptyFolders(root, path.Dir(full))
	}
	return nil
}

// removeEmptyFolders removes dir and the folders above it, up to the first that is not empty or is gone already.
func removeEmptyFolders(root *os.Root, dir string) {
	for ; dir != "."; dir = path.Dir(dir) {
		if root.Remove(dir) != nil {
			return
		}
	}
}
