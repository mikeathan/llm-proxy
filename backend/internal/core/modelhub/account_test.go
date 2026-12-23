package modelhub

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

type memoryToken struct{ token string }

func (m *memoryToken) Token() string           { return m.token }
func (m *memoryToken) SetToken(t string) error { m.token = t; return nil }
func (m *memoryToken) ClearToken() error       { m.token = ""; return nil }

func TestAccount(t *testing.T) {
	const good = "hf_goodtoken123"
	asked, valid := 0, true
	c := catalogOn(t, func(w http.ResponseWriter, r *http.Request) {
		asked++
		if !valid || r.Header.Get("Authorization") != "Bearer "+good {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"name":"owner"}`)
	})
	store := &memoryToken{}
	a := NewAccount(c.open, store)
	a.base = c.base
	ctx := context.Background()

	if s := a.Status(ctx); s.Connected || asked != 0 {
		t.Errorf("nobody connected = %+v after %d requests", s, asked)
	}
	for _, bad := range []string{"", "password", "hf_with space12", "hf_line\nX-Other: 1234"} {
		if _, err := a.Connect(ctx, bad); !errors.Is(err, ErrTokenShape) {
			t.Errorf("token %q = %v, want ErrTokenShape", bad, err)
		}
	}
	if _, err := a.Connect(ctx, "hf_wrongtoken123"); !errors.Is(err, ErrToken) || store.token != "" {
		t.Errorf("a refused token = %v, kept %q; want it not kept", err, store.token)
	}
	if s, err := a.Connect(ctx, " "+good+"\n"); err != nil || s.Name != "owner" || store.token != good {
		t.Fatalf("connect = %+v, %v", s, err)
	}
	before := asked
	if s := a.Status(ctx); s.Name != "owner" || asked != before {
		t.Errorf("status = %+v, asked again: %v", s, asked != before)
	}
	// Later the owner deletes the token on Hugging Face.
	valid, a.lastFor = false, ""
	if s := a.Status(ctx); !s.Connected || !s.Refused {
		t.Errorf("a deleted token = %+v, want refused", s)
	}
	if err := a.Disconnect(); err != nil || store.token != "" || a.Status(ctx).Connected {
		t.Errorf("disconnect = %v, kept %q", err, store.token)
	}
}
