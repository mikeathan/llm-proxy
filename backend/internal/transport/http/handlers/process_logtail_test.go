package handlers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLog(t *testing.T, content string) *os.File {
	t.Helper()
	p := filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestReadLogSince_FullTailStartsOnALineBoundary(t *testing.T) {
	f := writeLog(t, "aaaa\nbbbb\ncccc\n")
	// A 7-byte window starts inside "bbbb": the partial line is dropped.
	got, err := readLogSince(f, -1, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "cccc\n" || !got.Reset || got.Next != 15 {
		t.Fatalf("got %+v", got)
	}
}

func TestReadLogSince_IncrementalReturnsOnlyNewCompleteLines(t *testing.T) {
	f := writeLog(t, "aaaa\nbbbb\ncc")
	got, err := readLogSince(f, 5, 1024)
	if err != nil {
		t.Fatal(err)
	}
	// "cc" has no newline yet: it is held back for the next poll.
	if got.Text != "bbbb\n" || got.Reset || got.Next != 10 {
		t.Fatalf("got %+v", got)
	}
	again, _ := readLogSince(f, got.Next, 1024)
	if again.Text != "" || again.Reset || again.Next != 10 {
		t.Fatalf("idle poll got %+v", again)
	}
}

func TestReadLogSince_TruncationResets(t *testing.T) {
	f := writeLog(t, "new\n")
	got, err := readLogSince(f, 500, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Reset || got.Text != "new\n" || got.Next != 4 {
		t.Fatalf("got %+v", got)
	}
}

func TestReadLogSince_GapBeyondWindowResets(t *testing.T) {
	f := writeLog(t, strings.Repeat("line\n", 100))
	got, err := readLogSince(f, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Reset || len(got.Text) > 50 || !strings.HasSuffix(got.Text, "\n") {
		t.Fatalf("got %+v", got)
	}
}
