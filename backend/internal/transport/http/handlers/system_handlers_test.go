package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/buildinfo"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

func TestAdminWipeoutHandler_Error(t *testing.T) {
	admin := &mocks.MockAdminService{
		WipeoutFunc: func() (storage.WipeoutResult, error) {
			return storage.WipeoutResult{}, errors.New("boom")
		},
	}
	h := NewSystemHandlers(admin, &mocks.MockLogger{}, &buildinfo.Info{})

	req := httptest.NewRequest(http.MethodPost, "/admin/api/system/wipeout", nil)
	rr := httptest.NewRecorder()
	h.AdminWipeoutHandler(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "boom") {
		t.Fatalf("unexpected body: %s", rr.Body.String())
	}
}

func TestAdminWipeoutHandler_SuccessStopsProcess(t *testing.T) {
	orig := shutdownAfterResponse
	exitCalled := make(chan int, 1)
	shutdownAfterResponse = func(code int) { exitCalled <- code }
	t.Cleanup(func() { shutdownAfterResponse = orig })

	admin := &mocks.MockAdminService{
		WipeoutFunc: func() (storage.WipeoutResult, error) {
			return storage.WipeoutResult{RootDir: "/r", WorkspacesDir: "/w"}, nil
		},
	}
	h := NewSystemHandlers(admin, &mocks.MockLogger{}, &buildinfo.Info{})

	req := httptest.NewRequest(http.MethodPost, "/admin/api/system/wipeout", nil)
	rr := httptest.NewRecorder()
	h.AdminWipeoutHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	select {
	case code := <-exitCalled:
		if code != 0 {
			t.Fatalf("wipeout must exit 0 so the supervisor does not relaunch it, got %d", code)
		}
	case <-time.After(time.Second):
		t.Fatal("expected the process-shutdown to be scheduled")
	}
}

// TestAdminRestartHandler_ExitsNonZeroSoSupervisorRelaunches guards the
// "Restart now never came back" bug: systemd (Restart=on-failure) and launchd
// (KeepAlive SuccessfulExit=false) treat exit 0 as an intentional stop and do
// not relaunch, so a restart must exit non-zero. It also guards the clean path:
// the restart asks the app to shut down (App.Shutdown drains runs, flushes
// counters, stops model servers) instead of killing the process itself.
func TestAdminRestartHandler_ExitsNonZeroSoSupervisorRelaunches(t *testing.T) {
	orig := shutdownAfterResponse
	t.Cleanup(func() { shutdownAfterResponse = orig })
	shutdownAfterResponse = func(int) { t.Error("restart must not exit the process directly; it asks for a clean shutdown") }

	var asked []int
	h := NewSystemHandlers(&mocks.MockAdminService{}, &mocks.MockLogger{}, &buildinfo.Info{})
	h.SetExitRequester(func(code int) { asked = append(asked, code) })

	req := httptest.NewRequest(http.MethodPost, "/admin/api/system/restart", nil)
	rr := httptest.NewRecorder()
	h.AdminRestartHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if len(asked) != 1 || asked[0] == 0 {
		t.Fatalf("restart must ask once for a non-zero exit; exit 0 is treated as a clean stop and never relaunched; asked %v", asked)
	}
}

// Without a lifecycle wired (a test or a tool building handlers alone), Restart still restarts, the old way.
func TestAdminRestartHandler_WithoutRequesterFallsBackToExit(t *testing.T) {
	orig := shutdownAfterResponse
	exitCalled := make(chan int, 1)
	shutdownAfterResponse = func(code int) { exitCalled <- code }
	t.Cleanup(func() { shutdownAfterResponse = orig })

	h := NewSystemHandlers(&mocks.MockAdminService{}, &mocks.MockLogger{}, &buildinfo.Info{})
	h.AdminRestartHandler(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/admin/api/system/restart", nil))

	select {
	case code := <-exitCalled:
		if code == 0 {
			t.Fatal("restart must exit non-zero")
		}
	case <-time.After(time.Second):
		t.Fatal("expected the process-shutdown to be scheduled")
	}
}

// An invalid weather block is a 400 too, not a 500.
func TestAdminConfigUpdateHandler_WeatherValidationIsBadRequest(t *testing.T) {
	admin := &mocks.MockAdminService{
		ApplySystemUpdateFunc: func(context.Context, models.SystemUpdatePayload) error {
			return fmt.Errorf("%w: unknown service %q", models.ErrInvalidWeather, "bogus")
		},
	}
	h := NewSystemHandlers(admin, &mocks.MockLogger{}, &buildinfo.Info{})
	req := httptest.NewRequest(http.MethodPut, "/admin/api/config", strings.NewReader(`{"weather":{"provider":"bogus"}}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.AdminConfigUpdateHandler(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a weather validation error, got %d: %s", rr.Code, rr.Body.String())
	}
}

// TestAdminConfigUpdateHandler_SearchValidationIsBadRequest verifies an invalid
// search config surfaces as 400 (boundary validation), not 500.
func TestAdminConfigUpdateHandler_SearchValidationIsBadRequest(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"invalid provider", fmt.Errorf("%w: %q", models.ErrInvalidSearchProvider, "bogus")},
		{"max results out of range", fmt.Errorf("%w: %d", models.ErrSearchMaxResultsOutOfRange, 99)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			admin := &mocks.MockAdminService{
				ApplySystemUpdateFunc: func(context.Context, models.SystemUpdatePayload) error { return tt.err },
			}
			h := NewSystemHandlers(admin, &mocks.MockLogger{}, &buildinfo.Info{})

			req := httptest.NewRequest(http.MethodPut, "/admin/api/config", strings.NewReader(`{"search":{"provider":"bogus","max_results":99}}`))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			h.AdminConfigUpdateHandler(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for a search-config validation error, got %d: %s", rr.Code, rr.Body.String())
			}
		})
	}
}

// Health answers 200 while the service can do its work (its database answers), and 503 when it cannot: the page
// that pressed Restart polls it to know when the new process is up.
func TestAdminHealthHandler(t *testing.T) {
	for name, tc := range map[string]struct {
		check func(context.Context) error
		want  int
	}{
		"healthy":        {func(context.Context) error { return nil }, http.StatusOK},
		"database down":  {func(context.Context) error { return errors.New("database is closed") }, http.StatusServiceUnavailable},
		"no check wired": {nil, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			h := NewSystemHandlers(&mocks.MockAdminService{}, &mocks.MockLogger{}, &buildinfo.Info{})
			h.SetHealthCheck(tc.check)
			rr := httptest.NewRecorder()
			h.AdminHealthHandler(rr, httptest.NewRequest(http.MethodGet, "/admin/api/health", nil))
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rr.Code, tc.want, rr.Body.String())
			}
		})
	}
}
