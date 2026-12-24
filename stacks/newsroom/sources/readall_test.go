package sources

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// hostFetch counts the requests under way at each server and fails the addresses listed until their count runs out.
type hostFetch struct {
	mu        sync.Mutex
	now, most map[string]int
	fails     map[string]int
	calls     int
}

func (h *hostFetch) Get(_ context.Context, req stacksdk.FetchRequest) (stacksdk.FetchResponse, error) {
	host := strings.Split(req.URL, "/")[2]
	h.mu.Lock()
	h.calls++
	h.now[host]++
	h.most[host] = max(h.most[host], h.now[host])
	fail := h.fails[req.URL] > 0
	h.fails[req.URL]--
	h.mu.Unlock()
	time.Sleep(2 * time.Millisecond)
	h.mu.Lock()
	h.now[host]--
	h.mu.Unlock()
	if fail {
		return stacksdk.FetchResponse{}, stacksdk.Errorf(stacksdk.CodeInternal, "the request failed")
	}
	return stacksdk.FetchResponse{Body: []byte(rss(`<item><title>` + req.URL + `</title><link>` + req.URL + `</link></item>`))}, nil
}

func TestReadAll_KeepsTheOrderAsksOneServerOneThingAtATimeAndRetriesOnce(t *testing.T) {
	var specs []Spec
	for _, u := range []string{"https://a.example/1", "https://b.example/1", "https://a.example/2", "https://a.example/3", "https://c.example/1"} {
		specs = append(specs, Spec{Kind: KindFeed, Label: u, Target: u})
	}
	f := &hostFetch{now: map[string]int{}, most: map[string]int{}, fails: map[string]int{"https://a.example/2": 1, "https://c.example/1": 2}}
	got := (&Registry{Fetch: f, RetryAfter: time.Millisecond}).ReadAll(context.Background(), specs)
	for i, r := range got[:4] {
		if r.Err != nil || len(r.Items) != 1 || r.Items[0].Title != specs[i].Target {
			t.Errorf("read %d = %+v", i, r)
		}
	}
	if got[4].Err == nil || f.calls != 7 {
		t.Errorf("a source that fails twice is a failure, asked twice: %+v, %d calls", got[4], f.calls)
	}
	if f.most["a.example"] != 1 {
		t.Errorf("%d requests at once to one server", f.most["a.example"])
	}
}
