package sources

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// maxHosts is how many servers one ReadAll asks at the same time. One server is asked one thing at a time, so a watch with five searches is no burst.
const maxHosts = 4

// Read is what one source answered: its items, or why it did not.
type Read struct {
	Items []Item
	Err   error
}

// ReadAll reads every spec and returns the answers in the order of the specs. Different servers are read side by side, so one slow server holds up only
// what is read from it. A source that failed in a way that may pass (Registry.RetryAfter) is asked once more. It returns when every read ended.
func (r *Registry) ReadAll(ctx context.Context, specs []Spec) []Read {
	out := make([]Read, len(specs))
	hosts := map[string][]int{}
	var order []string
	for i, spec := range specs {
		h := spec.server()
		if hosts[h] == nil {
			order = append(order, h)
		}
		hosts[h] = append(hosts[h], i)
	}
	slots := make(chan struct{}, maxHosts)
	var wg sync.WaitGroup
	for _, h := range order {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			for _, i := range hosts[h] {
				out[i] = r.readOnce(ctx, specs[i])
			}
		})
	}
	wg.Wait()
	return out
}

func (r *Registry) readOnce(ctx context.Context, spec Spec) Read {
	src := r.Reader(spec)
	items, err := src.Fetch(ctx)
	if err == nil || r.RetryAfter <= 0 || !mayPass(err) {
		return Read{items, err}
	}
	wait := time.NewTimer(r.RetryAfter)
	defer wait.Stop()
	select {
	case <-ctx.Done():
		return Read{nil, err}
	case <-wait.C:
	}
	items, err = src.Fetch(ctx)
	return Read{items, err}
}

// mayPass says whether a failure can be gone a moment later: the server did not answer well. A refused address, a switched-off network or a page this
// reader does not understand will not change, and a politeness floor is no failure.
func mayPass(err error) bool {
	var coded *stacksdk.Error
	return errors.As(err, &coded) && coded.Code == stacksdk.CodeInternal
}

// server names what a spec is read from, so two sources of one server are not read at once.
func (s Spec) server() string {
	switch s.Kind {
	case KindFeed, KindPage:
		if u, err := url.Parse(s.Target); err == nil && u.Host != "" {
			return strings.TrimPrefix(strings.ToLower(u.Host), "www.")
		}
	case KindMastodon, KindMastodonUser:
		return strings.ToLower(s.Instance)
	case KindNews, KindX:
		return "news.google.com"
	}
	return string(s.Kind)
}
