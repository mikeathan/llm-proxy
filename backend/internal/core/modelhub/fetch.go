package modelhub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

const (
	// partSuffix marks a file that is still arriving. It does not end in .gguf, so nothing takes it for a model.
	partSuffix = ".part"
	copyKiB    = 256
	// A model file is no secret: other programs and the owner's own account may read it, whatever the service's umask is. The group and
	// owner write bits let an access list the owner put on the model folder keep its full effect on what is created inside it.
	modelFileMode = 0o664
	modelDirMode  = 0o775
	stallAfter    = time.Minute
	retryJitter   = time.Second
)

// retryWaits are the pauses before each new try after the connection is lost. Any progress starts them again.
var retryWaits = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute}

var (
	errChecksum = errors.New("checksum differs")
	errTaken    = errors.New("the file exists already")
	errSource   = errors.New("answered from an unknown address")
	errAnswer   = errors.New("unexpected answer to a range request")
	errCutShort = errors.New("the connection ended early")
)

// diskError is a failure to write in the model folder: trying the network again does not help.
type diskError struct{ err error }

func (e *diskError) Error() string { return e.err.Error() }
func (e *diskError) Unwrap() error { return e.err }

// trustedSource reports whether bytes that came from this address may be used: the hub itself, or its own download servers.
func trustedSource(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && (host == "huggingface.co" || strings.HasSuffix(host, ".huggingface.co") || strings.HasSuffix(host, ".hf.co"))
}

// fetcher brings files from the hub into a folder.
type fetcher struct {
	catalog *Catalog
	trusted func(*url.URL) bool
	stall   time.Duration
	waits   []time.Duration
	now     func() time.Time
	// limit is how many bytes a second a download may take; 0 is as many as come.
	limit func() int64
}

func newFetcher(catalog *Catalog) *fetcher {
	return &fetcher{catalog: catalog, trusted: trustedSource, stall: stallAfter, waits: retryWaits, now: time.Now, limit: func() int64 { return 0 }}
}

// transfer is one file on its way: what is on disk so far and the checksum of exactly that.
type transfer struct {
	*fetcher
	address string
	file    models.ModelDownloadFile
	out     *os.File
	sum     hash.Hash
	offset  int64
	meter   *meter
	pace    pace
}

// job is what fetch needs to know about the download a file belongs to.
type fetchJob struct {
	repo, revision string
	root           *os.Root
	meter          *meter
	// phase is told when the file on disk is being read back (true) and when bytes are being fetched (false).
	phase func(checking bool)
}

// fetch brings one file to its place below the job's root. What an earlier try left is kept and continued, and the file gets its real
// name only when its SHA-256 is the one the hub lists.
func (f *fetcher) fetch(ctx context.Context, job fetchJob, file models.ModelDownloadFile) error {
	dest := localPath(job.repo, file.Path)
	if err := makeFolders(job.root, path.Dir(dest)); err != nil {
		return &diskError{err}
	}
	part := dest + partSuffix
	out, err := job.root.OpenFile(part, os.O_RDWR|os.O_CREATE, modelFileMode)
	if err != nil {
		return &diskError{err}
	}
	defer out.Close()
	t := &transfer{fetcher: f, address: f.catalog.fileURL(job.repo, job.revision, file.Path), file: file, out: out, sum: sha256.New(), meter: job.meter}
	job.phase(true)
	if err := t.readBack(ctx); err != nil {
		return err
	}
	job.phase(false)
	if err := t.complete(ctx); err != nil {
		return err
	}
	if hex.EncodeToString(t.sum.Sum(nil)) != file.SHA256 {
		return errors.Join(errChecksum, job.root.Remove(part))
	}
	return settle(job.root, out, part, dest)
}

// settle makes sure the bytes are on the disk and gives the file its real name, never over a file that is already there.
func settle(root *os.Root, out *os.File, part, dest string) error {
	if err := errors.Join(out.Chmod(modelFileMode), out.Sync(), out.Close()); err != nil {
		return &diskError{err}
	}
	if _, err := root.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
		return errTaken
	}
	if err := root.Rename(part, dest); err != nil {
		return &diskError{err}
	}
	return nil
}

// localPath is where a repository's file goes below the model folder: owner/name/file, so two publishers' files never meet.
func localPath(repo, file string) string { return path.Join(repo, file) }

// makeFolders creates the folders of dir that are missing and opens them to others, as the service's umask would close them.
func makeFolders(root *os.Root, dir string) error {
	made := ""
	for part := range strings.SplitSeq(dir, "/") {
		made = path.Join(made, part)
		err := root.Mkdir(made, modelDirMode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := root.Chmod(made, modelDirMode); err != nil {
			return err
		}
	}
	return nil
}

// readBack works out the checksum of what an earlier try left, so the rest can be added to it.
func (t *transfer) readBack(ctx context.Context) error {
	info, err := t.out.Stat()
	if err != nil {
		return &diskError{err}
	}
	if info.Size() > t.file.SizeBytes {
		return t.startOver()
	}
	buf := make([]byte, units.KiB(copyKiB))
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := t.out.Read(buf)
		t.sum.Write(buf[:n])
		t.offset += int64(n)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return &diskError{err}
		}
	}
}

// startOver empties the file.
func (t *transfer) startOver() error {
	if err := t.out.Truncate(0); err != nil {
		return &diskError{err}
	}
	if _, err := t.out.Seek(0, io.SeekStart); err != nil {
		return &diskError{err}
	}
	t.meter.add(-t.offset, t.now())
	t.sum.Reset()
	t.offset = 0
	return nil
}

// complete fetches until the whole file is here, trying again after a lost connection.
func (t *transfer) complete(ctx context.Context) error {
	try := 0
	for t.offset < t.file.SizeBytes {
		before := t.offset
		err := t.pull(ctx)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err == nil:
			continue
		case !worthRetrying(err):
			return err
		case t.offset > before:
			try = 0
		}
		if try == len(t.waits) {
			return err
		}
		if err := pause(ctx, t.waits[try]); err != nil {
			return err
		}
		try++
	}
	return nil
}

func pause(ctx context.Context, wait time.Duration) error {
	return sleep(ctx, wait+rand.N(retryJitter)) //nolint:gosec // jitter, not a secret
}

func sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func worthRetrying(err error) bool {
	var disk *diskError
	var status *StatusError
	switch {
	case errors.As(err, &disk), errors.Is(err, ErrBlocked), errors.Is(err, errSource), errors.Is(err, errAnswer):
		return false
	case errors.As(err, &status):
		return status.Code >= http.StatusInternalServerError || status.Code == http.StatusTooManyRequests || status.Code == http.StatusRequestTimeout
	}
	return true
}

// pull makes one request and adds what it brings. A connection that brings nothing for a while is ended.
func (t *transfer) pull(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watch := time.AfterFunc(t.stall, cancel)
	defer watch.Stop()

	resp, err := t.catalog.open.OpenFrom(ctx, t.address, t.offset)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.Request == nil || resp.Request.URL == nil || !t.trusted(resp.Request.URL) {
		return errSource
	}
	switch {
	case resp.StatusCode == http.StatusPartialContent:
		if !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", t.offset)) {
			return errAnswer
		}
	case t.offset > 0: // the whole file again: this server does not continue one
		if err := t.startOver(); err != nil {
			return err
		}
	}
	return t.receive(ctx, resp.Body, func() { watch.Reset(t.stall) })
}

func (t *transfer) receive(ctx context.Context, body io.Reader, alive func()) error {
	body = io.LimitReader(body, t.file.SizeBytes-t.offset)
	buf := make([]byte, units.KiB(copyKiB))
	for {
		n, err := body.Read(buf)
		if n > 0 {
			alive()
			if _, werr := t.out.Write(buf[:n]); werr != nil {
				return &diskError{werr}
			}
			t.sum.Write(buf[:n])
			t.offset += int64(n)
			t.meter.add(int64(n), t.now())
			// The limit is read for each piece, so a change of it applies at once.
			if wait := t.pace.after(int64(n), t.limit(), t.now()); wait > 0 {
				if err := sleep(ctx, wait); err != nil {
					return err
				}
			}
		}
		if errors.Is(err, io.EOF) {
			if t.offset < t.file.SizeBytes {
				return errCutShort
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// reasonFor puts a failure into one sentence the owner can act on. Nothing the other side sent is repeated in it.
func (f *fetcher) reasonFor(err error) string {
	var disk *diskError
	var status *StatusError
	switch {
	case errors.Is(err, errChecksum):
		return "What arrived did not match the publisher's checksum, so it was deleted. Resume downloads it again."
	case errors.Is(err, errTaken):
		return "A file with this name is already in the model folder, so it was not replaced."
	case errors.Is(err, syscall.ENOSPC):
		return "The disk is full. Make room, then resume."
	case errors.As(err, &disk):
		return "The model folder could not be written to."
	case errors.Is(err, errSource):
		return "The file was offered from an address that is not Hugging Face's, so it was not used."
	case errors.Is(err, ErrBlocked):
		return "The network guardrails do not allow this computer to reach Hugging Face (huggingface.co) or its download servers (hf.co). Allow both under Settings, Guardrails, then resume."
	case errors.As(err, &status) && status.Code < http.StatusInternalServerError:
		return f.catalog.plainError(err).Error() + "."
	}
	return "The connection was lost several times. What has arrived is kept: resume when the connection is back."
}
