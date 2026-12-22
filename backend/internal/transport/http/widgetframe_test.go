package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func widgetFrame(mod func(*http.Request)) (int, http.Header, string) {
	h := Guard(http.HandlerFunc(WidgetFrameHandler), GuardConfig{})
	rec := do(h, http.MethodGet, WidgetFramePath, mod)
	return rec.Code, rec.Header(), rec.Body.String()
}

// The policy is what keeps a widget in: these directives are the ones the browser runs of ADR-0159 rest on.
func TestWidgetFrame_Policy(t *testing.T) {
	code, h, body := widgetFrame(func(r *http.Request) {
		r.Header.Set("Sec-Fetch-Dest", "iframe")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	if code != http.StatusOK || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatalf("status %d, type %q", code, h.Get("Content-Type"))
	}
	csp := h.Get("Content-Security-Policy")
	for _, d := range []string{"sandbox allow-scripts;", "default-src 'none'", "form-action 'none'", "base-uri 'none'", "frame-ancestors 'self'", "trusted-types default;", "require-trusted-types-for 'script'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("policy lacks %s: %s", d, csp)
		}
	}
	for _, never := range []string{"allow-same-origin", "allow-popups", "allow-top-navigation", "allow-forms", "http:", "https:", "connect-src", "frame-src", "worker-src", "*"} {
		if strings.Contains(csp, never) {
			t.Errorf("policy must not hold %q: %s", never, csp)
		}
	}
	script := regexp.MustCompile(`script-src ([^;]*);`).FindStringSubmatch(csp)
	if len(script) != 2 || strings.Contains(script[1], "unsafe-inline") || !strings.Contains(script[1], "'sha256-") {
		t.Errorf("script-src = %v, want the shell's hash and no unsafe-inline", script)
	}
	if h.Get("X-Frame-Options") != "SAMEORIGIN" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-DNS-Prefetch-Control") != "off" {
		t.Errorf("headers = %v", h)
	}
	if got := h.Get("Connection-Allowlist"); got != "()" {
		t.Errorf("Connection-Allowlist = %q, want the empty list: without it a refused navigation or a preconnect still looks up the host it names", got)
	}
	// The browser hashes what is between the tags: the page must hold exactly the script that was pinned, once.
	if got := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllStringSubmatch(body, -1); len(got) != 1 || widgetPolicy(got[0][1]) != csp {
		t.Errorf("the page's script is not the pinned one (%d scripts)", len(got))
	}
}

func TestWidgetFrame_IsOnlyServedToAFrameOfTheUI(t *testing.T) {
	cases := []struct {
		dest, site string
		want       int
	}{
		{"iframe", "same-origin", http.StatusOK},
		{"", "", http.StatusOK}, // a browser without Fetch-Metadata; the page holds nothing
		{"document", "none", http.StatusForbidden},
		{"script", "same-origin", http.StatusForbidden},
		{"iframe", "cross-site", http.StatusForbidden}, // another site, or a widget sending its own frame here again
	}
	for _, c := range cases {
		code, _, _ := widgetFrame(func(r *http.Request) {
			if c.dest != "" {
				r.Header.Set("Sec-Fetch-Dest", c.dest)
			}
			if c.site != "" {
				r.Header.Set("Sec-Fetch-Site", c.site)
			}
		})
		if code != c.want {
			t.Errorf("dest %q site %q = %d, want %d", c.dest, c.site, code, c.want)
		}
	}
}

// The UI gives a widget readings only when this page, sent with the frame's own rule, is held to it and the same page without the rule is not (ADR-0160).
func TestWidgetProbe_IsThePageWithTheFramesRuleAndTheSameWithoutIt(t *testing.T) {
	probe := func(query string) *httptest.ResponseRecorder {
		return do(Guard(http.HandlerFunc(WidgetProbeHandler), GuardConfig{}), http.MethodGet, WidgetProbePath+query, nil)
	}
	closed, open := probe(""), probe("?open")
	_, frame, _ := widgetFrame(nil)
	if got := closed.Header().Get(headerConnectionAllowlist); got == "" || got != frame.Get(headerConnectionAllowlist) {
		t.Errorf("the probe is held to %q, the frame to %q", got, frame.Get(headerConnectionAllowlist))
	}
	if _, has := open.Header()[headerConnectionAllowlist]; has {
		t.Error("the control carries the rule, so it would never show what an unprotected page does")
	}
	open.Header().Set(headerConnectionAllowlist, noConnections)
	if !reflect.DeepEqual(closed.Header(), open.Header()) || closed.Body.String() != open.Body.String() || closed.Code != http.StatusOK {
		t.Errorf("the two differ in more than the rule: %v, %v", closed.Header(), open.Header())
	}
	csp := closed.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'self'") || strings.Contains(csp, "script-src") || strings.Contains(closed.Body.String(), "script") {
		t.Errorf("the probe runs nothing of its own: %q", csp)
	}
}

// Without frame-src the frame could send itself to another server with data in the address; the page around it is what refuses that.
func TestGuard_FramesOnlyThisServer(t *testing.T) {
	if csp := do(guarded(), http.MethodGet, "/admin/", nil).Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
}

const widgetFrameFixture = "../../../../frontend/e2e/fixtures/widget-frame.json"

// The browser spec that attacks the frame (frontend/e2e/widgets.visual.spec.ts) has no server, so it is given this one's page and headers. A change here that
// is not in the fixture would leave that spec testing an old frame.
func TestWidgetFrame_TheBrowserSpecRunsThisPage(t *testing.T) {
	_, h, body := widgetFrame(nil)
	flat := func(h http.Header) map[string]string {
		out := map[string]string{}
		for name := range h {
			out[name] = h.Get(name)
		}
		return out
	}
	probe := do(Guard(http.HandlerFunc(WidgetProbeHandler), GuardConfig{}), http.MethodGet, WidgetProbePath, nil)
	var want bytes.Buffer
	enc := json.NewEncoder(&want)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any{"admin_csp": adminCSP, "headers": flat(h), "body": body, "probe": map[string]any{"headers": flat(probe.Header()), "body": probe.Body.String()}}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(widgetFrameFixture, want.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(widgetFrameFixture)
	if err != nil || !bytes.Equal(got, want.Bytes()) {
		t.Errorf("%s is out of date (%v): run UPDATE_GOLDEN=1 go test -run TestWidgetFrame ./internal/transport/http, then npx playwright test widgets", widgetFrameFixture, err)
	}
}
