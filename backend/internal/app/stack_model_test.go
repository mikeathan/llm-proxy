package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/stackport"
)

// A model that did not answer in time is told apart from one that failed: the owner needs to know whether to wait, shrink the batch or fix a key.
func TestStackModelCause_ATimeoutIsNamed(t *testing.T) {
	slowTransport := &proxy.TransportError{Class: "timeout", Err: errors.New("net/http: timeout awaiting response headers")}
	for name, in := range map[string]error{
		"gateway header timeout": slowTransport,
		"wrapped":                fmt.Errorf("chat: %w", slowTransport),
		"call deadline":          context.DeadlineExceeded,
	} {
		if got := stackModelCause("m", in); !errors.Is(got, stackport.ErrModelSlow) {
			t.Errorf("%s: cause = %v, want ErrModelSlow", name, got)
		}
	}
	reset := &proxy.TransportError{Class: "connection-reset", Err: errors.New("reset")}
	if got := stackModelCause("m", reset); !errors.Is(got, stackport.ErrModelFailed) {
		t.Errorf("a reset connection stays a plain failure, got %v", got)
	}
}
