package boot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	"llm-proxy/internal/app"
	"llm-proxy/internal/platform/sdnotify"
)

// servicePage is the page the watchdog asks for: public, small, and served by the same router and middleware as every
// other route, so a router or middleware that no longer answers stops the pings.
const servicePage = "/admin/"

// loopbackPeer is the caller address the in-process page request carries.
const loopbackPeer = "127.0.0.1:0"

// startWatchdog tells systemd how the service is doing (platform/sdnotify): READY once it answers, a ping while it can
// do its work, STOPPING when it shuts down. With WatchdogSec in the unit, systemd restarts a service that runs but no
// longer answers. Not under systemd it starts nothing. It returns a function that ends the watch and waits for it.
func startWatchdog(proxyApp *app.App) func() {
	n := sdnotify.FromEnv(os.Getenv)
	if !n.Enabled() {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sdnotify.Watch(ctx, n, serviceCheck(proxyApp.HealthCheck, proxyApp.Handler()), n.WatchdogInterval())
	}()
	return func() {
		cancel()
		<-done
	}
}

// serviceCheck is what a ping vouches for: the database answers, and a page is served through the app's own handler,
// in process (no socket is opened: Constitution I.1). A page that hangs is abandoned when ctx ends; the process is
// restarted soon after, so its goroutine is not kept long.
func serviceCheck(health func(context.Context) error, handler http.Handler) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := health(ctx); err != nil {
			return err
		}
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, servicePage, nil)
		req.RemoteAddr = loopbackPeer // the service asking itself, as a local caller would
		rec := httptest.NewRecorder()
		served := make(chan struct{})
		go func() {
			defer close(served)
			handler.ServeHTTP(rec, req)
		}()
		select {
		case <-ctx.Done():
			return errors.New("pages: no answer in time")
		case <-served:
		}
		if rec.Code >= http.StatusInternalServerError {
			return fmt.Errorf("pages: status %d", rec.Code)
		}
		return nil
	}
}
