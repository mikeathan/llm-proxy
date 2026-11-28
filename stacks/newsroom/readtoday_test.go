package newsroom

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/newsroom/sources"
	"llm-proxy-stacks/newsroom/watches"
	"llm-proxy-stacks/sdk"
)

// "Read today" is the look-back list of what the watches read, with a count per reason; clearing it leaves the feed and the dedup memory alone.
func TestReadTodayAdmitsWhenAWatchHitItsCap(t *testing.T) {
	s := start(t, "", &rssFetch{})
	ctx := context.Background()
	s.Handle(ctx, stacksdk.Request{Method: "POST", Path: RouteWatches, Body: []byte(feedWatch)})
	store, _, _ := s.running()
	items := make([]sources.Item, watches.MaxReadLog)
	for i := range items {
		items[i] = sources.Item{Source: "x", Title: "t", Link: "https://e.example/" + string(rune('a'+i%26))}
	}
	_ = store.RecordRead(1, time.Now(), watches.ReadGroup{Reason: watches.ReasonSkipped, Items: items})
	got, err := s.Handle(ctx, stacksdk.Request{Method: "GET", Path: RouteReadToday, Query: "days=1&zone=UTC"})
	if err != nil || !strings.Contains(string(got.Body), `"capped":true`) {
		t.Fatalf("a full log must say the counts are a floor: %s, %v", got.Body, err)
	}
}

func TestReadTodayListsCountsAndClears(t *testing.T) {
	s := start(t, "", &rssFetch{})
	ctx := context.Background()
	s.Handle(ctx, stacksdk.Request{Method: "POST", Path: RouteWatches, Body: []byte(feedWatch)})
	store, _, _ := s.running()
	now := time.Now()
	it := func(title string) []sources.Item {
		return []sources.Item{{Source: "x", Title: title, Link: "https://e.example/" + title}}
	}
	_ = store.RecordRead(1, now, watches.ReadGroup{Reason: watches.ReasonSent, Items: it("sent one")}, watches.ReadGroup{Reason: watches.ReasonSkipped, Items: it("ad")})
	_ = store.AddEntries(1, it("found"), watches.Marks{}, now)

	got, err := s.Handle(ctx, stacksdk.Request{Method: "GET", Path: RouteReadToday, Query: "days=1&zone=UTC"})
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Total  int            `json:"total"`
		Counts map[string]int `json:"counts"`
		Items  []struct {
			Title  string `json:"title"`
			Reason string `json:"reason"`
		} `json:"items"`
	}
	if err := json.Unmarshal(got.Body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 2 || out.Counts["sent"] != 1 || out.Counts["skipped"] != 1 || len(out.Items) != 2 {
		t.Fatalf("read today = %s", got.Body)
	}
	if _, err := s.Handle(ctx, stacksdk.Request{Method: "GET", Path: RouteReadToday, Query: "days=9"}); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
		t.Errorf("days beyond the log's retention is invalid, got %v", err)
	}

	cleared, err := s.Handle(ctx, stacksdk.Request{Method: "POST", Path: RouteReadTodayClear})
	if err != nil || cleared.Status != http.StatusOK || !strings.Contains(string(cleared.Body), `"cleared":2`) {
		t.Fatalf("clear = %v %s, %v", cleared.Status, cleared.Body, err)
	}
	again, _ := s.Handle(ctx, stacksdk.Request{Method: "GET", Path: RouteReadToday, Query: "days=1"})
	if !strings.Contains(string(again.Body), `"total":0`) {
		t.Errorf("the list is empty after clearing: %s", again.Body)
	}
	if feed, _ := s.Handle(ctx, stacksdk.Request{Method: "GET", Path: RouteFeed}); !strings.Contains(string(feed.Body), "found") {
		t.Errorf("clearing the list must leave the feed: %s", feed.Body)
	}
}
