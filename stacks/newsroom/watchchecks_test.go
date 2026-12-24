package newsroom

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// checkNow presses "Check now" on a watch and waits for it to end, as the page does by reading the watches.
func checkNow(t *testing.T, s *Stack, id string) check {
	t.Helper()
	got, err := s.Handle(context.Background(), stacksdk.Request{Method: "POST", Path: watchPath(id, "/run"), Params: map[string]string{"id": id}})
	if err != nil || got.Status != http.StatusAccepted {
		t.Fatalf("check now = %d, %v", got.Status, err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		out, err := s.Handle(context.Background(), stacksdk.Request{Method: "GET", Path: RouteWatches})
		if err != nil {
			t.Fatal(err)
		}
		var list []watchView
		if err := json.Unmarshal(out.Body, &list); err != nil {
			t.Fatal(err)
		}
		for _, w := range list {
			if w.Check != nil && !w.Check.Running {
				return *w.Check
			}
		}
	}
	t.Fatal("the check did not end")
	return check{}
}

func TestCheckNow_AnswersAtOnceAndTheWatchSaysHowItEnded(t *testing.T) {
	s := startEvery(t, "", &rssFetch{}, time.Hour)
	if _, err := s.Handle(context.Background(), stacksdk.Request{Method: "POST", Path: RouteWatches, Body: []byte(feedWatch)}); err != nil {
		t.Fatal(err)
	}
	if c := checkNow(t, s, "1"); c.Status != "baseline" || c.EndedAt.IsZero() {
		t.Errorf("check = %+v", c)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if left := s.checksLocked(time.Now().Add(checkKeep + time.Minute)); len(left) != 0 {
		t.Errorf("a check that ended long ago is still told: %+v", left)
	}
}

func TestNotForMe_CanBeTakenBack(t *testing.T) {
	s := startEvery(t, "", &rssFetch{}, time.Hour)
	post := func(path, body string) {
		t.Helper()
		if _, err := s.Handle(context.Background(), stacksdk.Request{Method: "POST", Path: path, Body: []byte(body)}); err != nil {
			t.Fatal(err)
		}
	}
	post(RouteWatches, feedWatch)
	checkNow(t, s, "1")
	post(RouteSkip, `{"ids":[1]}`)
	if s.store.UnreadCount() != 0 || len(s.store.List()[0].Examples.Skip) != 1 {
		t.Fatal("not for me takes the entry out and keeps an example")
	}
	post(RouteSkip, `{"ids":[1],"undo":true}`)
	if s.store.UnreadCount() != 1 || len(s.store.List()[0].Examples.Skip) != 0 {
		t.Errorf("taken back: unread %d, examples %+v", s.store.UnreadCount(), s.store.List()[0].Examples)
	}
}
