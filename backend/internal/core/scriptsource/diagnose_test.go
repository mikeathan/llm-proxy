package scriptsource

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/platform/scriptrun"
)

func TestDiagnoseReadsTheErrorNameAndTheScriptLine(t *testing.T) {
	text := `prlimit failed: exit status 1: Traceback (most recent call last): | File "script.py", line 7, in <module> | size = it["MediaSources"][0]["Size"] | KeyError: 'MediaSources'`
	d := Diagnose(text)
	if d.Class != "KeyError" || d.Line != 7 {
		t.Fatalf("diagnosis = %+v", d)
	}
	code := "import json\n\n\n\n\n\nfor it in items:\n    size = it[\"MediaSources\"][0][\"Size\"]\n"
	if got := d.Describe(code); got != `KeyError on line 7: for it in items:` {
		t.Fatalf("describe = %q", got)
	}
}

// The error's own message can quote a value of the owner's data: only the name and the line may come out of the text.
func TestDiagnoseNeverKeepsTheErrorMessage(t *testing.T) {
	text := `Traceback (most recent call last): | File "script.py", line 3, in <module> | int(x) | ValueError: invalid literal for int() with base 10: 'top-secret-name'`
	d := Diagnose(text)
	got := d.Describe("a\nb\nint(x)\n")
	if d.Class != "ValueError" || strings.Contains(got, "secret") || strings.Contains(got, "invalid literal") {
		t.Fatalf("describe = %q (%+v)", got, d)
	}
}

func TestDiagnoseLeavesOutNamesNotOnTheList(t *testing.T) {
	d := Diagnose(`Traceback (most recent call last): | File "script.py", line 1, in <module> | SecretNameError: x`)
	if d.Class != "" || d.Line != 1 {
		t.Fatalf("diagnosis = %+v", d)
	}
	if got := Diagnose("not a traceback at all"); got != (Diagnosis{}) || got.Describe("x") != "" {
		t.Fatalf("diagnosis = %+v", got)
	}
	if got := Diagnose(`json.decoder.JSONDecodeError: Expecting value`); got.Class != "JSONDecodeError" {
		t.Fatalf("a dotted name = %+v", got)
	}
}

func TestSourceLineIsCutAndBoundsChecked(t *testing.T) {
	long := strings.Repeat("x", 400)
	if got := (Diagnosis{Line: 1}).Source(long); len([]rune(got)) > maxSourceRunes+1 {
		t.Fatalf("source not cut: %d", len(got))
	}
	if (Diagnosis{Line: 9}).Source("one line") != "" || (Diagnosis{}).Source("one line") != "" {
		t.Fatal("a line outside the script was shown")
	}
}

func TestAFailedRunKeepsItsFixedSentenceAndItsDiagnosis(t *testing.T) {
	r := &fakeRunner{res: scriptrun.Result{Err: errors.New(`prlimit failed: exit status 1: Traceback (most recent call last): | File "script.py", line 2, in <module> | KeyError: 'x'`)}}
	_, err := okDef(t).Apply(context.Background(), r, json.RawMessage(`{"items":[{"name":"a","qty":2}]}`))
	if !errors.Is(err, ErrScriptFailed) || err.Error() != ErrScriptFailed.Error() {
		t.Fatalf("err = %v", err)
	}
	var fe *FailedError
	if !errors.As(err, &fe) || fe.Class != "KeyError" || fe.Line != 2 {
		t.Fatalf("the diagnosis is not reachable: %+v", fe)
	}
}
