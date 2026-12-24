package places

import (
	"context"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// TestLive asks the real servers about public landmarks. Run it by hand after a change of what is read from them: PLACES_LIVE=1 go test . -run TestLive -v
func TestLive(t *testing.T) {
	if os.Getenv("PLACES_LIVE") == "" {
		t.Skip("set PLACES_LIVE=1 to ask the real servers")
	}
	s := New()
	if err := s.Start(t.Context(), stacksdk.Host{Config: &fakeConfig{enabled: true}, DataDir: memDir{map[string][]byte{}}, Fetch: liveFetch{}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		near, what string
		km         float64
	}{{"Eiffel Tower, Paris", "interesting", 1.5}, {"Eiffel Tower, Paris", "interesting", 5}, {"Llanberis", "things to do", 3}, {"Stonehenge", "pubs", 5}, {"Shibuya", "museums", 2}, {"Eiffel Tower, Paris", "thai restaurant", 1}} {
		at, _, err := s.centerFor(t.Context(), c.near)
		if err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		r, err := s.find(t.Context(), Search{What: c.what, Center: at.Point, Around: at.Name, Meters: c.km * 1000})
		if err != nil || r.Total == 0 {
			t.Errorf("%+v: %d found, %v", c, r.Total, err)
		}
		t.Logf("%.1fs %s", time.Since(begin).Seconds(), r.words())
	}
}

type liveFetch struct{}

func (liveFetch) Get(ctx context.Context, req stacksdk.FetchRequest) (stacksdk.FetchResponse, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return stacksdk.FetchResponse{}, err
	}
	r.Header.Set("User-Agent", "places-test/1.0")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return stacksdk.FetchResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return stacksdk.FetchResponse{}, stacksdk.Errorf(stacksdk.CodeInternal, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(req.MaxBytes)+1))
	return stacksdk.FetchResponse{Body: b, Truncated: len(b) > req.MaxBytes}, err
}
