package modelstats

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newStore(t *testing.T) (*Store, *clock, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "model-stats.json")
	c := &clock{t: time.Date(2026, 11, 24, 10, 0, 0, 0, time.Local)}
	s, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, path
}

func TestRecord_CountsCallsTokensFailuresAndSpeedPerModel(t *testing.T) {
	s, _, _ := newStore(t)
	s.Record(Call{Model: "Qwen3.5", Local: true, PromptTokens: 100, CompletionTokens: 50, TokensPerSec: 40})
	s.Record(Call{Model: "Qwen3.5", Local: true, PromptTokens: 10, CompletionTokens: 5, TokensPerSec: 60})
	s.Record(Call{Model: "Qwen3.5", Local: true, Failed: true})
	s.Record(Call{Model: "deepseek", PromptTokens: 7, CompletionTokens: 3})
	rep := s.Snapshot(7)
	if len(rep.Today) != 2 || rep.Today[0].Model != "Qwen3.5" {
		t.Fatalf("today: %+v", rep.Today)
	}
	q := rep.Today[0]
	if q.Calls != 3 || q.Failed != 1 || q.PromptTokens != 110 || q.CompletionTokens != 55 || q.TokensPerSec != 50 || !q.Local {
		t.Errorf("qwen: %+v", q)
	}
	if d := rep.Today[1]; d.Local || d.Calls != 1 || d.TokensPerSec != 0 {
		t.Errorf("a cloud call has no speed: %+v", d)
	}
	if last := rep.Days[len(rep.Days)-1]; last.Local != 3 || last.Cloud != 1 || last.Date != "2026-11-24" {
		t.Errorf("today's totals: %+v", last)
	}
}

// The calls of today are also counted by the hour they ended, local and cloud apart, so the panel can show when the day was busy.
func TestSnapshot_CountsTodaysCallsByHourAndKeepsThemAcrossARestart(t *testing.T) {
	s, c, path := newStore(t)
	s.Record(Call{Model: "a", Local: true}) // 10:00
	c.t = c.t.Add(30 * time.Minute)
	s.Record(Call{Model: "a", Local: true})
	c.t = c.t.Add(3 * time.Hour) // 13:30
	s.Record(Call{Model: "b"})
	rep := s.Snapshot(1)
	if len(rep.Hours) != 24 || rep.Hours[10] != (HourTotal{Local: 2}) || rep.Hours[13] != (HourTotal{Cloud: 1}) || rep.Hours[0] != (HourTotal{}) {
		t.Fatalf("hours: %+v", rep.Hours)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	back, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Snapshot(1).Hours; got[10].Local != 2 || got[13].Cloud != 1 {
		t.Errorf("hours after a restart: %+v", got)
	}
	// Tomorrow starts empty.
	c.t = c.t.AddDate(0, 0, 1)
	if got := back.Snapshot(1).Hours; got[10].Local != 0 {
		t.Errorf("a new day has no hours: %+v", got)
	}
}

// A file written before the hours existed has no "hours" key; it still loads, with the day's counts intact and every hour at zero.
func TestOpen_ReadsAFileFromBeforeTheHoursExisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model-stats.json")
	old := `{"version":1,"days":{"2026-11-24":[{"model":"Qwen3.5","local":true,"calls":4,"failed":0,"prompt_tokens":10,"completion_tokens":5}]}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 11, 24, 10, 0, 0, 0, time.Local)}
	s, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	rep := s.Snapshot(1)
	if rep.Days[0].Local != 4 || len(rep.Hours) != 24 || rep.Hours[10] != (HourTotal{}) {
		t.Errorf("old file: %+v", rep)
	}
}

func TestSnapshot_GivesEachDayOldestFirstWithZeroDaysFilledIn(t *testing.T) {
	s, c, _ := newStore(t)
	s.Record(Call{Model: "a", Local: true})
	c.t = c.t.AddDate(0, 0, 2)
	s.Record(Call{Model: "b"})
	rep := s.Snapshot(3)
	if len(rep.Days) != 3 || rep.Days[0].Local != 1 || rep.Days[1] != (DayTotal{Date: "2026-11-25"}) || rep.Days[2].Cloud != 1 {
		t.Errorf("days: %+v", rep.Days)
	}
	if len(rep.Today) != 1 || rep.Today[0].Model != "b" {
		t.Errorf("today is only today's: %+v", rep.Today)
	}
	if got := len(s.Snapshot(0).Days); got != 1 {
		t.Errorf("at least one day: %d", got)
	}
	if got := len(s.Snapshot(1000).Days); got != RetainDays {
		t.Errorf("at most %d days: %d", RetainDays, got)
	}
}

func TestRecord_KeepsOneDayTableBoundedAndDropsOldDays(t *testing.T) {
	s, c, _ := newStore(t)
	for i := range MaxModelsPerDay + 20 {
		s.Record(Call{Model: strings.Repeat("m", 1) + string(rune('A'+i%26)) + strings.Repeat("x", i)})
	}
	if got := len(s.Snapshot(1).Today); got != MaxModelsPerDay+1 {
		t.Errorf("rows %d, want %d (the table plus %q)", got, MaxModelsPerDay, OtherModels)
	}
	var calls int
	for _, u := range s.Snapshot(1).Today {
		calls += u.Calls
	}
	if calls != MaxModelsPerDay+20 {
		t.Errorf("a call was lost: %d", calls)
	}
	c.t = c.t.AddDate(0, 0, RetainDays)
	s.Record(Call{Model: "new"})
	if _, old := s.days["2026-11-24"]; old {
		t.Error("an old day is still kept")
	}
}

func TestRecord_ModelNamesAreOnePlainShortLine(t *testing.T) {
	s, _, _ := newStore(t)
	s.Record(Call{Model: "  weird\x00 \n name\t "})
	s.Record(Call{Model: ""})
	s.Record(Call{Model: strings.Repeat("é", 500)})
	for _, u := range s.Snapshot(1).Today {
		if strings.ContainsAny(u.Model, "\x00\n") || len([]rune(u.Model)) > maxModelName {
			t.Errorf("not clean: %q", u.Model)
		}
	}
	if s.Snapshot(1).Today[0].Model == "" {
		t.Error("empty name")
	}
}

func TestStore_FlushAndOpenKeepTheCounts(t *testing.T) {
	s, c, path := newStore(t)
	s.Record(Call{Model: "a", Local: true, PromptTokens: 5, TokensPerSec: 30})
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != fileMode {
		t.Fatalf("file: %v %v", info, err)
	}
	again, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Snapshot(1).Today
	if len(got) != 1 || got[0].Calls != 1 || got[0].PromptTokens != 5 || got[0].TokensPerSec != 30 || !got[0].Local {
		t.Errorf("after reopening: %+v", got)
	}
}

func TestOpen_AFileThatCannotBeReadStartsEmptyAndSaysWhy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model-stats.json")
	if err := os.WriteFile(path, []byte("{not json"), fileMode); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path, time.Now)
	if err == nil || s == nil || len(s.Snapshot(1).Today) != 0 {
		t.Fatalf("store %v err %v", s, err)
	}
	s.Record(Call{Model: "a"})
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if again, err := Open(path, time.Now); err != nil || len(again.Snapshot(1).Today) != 1 {
		t.Errorf("the next write did not replace the bad file: %v", err)
	}
}

func TestRecord_WritesAtMostOnceAMinuteAndFlushWritesTheRest(t *testing.T) {
	s, c, path := newStore(t)
	s.Record(Call{Model: "a"})
	if _, err := os.Stat(path); err == nil {
		t.Fatal("written on the first call, inside the minute")
	}
	c.t = c.t.Add(saveEvery)
	s.Record(Call{Model: "a"})
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("not written after a minute: %v", err)
	}
	stat1, _ := os.Stat(path)
	s.Record(Call{Model: "a"})
	if stat2, _ := os.Stat(path); !stat2.ModTime().Equal(stat1.ModTime()) {
		t.Error("written again inside the minute")
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if again, _ := Open(path, c.now); again.Snapshot(1).Today[0].Calls != 3 {
		t.Error("Flush did not write the last call")
	}
	if err := s.Flush(); err != nil {
		t.Errorf("a second Flush with nothing new: %v", err)
	}
}

func TestStore_IsSafeForConcurrentCalls(t *testing.T) {
	s, _, _ := newStore(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				s.Record(Call{Model: "a", Local: true})
				_ = s.Snapshot(7)
			}
		}()
	}
	wg.Wait()
	if got := s.Snapshot(1).Today[0].Calls; got != 1000 {
		t.Errorf("calls %d", got)
	}
}

// Record and Flush write from different goroutines. A snapshot taken earlier must never replace a newer one that is already on disk, or the newest counts are lost.
func TestStore_AnOlderSnapshotNeverReplacesANewerOne(t *testing.T) {
	s, c, path := newStore(t)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				s.mu.Lock()
				c.t = c.t.Add(saveEvery) // every call is due for a write, so writes race
				s.mu.Unlock()
				s.Record(Call{Model: "a", Local: true})
				if (g+i)%7 == 0 {
					_ = s.Flush()
				}
			}
		}()
	}
	wg.Wait()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk, inMemory int
	for _, u := range again.Snapshot(RetainDays).Days {
		onDisk += u.Local
	}
	for _, u := range s.Snapshot(RetainDays).Days {
		inMemory += u.Local
	}
	if inMemory != 800 || onDisk != inMemory {
		t.Errorf("in memory %d, on disk %d, want both 800", inMemory, onDisk)
	}
}

// Unattended calls are counted as a slice of the same rows: the per-model rows keep their shape, and today's autonomous totals are one more read.
func TestRecord_CountsAutonomousCallsAndCachedTokensWithoutSplittingTheModelRows(t *testing.T) {
	s, _, _ := newStore(t)
	s.Record(Call{Model: "deepseek", PromptTokens: 100, CompletionTokens: 10, CachedTokens: 60})
	s.Record(Call{Model: "deepseek", PromptTokens: 200, CompletionTokens: 20, CachedTokens: 150, Autonomous: true})
	s.Record(Call{Model: "deepseek", Failed: true, Autonomous: true})
	rep := s.Snapshot(1)
	if len(rep.Today) != 1 {
		t.Fatalf("one row per model, got %+v", rep.Today)
	}
	if u := rep.Today[0]; u.Calls != 3 || u.PromptTokens != 300 || u.CompletionTokens != 30 || u.CachedTokens != 210 {
		t.Errorf("row: %+v", u)
	}
	want := Autonomous{Calls: 2, Failed: 1, PromptTokens: 200, CompletionTokens: 20, CachedTokens: 150}
	if got := s.AutonomousToday(); got != want {
		t.Errorf("autonomous today = %+v, want %+v", got, want)
	}
	if rep.Autonomous != want {
		t.Errorf("report carries %+v", rep.Autonomous)
	}
}

// A file written before these fields existed still loads, and a model past the daily bound shares the "other models" row, autonomous slice included.
func TestOpen_ReadsAFileWithoutTheNewFieldsAndKeepsTheModelBound(t *testing.T) {
	s, _, path := newStore(t)
	old := `{"version":1,"days":{"2026-11-24":[{"model":"a","local":true,"calls":2,"failed":0,"prompt_tokens":5,"completion_tokens":1}]}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 11, 24, 10, 0, 0, 0, time.Local)}
	loaded, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	if rep := loaded.Snapshot(1); len(rep.Today) != 1 || rep.Today[0].Calls != 2 || loaded.AutonomousToday() != (Autonomous{}) {
		t.Fatalf("old file: %+v", rep.Today)
	}
	for i := 0; i < MaxModelsPerDay+5; i++ {
		s.Record(Call{Model: strings.Repeat("m", 1) + string(rune('a'+i%26)) + string(rune('A'+i/26)), Autonomous: true})
	}
	rep := s.Snapshot(1)
	if len(rep.Today) > MaxModelsPerDay+1 {
		t.Fatalf("the daily model bound must hold: %d rows", len(rep.Today))
	}
	if s.AutonomousToday().Calls != MaxModelsPerDay+5 {
		t.Fatalf("no autonomous call may be lost to the bound: %+v", s.AutonomousToday())
	}
}
