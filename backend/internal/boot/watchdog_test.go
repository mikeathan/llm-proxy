package boot

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestServiceCheck(t *testing.T) {
	ok := func(context.Context) error { return nil }
	answers := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != servicePage {
			t.Errorf("checked %q, want %q", r.URL.Path, servicePage)
		}
	})
	broken := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	hung := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done(); time.Sleep(time.Second) })

	cases := []struct {
		name    string
		health  func(context.Context) error
		handler http.Handler
		wantErr bool
	}{
		{name: "the database answers and the pages are served", health: ok, handler: answers},
		{name: "the database does not answer", health: func(context.Context) error { return errors.New("database: closed") }, handler: answers, wantErr: true},
		{name: "a page fails", health: ok, handler: broken, wantErr: true},
		{name: "a page hangs", health: ok, handler: hung, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			start := time.Now()
			err := serviceCheck(tc.health, tc.handler)(ctx)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if time.Since(start) > 500*time.Millisecond {
				t.Fatalf("the check took %v; a hung page must not hold it past its context", time.Since(start))
			}
		})
	}
}
