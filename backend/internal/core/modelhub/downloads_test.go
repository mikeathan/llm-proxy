package modelhub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/models"
)

type memoryStore struct {
	mu   sync.Mutex
	list []models.ModelDownload
}

func (s *memoryStore) Read() ([]models.ModelDownload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]models.ModelDownload(nil), s.list...), nil
}

func (s *memoryStore) Write(l []models.ModelDownload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = l
	return nil
}

func (s *memoryStore) Delete() error { return s.Write(nil) }

// hub is a stand-in for the hub: one repository, and a switch for how it serves files.
type hub struct {
	mu     sync.Mutex
	files  map[string][]byte
	listed map[string]string // a checksum to list in place of the real one
	ranges []string
	// serve, when set, answers a file request instead of the ordinary way.
	serve func(w http.ResponseWriter, r *http.Request, body []byte, from int)
}

func (h *hub) handle(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	name, isFile := strings.CutPrefix(r.URL.Path, "/own/repo/resolve/"+testCommit+"/")
	switch {
	case isFile:
		body := h.files[name]
		h.ranges = append(h.ranges, r.Header.Get("Range"))
		from, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.Header.Get("Range"), "bytes="), "-"))
		if h.serve != nil {
			serve := h.serve
			h.mu.Unlock()
			serve(w, r, body, from)
			h.mu.Lock()
			return
		}
		sendFrom(w, body, from)
	case strings.Contains(r.URL.Path, "/tree/"):
		var entries []string
		for p, b := range h.files {
			sum := sha256.Sum256(b)
			oid := hex.EncodeToString(sum[:])
			if v := h.listed[p]; v != "" {
				oid = v
			}
			entries = append(entries, fmt.Sprintf(`{"type":"file","path":%q,"size":%d,"lfs":{"oid":%q}}`, p, len(b), oid))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(entries, ","))
	default:
		fmt.Fprintf(w, `{"id":"own/repo","sha":%q}`, testCommit)
	}
}

func sendFrom(w http.ResponseWriter, body []byte, from int) {
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(body)-1, len(body)))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(body[from:])
}

type rig struct {
	*Downloads
	hub   *hub
	dir   string
	store *memoryStore
}

var body = []byte(strings.Repeat("gguf bytes ", 5000))

func newRig(t *testing.T, files map[string][]byte) *rig {
	t.Helper()
	h := &hub{files: files, listed: map[string]string{}}
	r := &rig{hub: h, dir: t.TempDir(), store: &memoryStore{}}
	catalog := catalogOn(t, h.handle)
	r.Downloads = r.manager(catalog)
	r.Attach(context.Background())
	t.Cleanup(func() { r.Close() })
	return r
}

func (r *rig) manager(c *Catalog) *Downloads {
	m := NewDownloads(c, r.store, func() string { return r.dir })
	m.fetcher.trusted = func(*url.URL) bool { return true }
	m.fetcher.waits = []time.Duration{time.Millisecond}
	return m
}

func (r *rig) start(t *testing.T, file string) Download {
	t.Helper()
	d, err := r.Start(context.Background(), RepoID{"own", "repo"}, file)
	if err != nil {
		t.Fatalf("start %s: %v", file, err)
	}
	return d
}

func (r *rig) wait(t *testing.T, id string, state models.ModelDownloadState) Download {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last Download
	for time.Now().Before(deadline) {
		for _, d := range r.List() {
			if d.ID == id {
				last = d
			}
		}
		if last.State == state {
			return last
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("download is %+v, want %s", last, state)
	return last
}

func (r *rig) path(file string) string { return filepath.Join(r.dir, "own", "repo", file) }

// cutAfter sends n bytes from where it was asked and then holds the connection until the client leaves.
func cutAfter(n int, arrived chan<- struct{}) func(http.ResponseWriter, *http.Request, []byte, int) {
	return func(w http.ResponseWriter, r *http.Request, body []byte, from int) {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(body)-1, len(body)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(body[from : from+n])
		w.(http.Flusher).Flush()
		arrived <- struct{}{}
		<-r.Context().Done()
	}
}

func TestDownloads_AModelArrivesCheckedAndReadableByOthers(t *testing.T) {
	r := newRig(t, map[string][]byte{"m-Q4.gguf": body})
	d := r.wait(t, r.start(t, "m-Q4.gguf").ID, models.ModelDownloadDone)
	got, err := os.ReadFile(r.path("m-Q4.gguf"))
	if err != nil || string(got) != string(body) {
		t.Fatalf("file: %v, %d bytes", err, len(got))
	}
	if d.HeldBytes != d.SizeBytes || d.Path != r.path("m-Q4.gguf") {
		t.Errorf("view = %+v", d)
	}
	if info, _ := os.Stat(r.path("m-Q4.gguf")); info.Mode().Perm() != modelFileMode {
		t.Errorf("mode = %v, want %v whatever the umask is", info.Mode().Perm(), os.FileMode(modelFileMode))
	}
	if p, err := r.FinishedPath(d.ID); err != nil || p != d.Path {
		t.Errorf("finished path = %q, %v", p, err)
	}
	if _, err := r.Start(context.Background(), RepoID{"own", "repo"}, "m-Q4.gguf"); !errors.Is(err, ErrHave) {
		t.Errorf("a second start = %v, want ErrHave", err)
	}
	if err := r.Remove(d.ID); err != nil || len(r.List()) != 0 {
		t.Errorf("remove = %v, list %v", err, r.List())
	}
	if _, err := os.Stat(r.path("m-Q4.gguf")); err != nil {
		t.Errorf("taking a finished download off the list deleted the model: %v", err)
	}
}

func TestDownloads_ASplitModelIsOneDownload(t *testing.T) {
	r := newRig(t, map[string][]byte{"Q8/m-00001-of-00002.gguf": body, "Q8/m-00002-of-00002.gguf": body[:100]})
	d := r.wait(t, r.start(t, "Q8/m-00001-of-00002.gguf").ID, models.ModelDownloadDone)
	if d.SizeBytes != int64(len(body)+100) || d.HeldBytes != d.SizeBytes {
		t.Errorf("view = %+v", d)
	}
	if _, err := os.Stat(r.path("Q8/m-00002-of-00002.gguf")); err != nil {
		t.Error(err)
	}
}

func TestDownloads_PauseKeepsWhatArrivedAndResumeGoesOn(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": body})
	arrived := make(chan struct{}, 1)
	r.hub.serve = cutAfter(1000, arrived)
	id := r.start(t, "m.gguf").ID
	<-arrived
	for r.List()[0].HeldBytes < 1000 {
		time.Sleep(time.Millisecond)
	}
	if err := r.Pause(id); err != nil {
		t.Fatal(err)
	}
	if d := r.wait(t, id, models.ModelDownloadStopped); d.Reason != "" || d.HeldBytes != 1000 {
		t.Errorf("paused = %+v", d)
	}
	r.hub.mu.Lock()
	r.hub.serve = nil
	r.hub.mu.Unlock()
	r.start(t, "m.gguf") // pressing Download again is the same as Resume
	r.wait(t, id, models.ModelDownloadDone)
	if last := r.hub.ranges[len(r.hub.ranges)-1]; last != "bytes=1000-" {
		t.Errorf("resumed with %q, want from byte 1000", last)
	}
	if got, _ := os.ReadFile(r.path("m.gguf")); string(got) != string(body) {
		t.Error("the resumed file is not the original")
	}
}

// interrupted starts a download that has brought 1000 bytes and is still running.
func interrupted(t *testing.T, r *rig, file string) string {
	t.Helper()
	arrived := make(chan struct{}, 1)
	r.hub.serve = cutAfter(1000, arrived)
	id := r.start(t, file).ID
	<-arrived
	for r.List()[0].HeldBytes < 1000 {
		time.Sleep(time.Millisecond)
	}
	return id
}

func (r *rig) serveAgain() {
	r.hub.mu.Lock()
	defer r.hub.mu.Unlock()
	r.hub.serve = nil
}

func TestDownloads_ARestartGoesOnWithWhatWasRunningAndNotWithWhatWasPaused(t *testing.T) {
	for _, paused := range []bool{false, true} {
		r := newRig(t, map[string][]byte{"m.gguf": body})
		id := interrupted(t, r, "m.gguf")
		if paused {
			if err := r.Pause(id); err != nil {
				t.Fatal(err)
			}
		}
		r.Close()
		r.serveAgain()
		r.Downloads = r.manager(r.catalog)
		r.Attach(context.Background())
		if paused {
			if d := r.List()[0]; d.State != models.ModelDownloadStopped || d.HeldBytes != 1000 {
				t.Errorf("a paused one after a restart = %+v", d)
			}
			continue
		}
		r.wait(t, id, models.ModelDownloadDone)
		if last := r.hub.ranges[len(r.hub.ranges)-1]; last != "bytes=1000-" {
			t.Errorf("went on with %q, want from byte 1000", last)
		}
	}
}

func TestDownloads_AllAtOnce(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": body, "n.gguf": body[:50]})
	first := interrupted(t, r, "m.gguf")
	second := r.start(t, "n.gguf").ID
	r.PauseAll()
	for _, d := range r.List() {
		if d.State != models.ModelDownloadStopped {
			t.Errorf("after pause all: %+v", d)
		}
	}
	r.serveAgain()
	if err := r.ResumeAll(); err != nil {
		t.Fatal(err)
	}
	r.wait(t, first, models.ModelDownloadDone)
	r.wait(t, second, models.ModelDownloadDone)
	r.ClearFinished()
	if _, err := os.Stat(r.path("m.gguf")); err != nil || len(r.List()) != 0 {
		t.Errorf("clear = %v, list %v; want an empty list and the models kept", err, r.List())
	}
}

func TestDownloads_Delete(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": body})
	id := r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadDone).ID
	if err := r.Delete(id, func(p string) bool { return p == r.path("m.gguf") }); !errors.Is(err, ErrInUse) {
		t.Errorf("a model in use = %v, want ErrInUse", err)
	}
	if _, err := os.Stat(r.path("m.gguf")); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(id, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(r.dir); len(entries) != 0 || len(r.List()) != 0 {
		t.Errorf("left behind: %v, list %v", entries, r.List())
	}
}

func TestDownloads_DeleteLeavesAFileThatIsNotTheOneItBrought(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": body})
	id := r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadDone).ID
	if err := os.WriteFile(r.path("m.gguf"), []byte("the owner's own"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(id, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.path("m.gguf")); err != nil {
		t.Error("a file it did not bring was deleted")
	}
}

func TestDownloads_Failures(t *testing.T) {
	t.Run("a lost connection is taken up again from where it broke", func(t *testing.T) {
		r := newRig(t, map[string][]byte{"m.gguf": body})
		r.hub.serve = func(w http.ResponseWriter, _ *http.Request, b []byte, from int) {
			end := min(from+20000, len(b))
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(b)-1, len(b)))
			w.Header().Set("Content-Length", strconv.Itoa(len(b)-from))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(b[from:end])
		}
		r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadDone)
		if len(r.hub.ranges) != 3 {
			t.Errorf("ranges = %v, want three pieces", r.hub.ranges)
		}
	})
	t.Run("a connection that goes silent is ended", func(t *testing.T) {
		r := newRig(t, map[string][]byte{"m.gguf": body})
		r.fetcher.stall = 20 * time.Millisecond
		r.hub.serve = cutAfter(0, make(chan struct{}, 9))
		if d := r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadFailed); !strings.Contains(d.Reason, "connection") {
			t.Errorf("reason = %q", d.Reason)
		}
	})
	t.Run("a server that sends the whole file again does not double what is there", func(t *testing.T) {
		r := newRig(t, map[string][]byte{"m.gguf": body})
		_ = os.MkdirAll(r.path(""), 0o755)
		_ = os.WriteFile(r.path("m.gguf"+partSuffix), body[:500], 0o644)
		r.hub.serve = func(w http.ResponseWriter, _ *http.Request, b []byte, _ int) { _, _ = w.Write(b) }
		d := r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadDone)
		if d.HeldBytes != d.SizeBytes {
			t.Errorf("held = %d of %d", d.HeldBytes, d.SizeBytes)
		}
	})
	t.Run("a wrong checksum never becomes a model, and nothing of it stays", func(t *testing.T) {
		r := newRig(t, map[string][]byte{"m.gguf": body})
		r.hub.listed["m.gguf"] = strings.Repeat("0", 64)
		d := r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadFailed)
		if !strings.Contains(d.Reason, "checksum") || d.HeldBytes != 0 {
			t.Errorf("failed = %+v", d)
		}
		if entries, _ := os.ReadDir(r.path("")); len(entries) != 0 {
			t.Errorf("left behind: %v", entries)
		}
	})
	t.Run("bytes from another address are not used", func(t *testing.T) {
		r := newRig(t, map[string][]byte{"m.gguf": body})
		r.fetcher.trusted = trustedSource
		if d := r.wait(t, r.start(t, "m.gguf").ID, models.ModelDownloadFailed); !strings.Contains(d.Reason, "address") {
			t.Errorf("reason = %q", d.Reason)
		}
	})
}

// The hub's own address may be allowed and its download servers not; the owner is told which, and where to change it.
func TestFetcher_ABlockedDownloadServerIsNamed(t *testing.T) {
	blocked := fmt.Errorf("%w: access to domain 'hf.co' is blocked", ErrBlocked)
	if worthRetrying(blocked) {
		t.Error("a refusal by the owner's own settings is tried again")
	}
	got := newFetcher(NewCatalog(nil)).reasonFor(blocked)
	if !strings.Contains(got, "hf.co") || !strings.Contains(got, "Settings, Guardrails") || strings.Contains(got, "access to domain") {
		t.Errorf("reason = %q", got)
	}
}

// A page can start a download while a factory reset waits for the running one to end; it must not go on without being on the list.
func TestDownloads_ClearLeavesNothingRunning(t *testing.T) {
	r := newRig(t, map[string][]byte{"a.gguf": body, "b.gguf": append([]byte("b"), body...)})
	arrived := make(chan struct{}, 9)
	r.hub.serve = cutAfter(100, arrived)
	r.start(t, "a.gguf")
	<-arrived
	// The first wait of Clear ends when the run does, and the run saves the list first: start another one at that moment.
	r.Downloads.store = &hookStore{Store: r.store, onWrite: sync.OnceFunc(func() {
		r.Downloads.list = append(r.Downloads.list, &download{ModelDownload: models.ModelDownload{
			ID: "late", Repo: "own/repo", Revision: testCommit, Dir: r.dir, State: models.ModelDownloadQueued,
			Files: []models.ModelDownloadFile{{Path: "b.gguf", SizeBytes: int64(len(body)) + 1, SHA256: strings.Repeat("0", 64)}},
		}})
	})}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	r.Downloads.mu.Lock()
	defer r.Downloads.mu.Unlock()
	if r.Downloads.active != nil || len(r.Downloads.list) != 0 {
		t.Errorf("after Clear: running %+v, list of %d", r.Downloads.active, len(r.Downloads.list))
	}
}

// hookStore calls onWrite, under the manager's lock, at each save.
type hookStore struct {
	Store
	onWrite func()
}

func (s *hookStore) Write(l []models.ModelDownload) error {
	s.onWrite()
	return s.Store.Write(l)
}

func TestDownloads_RemoveAnUnfinishedOneLeavesNoTrace(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": body, "n.gguf": body[:50]})
	arrived := make(chan struct{}, 2)
	r.hub.serve = cutAfter(0, arrived)
	first := r.start(t, "m.gguf").ID
	<-arrived
	second := r.start(t, "n.gguf")
	if second.State != models.ModelDownloadQueued {
		t.Errorf("second = %s, want it to wait", second.State)
	}
	if _, err := r.Start(context.Background(), RepoID{"own", "repo"}, "n.gguf"); !errors.Is(err, ErrBusy) {
		t.Errorf("the same again = %v, want ErrBusy", err)
	}
	if err := r.Remove(second.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove(first); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(r.dir); len(entries) != 0 || len(r.List()) != 0 {
		t.Errorf("left behind: %v, list %v", entries, r.List())
	}
}

func TestDownloads_RefusesWhatCannotWork(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": body})
	if _, err := r.Start(context.Background(), RepoID{"own", "repo"}, "../m.gguf"); !errors.Is(err, ErrNoChoice) {
		t.Errorf("a file the hub does not list = %v, want ErrNoChoice", err)
	}
	for dir, want := range map[string]FolderState{"": FolderUnset, filepath.Join(r.dir, "none"): FolderMissing} {
		r.modelDir = func() string { return dir }
		var folder *FolderError
		if _, err := r.Start(context.Background(), RepoID{"own", "repo"}, "m.gguf"); !errors.As(err, &folder) || folder.State != want {
			t.Errorf("folder %q = %v, want %s", dir, err, want)
		}
	}
	d := &download{ModelDownload: models.ModelDownload{Files: []models.ModelDownloadFile{{SizeBytes: 5 << 30}}}}
	if r.roomLocked(d, 6<<30) || !r.roomLocked(d, 8<<30) {
		t.Error("a 5 GiB model needs 7 GiB free: itself and what is left for the system")
	}
}

func TestLookAtFolder_NotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	dir := t.TempDir()
	if f := LookAtFolder(dir); f.State != FolderReady || f.FreeBytes <= 0 {
		t.Errorf("a writable folder = %+v", f)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	if f := LookAtFolder(dir); f.State != FolderDenied {
		t.Errorf("a closed folder = %+v", f)
	}
}

func TestDownloads_ASavedRecordWithUnsafeNamesIsDropped(t *testing.T) {
	r := newRig(t, nil)
	good := models.ModelDownload{ID: "1", Repo: "a/b", Dir: r.dir, State: models.ModelDownloadDone, Files: []models.ModelDownloadFile{{Path: "m.gguf"}}}
	bad, empty := good, good
	bad.Files = []models.ModelDownloadFile{{Path: "../../x.gguf"}}
	empty.Files = nil
	r.store.list = []models.ModelDownload{bad, empty, good}
	r.Attach(context.Background())
	if l := r.List(); len(l) != 1 || l[0].ID != "1" {
		t.Errorf("list = %+v", l)
	}
}
