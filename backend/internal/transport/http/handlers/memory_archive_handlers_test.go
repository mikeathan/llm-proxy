package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/platform/memory"
)

func archiveReq(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("workspace", "ws-1")
	return req
}

func seededLater(t *testing.T) (*MemoryHandlers, *memory.Store, int64) {
	t.Helper()
	store := newTestMemoryStore(t)
	id, err := store.Insert(context.Background(), memory.NewEntry{WorkspaceID: "ws-1", MemoryType: memory.LongTerm, Title: "t", Content: "never used fact", Source: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	h := NewMemoryHandlers(store)
	h.now = func() time.Time { return time.Now().AddDate(0, 0, 60) } // the fact is now 60 days old
	return h, store, id
}

func TestStaleList_ProposesAnUnusedOldFactAndChangesNothing(t *testing.T) {
	h, store, id := seededLater(t)
	rr := httptest.NewRecorder()
	h.ListStale(rr, archiveReq("GET", "/admin/api/memory/ws-1/stale", ""))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	body := decodeJSONMap(t, rr)
	items, _ := body["proposals"].([]any)
	if len(items) != 1 || body["after_days"] != float64(memory.StaleAfterDays) {
		t.Fatalf("want one proposal and the threshold: %v", body)
	}
	if e, _ := store.Get(context.Background(), "ws-1", id); e == nil {
		t.Fatal("listing proposals must not change the store")
	}
}

func TestArchiveThenRestore_RoundTripsThroughTheAPI(t *testing.T) {
	h, store, id := seededLater(t)
	rr := httptest.NewRecorder()
	h.ArchiveStale(rr, archiveReq("POST", "/admin/api/memory/ws-1/archive", `{"ids":[`+strconv.FormatInt(id, 10)+`]}`))
	if rr.Code != http.StatusOK {
		t.Fatalf("archive status %d: %s", rr.Code, rr.Body.String())
	}
	out := decodeJSONMap(t, rr)
	run, _ := out["run"].(string)
	if run == "" || len(out["archived"].([]any)) != 1 {
		t.Fatalf("archive response: %v", out)
	}
	if e, _ := store.Get(context.Background(), "ws-1", id); e != nil {
		t.Fatal("the fact must be out of the live store")
	}

	rr = httptest.NewRecorder()
	h.ListArchived(rr, archiveReq("GET", "/admin/api/memory/ws-1/archived", ""))
	if got := decodeJSONMap(t, rr)["archived"].([]any); len(got) != 1 {
		t.Fatalf("archived list: %v", got)
	}

	rr = httptest.NewRecorder()
	h.RestoreArchived(rr, archiveReq("POST", "/admin/api/memory/ws-1/archive/restore", `{"run":"`+run+`"}`))
	if rr.Code != http.StatusOK || decodeJSONMap(t, rr)["restored"] != float64(1) {
		t.Fatalf("restore: %d %s", rr.Code, rr.Body.String())
	}
	if e, _ := store.Get(context.Background(), "ws-1", id); e == nil {
		t.Fatal("the fact must be back")
	}
}

func TestArchiveAndRestore_RefuseBadRequests(t *testing.T) {
	h, _, _ := seededLater(t)
	for name, tc := range map[string]struct {
		call func(http.ResponseWriter, *http.Request)
		body string
	}{
		"archive with no ids":        {h.ArchiveStale, `{"ids":[]}`},
		"archive with bad json":      {h.ArchiveStale, `{`},
		"archive with too many ids":  {h.ArchiveStale, `{"ids":[` + strings.Repeat("1,", maxArchiveIDs) + `1]}`},
		"restore with nothing named": {h.RestoreArchived, `{}`},
	} {
		rr := httptest.NewRecorder()
		tc.call(rr, archiveReq("POST", "/x", tc.body))
		if rr.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d: %s", name, rr.Code, rr.Body.String())
		}
	}
}

func TestKeep_StopsTheSweepProposingAFact(t *testing.T) {
	h, _, id := seededLater(t)
	rr := httptest.NewRecorder()
	h.KeepFacts(rr, archiveReq("POST", "/admin/api/memory/ws-1/keep", `{"ids":[`+strconv.FormatInt(id, 10)+`]}`))
	if rr.Code != http.StatusOK || decodeJSONMap(t, rr)["kept"] != float64(1) {
		t.Fatalf("keep: %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	h.ListStale(rr, archiveReq("GET", "/admin/api/memory/ws-1/stale", ""))
	if items, _ := decodeJSONMap(t, rr)["proposals"].([]any); len(items) != 0 {
		t.Fatalf("a kept fact must not be proposed: %v", items)
	}
	rr = httptest.NewRecorder()
	h.KeepFacts(rr, archiveReq("POST", "/x", `{"ids":[]}`))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("keep with no ids: want 400, got %d", rr.Code)
	}
}

// A handler built without NewMemoryHandlers (route tests do) must not panic on a nil clock.
func TestStaleList_ZeroValueHandlersUseTheRealClock(t *testing.T) {
	h := &MemoryHandlers{store: newTestMemoryStore(t)}
	rr := httptest.NewRecorder()
	h.ListStale(rr, archiveReq("GET", "/admin/api/memory/ws-1/stale", ""))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
}

func TestDuplicates_ListThenArchiveTheCopyAndKeepTheKeeper(t *testing.T) {
	store := newTestMemoryStore(t)
	ctx := context.Background()
	add := func(c string) int64 {
		id, err := store.Insert(ctx, memory.NewEntry{WorkspaceID: "ws-1", MemoryType: memory.LongTerm, Title: c, Content: c, Source: "agent"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	keep, dup := add("Backups run at 03:00 every night"), add("backups run at 03:00 every night.")
	h := NewMemoryHandlers(store)

	rr := httptest.NewRecorder()
	h.ListDuplicates(rr, archiveReq("GET", "/admin/api/memory/ws-1/duplicates", ""))
	groups, _ := decodeJSONMap(t, rr)["groups"].([]any)
	if rr.Code != http.StatusOK || len(groups) != 1 {
		t.Fatalf("status %d, groups %v", rr.Code, groups)
	}

	rr = httptest.NewRecorder()
	h.ArchiveDuplicates(rr, archiveReq("POST", "/admin/api/memory/ws-1/archive-duplicates", `{"ids":[`+strconv.FormatInt(keep, 10)+`,`+strconv.FormatInt(dup, 10)+`]}`))
	body := decodeJSONMap(t, rr)
	if archived, _ := body["archived"].([]any); len(archived) != 1 || archived[0] != float64(dup) {
		t.Fatalf("only the copy goes: %v", body)
	}
	if e, _ := store.Get(ctx, "ws-1", keep); e == nil {
		t.Fatal("the kept fact must stay")
	}

	rr = httptest.NewRecorder()
	h.ArchiveDuplicates(rr, archiveReq("POST", "/admin/api/memory/ws-1/archive-duplicates", `{"ids":[]}`))
	if rr.Code != http.StatusBadRequest {
		t.Errorf("an empty list is a 400, got %d", rr.Code)
	}
}
