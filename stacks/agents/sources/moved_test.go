package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// moving serves the data until moved is set, then answers 404 as a service does after an upgrade renamed its paths.
func moving(t *testing.T) (*httptest.Server, *atomic.Bool) {
	t.Helper()
	var moved atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if moved.Load() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"n":1}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &moved
}

func stateOf(r *Reader, s Source) ReadState { return r.States(s)[0] }

// A 404 on a read that used to answer means the service changed its address for it: that is a different thing for the owner to do (look for the read
// again in the service's API description) than a read that never worked (check the path it was typed with).
func TestAReadThatAnsweredAndNowSays404HasMoved(t *testing.T) {
	srv, moved := moving(t)
	c := &clock{t: time.Unix(1000, 0)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if _, err := r.Read(context.Background(), src, "main"); err != nil {
		t.Fatalf("read: %v", err)
	}
	moved.Store(true)
	c.t = c.t.Add(time.Hour)
	if _, err := r.Read(context.Background(), src, "main"); err == nil {
		t.Fatal("a 404 is a failure")
	}
	if st := stateOf(r, src); st.State != StateMoved {
		t.Fatalf("state = %+v, want moved", st)
	}
	if Worst(r.States(src)) != StateMoved {
		t.Error("moved is the state that most needs attention")
	}
	moved.Store(false)
	c.t = c.t.Add(time.Hour)
	if _, err := r.Read(context.Background(), src, "main"); err != nil || stateOf(r, src).State != StateOK {
		t.Fatalf("a read that answers again is fine: %v %+v", err, stateOf(r, src))
	}
}

func TestA404OnAReadThatNeverAnsweredIsJustAnError(t *testing.T) {
	srv, moved := moving(t)
	moved.Store(true)
	r := NewReader(plainHTTP{}, openPlain, time.Now)
	src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	_, _ = r.Read(context.Background(), src, "main")
	if st := stateOf(r, src); st.State != StateError {
		t.Fatalf("state = %+v, want error: it never worked, so it did not move", st)
	}
}

// An edited path is a new read: its 404 is not "moved", the owner has just typed it.
func TestAnEditedReadThatSays404HasNotMoved(t *testing.T) {
	srv, moved := moving(t)
	c := &clock{t: time.Unix(1000, 0)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if _, err := r.Read(context.Background(), src, "main"); err != nil {
		t.Fatal(err)
	}
	moved.Store(true)
	src.Reads[0].Path = "/y"
	_, _ = r.Read(context.Background(), src, "main")
	if st := stateOf(r, src); st.State != StateError {
		t.Fatalf("state = %+v, want error", st)
	}
}

// Other failures after a success are not a move: a refused key, a server error, a dead host.
func TestOtherFailuresAfterASuccessAreNotAMove(t *testing.T) {
	for _, code := range []int{401, 403, 500} {
		var status atomic.Int32
		status.Store(200)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c := int(status.Load()); c != 200 {
				w.WriteHeader(c)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"n":1}`))
		}))
		c := &clock{t: time.Unix(1000, 0)}
		r := NewReader(plainHTTP{}, openPlain, c.now)
		r.retryAfter = time.Millisecond
		src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
		_, _ = r.Read(context.Background(), src, "main")
		status.Store(int32(code))
		c.t = c.t.Add(time.Hour)
		_, _ = r.Read(context.Background(), src, "main")
		if st := stateOf(r, src); st.State != StateError {
			t.Errorf("HTTP %d: state = %+v, want error", code, st)
		}
		srv.Close()
	}
}
