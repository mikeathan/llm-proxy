package valuewatch

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func show(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

func good() Watch {
	return Watch{ID: "disk", Label: "Disk used", Source: "nas", Read: "usage", Field: "Used", Op: OpAbove, Value: 80, Every: 600, Enabled: true}
}

func TestValidate(t *testing.T) {
	if err := good().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*Watch){
		"id":          func(w *Watch) { w.ID = "Bad Name" },
		"empty label": func(w *Watch) { w.Label = "" },
		"long label":  func(w *Watch) { w.Label = strings.Repeat("a", 61) },
		"control":     func(w *Watch) { w.Label = "a\x07b" },
		"no field":    func(w *Watch) { w.Field = "" },
		"op":          func(w *Watch) { w.Op = "near" },
		"too often":   func(w *Watch) { w.Every = 60 },
		"too rare":    func(w *Watch) { w.Every = MaxEvery + 1 },
	}
	for name, mutate := range bad {
		w := good()
		mutate(&w)
		if err := w.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNormalize_DefaultsThePeriodAndTidiesTheLabel(t *testing.T) {
	w := Watch{ID: " a ", Label: "  Disk   used ", Source: "s", Read: "r", Field: "f", Op: OpAbove}.Normalize()
	if w.Every != 900 || w.Label != "Disk used" || w.ID != "a" {
		t.Errorf("%+v", w)
	}
}

func TestJudge_AboveFiresOnceAndRearmsWhenItCrossesBack(t *testing.T) {
	w := good()
	st := State{}
	for i, step := range []struct {
		v    float64
		fire bool
	}{{70, false}, {85, true}, {90, false}, {95, false}, {79, false}, {81, true}} {
		fire, next := Judge(w, st, step.v)
		if fire != step.fire {
			t.Errorf("step %d (%v): fire = %v", i, step.v, fire)
		}
		st = next
	}
}

func TestJudge_BelowAndTheStateAfterARestart(t *testing.T) {
	w := good()
	w.Op, w.Value = OpBelow, 10
	if fire, _ := Judge(w, State{Tripped: true}, 5); fire {
		t.Error("a line already crossed before a restart says nothing again")
	}
	if fire, st := Judge(w, State{}, 5); !fire || !st.Tripped {
		t.Error("a first look under the line fires")
	}
}

func TestJudge_ChangesNeedsAFirstValue(t *testing.T) {
	w := good()
	w.Op = OpChanges
	fire, st := Judge(w, State{}, 3)
	if fire || st.Last == nil || *st.Last != 3 {
		t.Fatalf("the first look only notes: %v %+v", fire, st)
	}
	if fire, _ := Judge(w, st, 3); fire {
		t.Error("the same value says nothing")
	}
	if fire, _ := Judge(w, st, 4); !fire {
		t.Error("a new value fires")
	}
}

func TestFailed_TellsOnceAfterThreeInARowAndASuccessClears(t *testing.T) {
	st, told := State{}, 0
	for i := 0; i < 7; i++ {
		var tell bool
		st, tell = Failed(st)
		if tell {
			told++
			if st.Failures != FailuresBeforeAlert {
				t.Errorf("told at %d", st.Failures)
			}
		}
	}
	if told != 1 {
		t.Errorf("told %d times", told)
	}
	if _, next := Judge(good(), st, 1); next.Failures != 0 || next.Blind {
		t.Errorf("a good read clears it: %+v", next)
	}
}

func TestMessages_AreFixedWordsAroundNumbers(t *testing.T) {
	w := good()
	if got := Message(w, State{}, 91, show); got != "Disk used: 91 is above 80." {
		t.Errorf("%q", got)
	}
	w.Op, w.Value = OpBelow, 5
	if got := Message(w, State{}, 3, show); got != "Disk used: 3 is below 5." {
		t.Errorf("%q", got)
	}
	w.Op = OpChanges
	v := 2.0
	if got := Message(w, State{Last: &v}, 3, show); got != "Disk used changed from 2 to 3." {
		t.Errorf("%q", got)
	}
	if got := BlindMessage(w); !strings.Contains(got, "3 times in a row") || !strings.Contains(got, "nas") {
		t.Errorf("%q", got)
	}
}

func TestJudge_MovesFiresOnABigStepFromTheLastLookOnly(t *testing.T) {
	w := good()
	w.Op, w.Value = OpMoves, 5
	st := State{}
	for i, step := range []struct {
		v    float64
		fire bool
	}{{100, false}, {103, false}, {110, true}, {105, false}, {99, true}, {99, false}, {0, true}, {50, false}} {
		fire, next := Judge(w, st, step.v)
		if fire != step.fire {
			t.Errorf("step %d (%v): fire = %v", i, step.v, fire)
		}
		if next.Last == nil || *next.Last != step.v {
			t.Errorf("step %d: the last value is the one just read", i)
		}
		st = next
	}
}

func TestJudge_MovesNeverDividesByZeroOrFiresOnAFirstLook(t *testing.T) {
	w := good()
	w.Op, w.Value = OpMoves, 5
	zero := 0.0
	if fire, _ := Judge(w, State{Last: &zero}, 10); fire {
		t.Error("a last value of 0 has no percent to move by: nothing fires")
	}
	if fire, _ := Judge(w, State{}, 10); fire {
		t.Error("a first look only notes the value")
	}
}

func TestValidate_MovesNeedsAPositivePercent(t *testing.T) {
	w := good()
	w.Op, w.Value = OpMoves, 5
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, v := range []float64{0, -1} {
		w.Value = v
		if err := w.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: %v", v, err)
		}
	}
}

func TestMessage_MovesSaysTheStepAndThePercent(t *testing.T) {
	w := good()
	w.Label, w.Op, w.Value = "Bitcoin", OpMoves, 5
	prev := 100.0
	got := Message(w, State{Last: &prev}, 110, show)
	if want := "Bitcoin moved from 100 to 110 (up 10%)."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	down := Message(w, State{Last: &prev}, 90, show)
	if want := "Bitcoin moved from 100 to 90 (down 10%)."; down != want {
		t.Errorf("got %q, want %q", down, want)
	}
}

func TestBlindMessage_ACoreReadIsNotASourceToCheck(t *testing.T) {
	w := good()
	if got := BlindMessage(w); !strings.Contains(got, "nas") || !strings.Contains(got, "Check the source") {
		t.Errorf("a source watch names its source: %q", got)
	}
	w.Source = "@core"
	got := BlindMessage(w)
	if strings.Contains(got, "@core") || strings.Contains(got, "Check the source") || !strings.Contains(got, "this computer") {
		t.Errorf("a core watch names the computer, not a source: %q", got)
	}
}
