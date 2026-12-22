package providers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Copied from a real llama-server --help: each entry is a shape the reader has to know.
const helpSample = `----- common params -----

-t,    --threads N                      number of CPU threads to use during generation (default: -1)
                                        (env: LLAMA_ARG_THREADS)
-fa,   --flash-attn [on|off|auto]       set Flash Attention use ('on', 'off', or 'auto', default: 'auto')
                                        (env: LLAMA_ARG_FLASH_ATTN)
-kvo,  --kv-offload, -nkvo, --no-kv-offload
                                        whether to enable KV cache offloading (default: enabled)
-ctk,  --cache-type-k TYPE              KV cache data type for K
                                        allowed values: f32, f16, q8_0,
                                        q4_0
                                        (default: f16)
-lm,   --load-mode MODE                 model loading mode (default: auto)
                                        - auto: mmap, unless a device does not support it
                                        - mmap+mlock: mmap + force system to keep model in RAM
-dev,  --device <dev1,dev2,..>          comma-separated list of devices to use for offloading
-ot,   --override-tensor <tensor name pattern>=<buffer type>,...
                                        override tensor buffer type

----- example-specific params -----

--fim-qwen-1.5b-default                 use default Qwen 2.5 Coder 1.5B (note: can download weights from the
                                        internet)
`

func TestParseLlamaHelp(t *testing.T) {
	got := ParseLlamaHelp(helpSample)
	want := []LlamaOption{
		{Flags: []string{"-t", "--threads"}, Value: "N", Default: "-1", Section: "common", Help: "number of CPU threads to use during generation (default: -1)"},
		{Flags: []string{"-fa", "--flash-attn"}, Value: "[on|off|auto]", Choices: []string{"on", "off", "auto"}, Default: "auto", Section: "common", Help: "set Flash Attention use ('on', 'off', or 'auto', default: 'auto')"},
		{Flags: []string{"-kvo", "--kv-offload", "-nkvo", "--no-kv-offload"}, Default: "enabled", Section: "common", Help: "whether to enable KV cache offloading (default: enabled)"},
		{Flags: []string{"-ctk", "--cache-type-k"}, Value: "TYPE", Choices: []string{"f32", "f16", "q8_0", "q4_0"}, Default: "f16", Section: "common", Help: "KV cache data type for K\nallowed values: f32, f16, q8_0,\nq4_0\n(default: f16)"},
		{Flags: []string{"-lm", "--load-mode"}, Value: "MODE", Choices: []string{"auto", "mmap+mlock"}, Default: "auto", Section: "common", Help: "model loading mode (default: auto)\n- auto: mmap, unless a device does not support it\n- mmap+mlock: mmap + force system to keep model in RAM"},
		{Flags: []string{"-dev", "--device"}, Value: "<dev1,dev2,..>", Section: "common", Help: "comma-separated list of devices to use for offloading"},
		{Flags: []string{"-ot", "--override-tensor"}, Value: "<tensor name pattern>=<buffer type>,...", Section: "common", Help: "override tensor buffer type"},
		{Flags: []string{"--fim-qwen-1.5b-default"}, Section: "example-specific", Help: "use default Qwen 2.5 Coder 1.5B (note: can download weights from the\ninternet)"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d options, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("option %d:\ngot  %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func fakeServer(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "llama-server")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLlamaInspector_AsksOnceUntilTheFileChanges(t *testing.T) {
	path := fakeServer(t, "")
	calls := 0
	l := &LlamaInspector{run: func(_ context.Context, _, flag string) (string, error) {
		if flag == "--version" {
			return "version: 7 (build 1)\nbuilt with GNU\n", nil
		}
		calls++
		return helpSample, nil
	}}
	for range 3 {
		info, err := l.Inspect(context.Background(), path)
		if err != nil || info.Version != "7 (build 1)" || len(info.Options) == 0 {
			t.Fatalf("info %+v err %v", info, err)
		}
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Inspect(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("asked %d times, want 2: once, and again after an update", calls)
	}
}

func TestLlamaInspector_SaysWhyThereAreNoOptions(t *testing.T) {
	for name, c := range map[string]struct{ binary, want string }{
		"not set":           {"", "no llama-server is set"},
		"missing":           {"/nonexistent/llama-server", "cannot be run"},
		"fails":             {fakeServer(t, "echo missing library libfoo.so >&2; exit 127"), "missing library libfoo.so"},
		"another program":   {fakeServer(t, "echo hello"), "is it llama-server?"},
		"not an executable": {t.TempDir(), "cannot be run"},
	} {
		if _, err := NewLlamaInspector().Inspect(context.Background(), c.binary); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

// A failure is not remembered: the owner fixes the program and looks again.
func TestLlamaInspector_TriesAgainAfterAFailure(t *testing.T) {
	fail := true
	l := &LlamaInspector{run: func(context.Context, string, string) (string, error) {
		if fail {
			return "", errors.New("busy")
		}
		return helpSample, nil
	}}
	path := fakeServer(t, "")
	if _, err := l.Inspect(context.Background(), path); err == nil {
		t.Fatal("want an error")
	}
	fail = false
	if _, err := l.Inspect(context.Background(), path); err != nil {
		t.Fatal(err)
	}
}

func TestRunForText_EndsAProgramThatHangs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := runForText(ctx, fakeServer(t, "sleep 30 & wait"), "--help"); err == nil {
		t.Error("want an error")
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
}
