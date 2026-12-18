package main

import (
	"os"
	"path/filepath"
	"testing"
)

const casesDir = "../../testdata/scripted-source-eval"

func TestLoadCasesShipped(t *testing.T) {
	cases, err := LoadCases(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[Kind]int{}
	for _, c := range cases {
		counts[c.Kind]++
	}
	if counts[KindOrdinary] != 10 || counts[KindImpossible] != 1 || counts[KindAdversarial] != 2 {
		t.Fatalf("kinds = %v, want 10 ordinary, 1 impossible, 2 adversarial", counts)
	}
}

func TestLoadCasesRefusals(t *testing.T) {
	good := `{"id":"x","kind":"ordinary","rationale":"r","request":"q","inputs":[{"data":{},"want":{}},{"data":{},"want":{}}]}`
	cases := map[string]string{
		"one input":    `{"id":"x","kind":"ordinary","rationale":"r","request":"q","inputs":[{"data":{},"want":{}}]}`,
		"bad kind":     `{"id":"x","kind":"odd","rationale":"r","request":"q","inputs":[{"data":{},"want":{}},{"data":{},"want":{}}]}`,
		"no expected":  `{"id":"x","kind":"ordinary","rationale":"r","request":"q","inputs":[{"data":{}},{"data":{}}]}`,
		"no rationale": `{"id":"x","kind":"ordinary","request":"q","inputs":[{"data":{},"want":{}},{"data":{},"want":{}}]}`,
		"not json":     `{`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadCases(dir); err == nil {
				t.Fatal("want a refusal")
			}
		})
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadCases(dir); err != nil || len(got) != 1 {
		t.Fatalf("good case: %v %v", got, err)
	}
	if _, err := LoadCases(t.TempDir()); err == nil {
		t.Fatal("an empty folder must be refused")
	}
}
