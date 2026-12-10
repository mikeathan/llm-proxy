package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testLimits = Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 2 << 20, MaxEntries: 100}

type tarEntry struct {
	name string
	body string
	kind byte
	link string
}

// craft makes an archive by hand, so a test can hold what Write never writes.
func craft(t *testing.T, m *Manifest, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if m != nil {
		data, _ := json.Marshal(m)
		mustWrite(t, tw, &tar.Header{Name: ManifestName, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg}, data)
	}
	for _, e := range entries {
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Mode: 0o600, Typeflag: kind, Linkname: e.link}
		if kind == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		mustWrite(t, tw, hdr, []byte(e.body))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mustWrite(t *testing.T, tw *tar.Writer, hdr *tar.Header, body []byte) {
	t.Helper()
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if hdr.Typeflag == tar.TypeReg {
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
}

func manifestOf(entries ...string) *Manifest {
	return &Manifest{Format: FormatVersion, Version: "v", Entries: entries}
}

func TestStageRefuses(t *testing.T) {
	cases := []struct {
		name string
		data func(t *testing.T) []byte
		want error
	}{
		{"not gzip", func(*testing.T) []byte { return []byte("plain text") }, ErrNotBackup},
		{"no manifest", func(t *testing.T) []byte { return craft(t, nil, tarEntry{name: "settings.yml", body: "x"}) }, ErrNotBackup},
		{"newer format", func(t *testing.T) []byte {
			return craft(t, &Manifest{Format: FormatVersion + 1, Entries: []string{"a"}})
		}, ErrNewerFormat},
		{"climbs out", func(t *testing.T) []byte {
			return craft(t, manifestOf("meta"), tarEntry{name: "meta/../../evil", body: "x"})
		}, ErrUnsafeEntry},
		{"absolute", func(t *testing.T) []byte {
			return craft(t, manifestOf("etc"), tarEntry{name: "/etc/passwd", body: "x"})
		}, ErrUnsafeEntry},
		{"a link", func(t *testing.T) []byte {
			return craft(t, manifestOf("meta"), tarEntry{name: "meta/l", kind: tar.TypeSymlink, link: "/etc/passwd"})
		}, ErrUnsafeEntry},
		{"a secret", func(t *testing.T) []byte {
			return craft(t, manifestOf("secrets.json"), tarEntry{name: "secrets.json", body: "x"})
		}, ErrUnsafeEntry},
		{"not in the manifest", func(t *testing.T) []byte {
			return craft(t, manifestOf("meta"), tarEntry{name: "settings.yml", body: "x"})
		}, ErrUnsafeEntry},
		{"a WAL file", func(t *testing.T) []byte {
			return craft(t, manifestOf("orchestrator.db-wal"), tarEntry{name: "orchestrator.db-wal", body: "x"})
		}, ErrUnsafeEntry},
		{"the same file twice", func(t *testing.T) []byte {
			return craft(t, manifestOf("a"), tarEntry{name: "a", body: "1"}, tarEntry{name: "a", body: "2"})
		}, ErrUnsafeEntry},
		{"a file over the cap", func(t *testing.T) []byte {
			return craft(t, manifestOf("big"), tarEntry{name: "big", body: strings.Repeat("x", int(testLimits.MaxFileBytes)+1)})
		}, ErrTooLarge},
		{"a damaged database", func(t *testing.T) []byte {
			return craft(t, manifestOf("x.db"), tarEntry{name: "x.db", body: strings.Repeat("not sqlite ", 20)})
		}, ErrDamaged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			_, err := Stage(context.Background(), bytes.NewReader(tc.data(t)), testPolicy(root), testLimits)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Stage = %v, want %v", err, tc.want)
			}
			if _, err := os.Stat(filepath.Join(root, PendingDir)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("a refused upload left the restore folder behind (%v)", err)
			}
			if _, err := os.Stat(filepath.Join(root, "evil")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("a refused upload wrote outside the restore folder")
			}
		})
	}
}

func TestStageRefusesTooManyEntries(t *testing.T) {
	root := t.TempDir()
	entries := []tarEntry{}
	for range testLimits.MaxEntries + 1 {
		entries = append(entries, tarEntry{name: "meta/", kind: tar.TypeDir})
	}
	_, err := Stage(context.Background(), bytes.NewReader(craft(t, manifestOf("meta"), entries...)), testPolicy(root), testLimits)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Stage = %v, want ErrTooLarge", err)
	}
}

func TestStageMarksAWholeUpload(t *testing.T) {
	src := sampleRoot(t)
	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, testPolicy(src), "v9"); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	sum, err := Stage(context.Background(), &buf, testPolicy(dst), testLimits)
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if sum.Version != "v9" || sum.Files != 3 {
		t.Fatalf("summary = %+v, want version v9 and 3 files", sum)
	}
	got, ok := Pending(dst)
	if !ok || got.Files != sum.Files {
		t.Fatalf("Pending = %+v, %v; want the staged summary", got, ok)
	}
	if err := CancelPending(dst); err != nil {
		t.Fatal(err)
	}
	if _, ok := Pending(dst); ok {
		t.Fatal("a cancelled restore is still pending")
	}
}
