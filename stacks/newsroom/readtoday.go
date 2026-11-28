package newsroom

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"llm-proxy-stacks/newsroom/watches"
	"llm-proxy-stacks/sdk"
)

// maxReadItems bounds the rows one answer lists; the counts always cover every entry in the window.
const maxReadItems = 500

// readDays is how many days back the list can be asked for: what the read log keeps.
const readDays = int(watches.ReadLogRetention / (24 * time.Hour))

// readItem is one row of "Read today".
type readItem struct {
	WatchID int64  `json:"watch_id"`
	At      string `json:"at"`
	Source  string `json:"source,omitempty"`
	Title   string `json:"title"`
	Link    string `json:"link,omitempty"`
	Reason  string `json:"reason"`
}

// readToday answers what the watches read since the start of today (days=1, the default) or of an earlier day, in the zone the screen reports: a
// count per reason over the whole window and the newest rows. It only reads.
func (s *Stack) readToday(ctx context.Context, store *watches.Store, query string) (stacksdk.Response, error) {
	q, err := url.ParseQuery(query)
	if err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "the query is not valid")
	}
	days, watchID, err := readParams(q)
	if err != nil {
		return stacksdk.Response{}, err
	}
	zone := s.feedZone(ctx, q.Get("zone"))
	now := time.Now().In(zone)
	since := time.Date(now.Year(), now.Month(), now.Day()-(days-1), 0, 0, 0, 0, zone)
	entries := store.ReadLog(watchID, since)
	counts := map[string]int{}
	perWatch, oldest := map[int64]int{}, map[int64]time.Time{}
	items := make([]readItem, 0, min(len(entries), maxReadItems))
	for _, e := range entries {
		counts[string(e.Reason)]++
		perWatch[e.WatchID]++
		oldest[e.WatchID] = e.At // newest first, so the last one seen is the oldest
		if len(items) < maxReadItems {
			items = append(items, readItem{WatchID: e.WatchID, At: e.At.UTC().Format(time.RFC3339), Source: e.Source, Title: e.Title, Link: e.Link, Reason: string(e.Reason)})
		}
	}
	// A watch that holds its newest MaxReadLog entries and whose oldest is still inside the window has dropped older ones in it: the counts are "at least".
	capped := anyCapped(perWatch, oldest, since)
	return jsonResponse(http.StatusOK, map[string]any{"since": since.UTC().Format(time.RFC3339), "total": len(entries), "capped": capped, "counts": counts, "items": items})
}

// readParams reads the days and watch of a read-today query.
func readParams(q url.Values) (days int, watchID int64, err error) {
	days = 1
	if v := q.Get("days"); v != "" {
		if days, err = strconv.Atoi(v); err != nil || days < 1 || days > readDays {
			return 0, 0, stacksdk.Errorf(stacksdk.CodeInvalid, "days must be a number from 1 to "+strconv.Itoa(readDays))
		}
	}
	if v := q.Get("watch"); v != "" {
		if watchID, err = strconv.ParseInt(v, 10, 64); err != nil {
			return 0, 0, stacksdk.Errorf(stacksdk.CodeInvalid, "watch must be a watch id")
		}
	}
	return days, watchID, nil
}

// anyCapped reports whether a watch holds its newest MaxReadLog entries and its oldest is still inside the window: it has dropped older ones in it,
// so the counts are "at least".
func anyCapped(perWatch map[int64]int, oldest map[int64]time.Time, since time.Time) bool {
	for id, n := range perWatch {
		if n >= watches.MaxReadLog && oldest[id].After(since) {
			return true
		}
	}
	return false
}

// clearReadToday empties the list. The feed and the memory of what was already sent are not touched, so nothing comes back as new.
func clearReadToday(store *watches.Store) (stacksdk.Response, error) {
	gone, err := store.ClearReadLog()
	if err != nil {
		return stacksdk.Response{}, err
	}
	return jsonResponse(http.StatusOK, map[string]int{"cleared": gone})
}
