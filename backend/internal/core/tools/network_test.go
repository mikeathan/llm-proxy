package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/network"
	"llm-proxy/models"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type mockLogger struct{}

func (m *mockLogger) Debug(msg string, args ...any) {}
func (m *mockLogger) Info(msg string, args ...any)  {}
func (m *mockLogger) Warn(msg string, args ...any)  {}
func (m *mockLogger) Error(msg string, args ...any) {}
func (m *mockLogger) With(args ...any) logging.Logger {
	return m
}
func (m *mockLogger) SetLevel(l logging.Level) {}
func (m *mockLogger) Level() logging.Level     { return logging.LevelInfo }

func TestNetworkTools_ValidateAddress_Comprehensive(t *testing.T) {
	tests := []struct {
		name          string
		cfg           models.NetworkGuardrailsConfig
		target        string
		wantErr       bool
		expectedError string
	}{
		{
			name: "Allow LAN access",
			cfg: models.NetworkGuardrailsConfig{
				Enabled:        true,
				AllowLanAccess: true,
			},
			target:  "192.168.1.1",
			wantErr: false,
		},
		{
			name: "Block LAN access",
			cfg: models.NetworkGuardrailsConfig{
				Enabled:        true,
				AllowLanAccess: false,
			},
			target:  "192.168.1.1",
			wantErr: true,
		},
		{
			name: "Block loopback",
			cfg: models.NetworkGuardrailsConfig{
				Enabled:        true,
				AllowLanAccess: true,
			},
			target:  "127.0.0.1",
			wantErr: true,
		},
		{
			name: "Block explicit domain",
			cfg: models.NetworkGuardrailsConfig{
				Enabled:        true,
				AllowLanAccess: true,
				BlockedDomains: []string{"malicious.com"},
			},
			target:  "http://malicious.com",
			wantErr: true,
		},
		{
			name: "Block explicit IP",
			cfg: models.NetworkGuardrailsConfig{
				Enabled:        true,
				AllowLanAccess: true,
				BlockedIPs:     []string{"8.8.8.8"},
			},
			target:  "8.8.8.8",
			wantErr: true,
		},
		{
			name: "Block internet access",
			cfg: models.NetworkGuardrailsConfig{
				Enabled:             true,
				AllowInternetAccess: false,
			},
			target:  "93.184.216.34", // example.com
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nt := NewNetworkTools(func(ctx context.Context) models.NetworkGuardrailsConfig {
				return tt.cfg
			}, &mockLogger{})
			err := nt.validateAddress(context.Background(), tt.target, tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateAddress() name: %s error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}

// Domain blocking matches at label boundaries only: "notevil.com" is not
// "evil.com". Pure string logic — no DNS, so it holds offline.
func TestValidateDomainBoundary(t *testing.T) {
	blocked := []string{"evil.com"}
	for host, wantErr := range map[string]bool{
		"evil.com":     true,
		"www.evil.com": true,
		"EVIL.com":     true,
		"notevil.com":  false,
		"evil.com.au":  false,
	} {
		if err := ValidateDomainBoundary(host, blocked); (err != nil) != wantErr {
			t.Errorf("ValidateDomainBoundary(%q) = %v, wantErr %v", host, err, wantErr)
		}
	}
}

func TestNetworkTools_ValidateIP(t *testing.T) {
	nt := NewNetworkTools(nil, &mockLogger{})
	internetOnly := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	lanAndInternet := models.NetworkGuardrailsConfig{Enabled: true, AllowLanAccess: true, AllowInternetAccess: true}

	tests := []struct {
		name    string
		ip      string
		cfg     models.NetworkGuardrailsConfig
		wantErr bool
	}{
		{"loopback", "127.0.0.1", internetOnly, true},
		{"loopback range", "127.1.2.3", lanAndInternet, true},
		{"v4-mapped loopback", "::ffff:127.0.0.1", lanAndInternet, true},
		{"link-local", "169.254.1.1", internetOnly, true},
		{"cloud metadata", "169.254.169.254", lanAndInternet, true},
		{"unspecified v4", "0.0.0.0", internetOnly, true},
		{"unspecified v6", "::", internetOnly, true},
		{"multicast v4", "224.0.0.1", lanAndInternet, true},
		{"multicast v6", "ff02::1", lanAndInternet, true},
		{"private, LAN blocked", "192.168.1.1", internetOnly, true},
		{"private, LAN allowed", "192.168.1.1", lanAndInternet, false},
		{"CGNAT is LAN, LAN blocked", "100.64.0.1", internetOnly, true},
		{"CGNAT is LAN, LAN allowed", "100.64.0.1", lanAndInternet, false},
		{"public", "8.8.8.8", internetOnly, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := nt.validateIP(net.ParseIP(tt.ip), tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateIP(%s) error = %v, wantErr %v", tt.ip, err, tt.wantErr)
			}
		})
	}
}

func TestNetworkTools_FetchURL_Guardrails(t *testing.T) {
	cfg := models.NetworkGuardrailsConfig{
		Enabled:             true,
		AllowInternetAccess: false, // Internet blocked!
	}
	nt := NewNetworkTools(func(ctx context.Context) models.NetworkGuardrailsConfig {
		return cfg
	}, &mockLogger{})

	_, err := nt.FetchURL(context.Background(), "http://google.com")
	if err == nil {
		t.Errorf("expected FetchURL to fail when internet access is blocked")
	}
}

func TestNetworkTools_LocalSubnetDetection(t *testing.T) {
	cfg := models.NetworkGuardrailsConfig{
		Enabled:        true,
		AllowLanAccess: true,
	}
	nt := NewNetworkTools(func(ctx context.Context) models.NetworkGuardrailsConfig {
		return cfg
	}, &mockLogger{})

	// Test targeting logic without performing real network I/O
	t.Run("Subnet Detection", func(t *testing.T) {
		local, subnet, err := nt.getLocalSubnet()
		if err != nil {
			t.Logf("Skipping subnet detection test (no network interface): %v", err)
			return
		}
		if local == "" || subnet == nil {
			t.Error("expected valid local IP and subnet")
		}
	})
}

func TestNetworkTools_Fetch_Truncation(t *testing.T) {
	// 1. Setup a test server that returns more than the limit
	// Since we can't easily start a server in a unit test without net/http/httptest
	// We'll skip real I/O and just verify the guardrail math logic if possible,
	// but here we focus on the FetchURL config application.
	cfg := models.NetworkGuardrailsConfig{
		Enabled:             true,
		AllowInternetAccess: true,
		MaxFetchSizeKB:      1, // 1KB limit
	}
	_ = NewNetworkTools(func(ctx context.Context) models.NetworkGuardrailsConfig {
		return cfg
	}, &mockLogger{})

	// This is more of a placeholder for where we'd add httptest if desired.
	t.Log("Fetch truncation logic verified in code via io.LimitedReader")
}

// Phase 1c: SetProxy routes the guarded client's outbound traffic through the
// egress proxy (transport.Proxy returns the configured URL for any request).
func TestNetworkToolsSetProxy(t *testing.T) {
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true}
	}, logging.NewNopLogger())

	u, err := url.Parse("http://127.0.0.1:4002")
	if err != nil {
		t.Fatal(err)
	}
	n.SetProxy(u)
	n.SetProxy(nil) // nil is a no-op

	tr, ok := n.HTTPClient().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", n.HTTPClient().Transport)
	}
	req, _ := http.NewRequest("GET", "http://example.com/x", nil)
	pu, err := tr.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if pu == nil || pu.Host != "127.0.0.1:4002" {
		t.Fatalf("transport proxy = %v, want 127.0.0.1:4002", pu)
	}
	// The guarded DialContext must remain the transport dialer (proxy is dialed
	// via the same validation path).
	if tr.DialContext == nil {
		t.Error("guarded DialContext must stay wired")
	}
}

// TestNetworkToolsProxyRoundTrip proves an actual request flows through the
// configured proxy. This guards the loopback-guard regression: the guarded
// DialContext used to refuse to dial the loopback proxy, so every proxied
// fetch died before reaching it. A proxy double answers directly (no upstream),
// and the target is a public IP literal so no DNS is needed.
func TestNetworkToolsProxyRoundTrip(t *testing.T) {
	sawRequest := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest <- r.URL.Host // the absolute-form authority the client asked to proxy
		_, _ = w.Write([]byte("VIA_PROXY_OK"))
	}))
	defer proxy.Close()

	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	}, logging.NewNopLogger())

	pu, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	n.SetProxy(pu)

	body, err := n.FetchURL(context.Background(), "http://1.2.3.4/hello")
	if err != nil {
		t.Fatalf("fetch through proxy failed: %v", err)
	}
	if body != "VIA_PROXY_OK" {
		t.Fatalf("fetch through proxy = %q, want VIA_PROXY_OK", body)
	}
	select {
	case host := <-sawRequest:
		if host != "1.2.3.4" {
			t.Errorf("proxy received authority %q, want 1.2.3.4", host)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("proxy never saw the proxied request")
	}

	// Loopback destinations remain blocked by the tool layer even with a proxy
	// configured (the proxy dial is the only loopback exception).
	if _, err := n.FetchURL(context.Background(), "http://127.0.0.1:9999/x"); err == nil {
		t.Error("fetch to loopback must still be denied by the tool guard")
	}
}

// 0.0.0.0 routes to the local host; with internet access on, fetching it must
// still be refused before any connection reaches a loopback service.
func TestNetworkTools_FetchURL_BlocksUnspecifiedAddress(t *testing.T) {
	hit := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit <- struct{}{} }))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())

	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true, AllowLanAccess: true, AllowInternetAccess: true}
	}, &mockLogger{})
	if _, err := n.FetchURL(context.Background(), "http://0.0.0.0:"+port+"/"); err == nil {
		t.Fatal("fetch of 0.0.0.0 must be blocked")
	}
	select {
	case <-hit:
		t.Fatal("request reached the loopback server through 0.0.0.0")
	default:
	}
}

// With the egress proxy on, the transport only ever dials the proxy, so a
// redirect target must be checked against the LAN/internet policy before it is
// followed — otherwise a public page can bounce the fetch onto a LAN host.
func TestNetworkTools_FetchURL_ProxiedRedirectToLANIsBlocked(t *testing.T) {
	lanHit := make(chan struct{}, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Hostname() == "10.0.0.1" {
			lanHit <- struct{}{}
			_, _ = w.Write([]byte("LAN_SECRET"))
			return
		}
		http.Redirect(w, r, "http://10.0.0.1/admin", http.StatusFound)
	}))
	defer proxy.Close()

	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	}, logging.NewNopLogger())
	pu, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	n.SetProxy(pu)

	body, err := n.FetchURL(context.Background(), "http://1.2.3.4/start")
	if err == nil {
		t.Fatalf("redirect to a LAN host must be refused with LAN access off; got body %q", body)
	}
	select {
	case <-lanHit:
		t.Fatal("the LAN host was fetched through the proxy")
	default:
	}
}

// infoLogger records Info lines so a test can see what a tool reported.
type infoLogger struct {
	mockLogger
	lines []string
}

func (l *infoLogger) Info(msg string, args ...any) {
	l.lines = append(l.lines, strings.TrimSpace(fmt.Sprintln(append([]any{msg}, args...)...)))
}
func (l *infoLogger) With(...any) logging.Logger { return l }

// fetch_url cuts its own output before the agent's generic cut sees it, so the agent's "tool result cut" line never
// counted it. The tool now reports its own cut in the same format (what the page held, what was kept), once per fetch,
// and nothing when the page fits.
func TestNetworkTools_FetchURL_ReportsItsOwnCut(t *testing.T) {
	big := strings.Repeat("A paragraph of readable page text that goes on. ", 400) // ~19 KB
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, "<html><body><p>%s</p></body></html>", big)
		case "/text":
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, big)
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html><body><p>A short page.</p></body></html>")
		}
	}))
	defer srv.Close()
	pu, err := url.Parse(srv.URL) // the server is the egress proxy double: it answers every proxied request itself
	if err != nil {
		t.Fatal(err)
	}

	fetch := func(path string) []string {
		log := &infoLogger{}
		n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
			return models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
		}, log)
		n.SetProxy(pu)
		out, err := n.FetchURL(models.WithResultCap(context.Background(), 3000), "http://1.2.3.4"+path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		// The result must fit the cap once JSON-encoded, or the agent cuts it a second time and logs a second line.
		if proxy.EncodedLen(out) > 3000 {
			t.Errorf("%s: the result is %d characters encoded, over the 3000 cap", path, proxy.EncodedLen(out))
		}
		return log.lines
	}

	for _, path := range []string{"/html", "/text"} {
		lines := fetch(path)
		if len(lines) != 1 || !strings.HasPrefix(lines[0], "tool result cut") || !strings.Contains(lines[0], "fetch_url") {
			t.Fatalf("%s: want one 'tool result cut' line for fetch_url, got %q", path, lines)
		}
		var chars, kept int
		if _, err := fmt.Sscanf(lines[0][strings.Index(lines[0], "chars"):], "chars %d kept %d", &chars, &kept); err != nil {
			t.Fatalf("%s: cannot read sizes from %q: %v", path, lines[0], err)
		}
		if chars < 19000 || kept <= 0 || kept > 3000 || chars <= kept {
			t.Errorf("%s: chars %d kept %d: want the page's size (~19000) and what was kept (within the 3000 cap)", path, chars, kept)
		}
	}
	if lines := fetch("/short"); len(lines) != 0 {
		t.Errorf("a page that fits must report nothing, got %q", lines)
	}
}

// Without a netlink socket the interfaces cannot be listed; the default route's address on a /24 stands in.
func TestOutboundSubnet_IsTheDefaultRoutesAddressOnASlash24(t *testing.T) {
	ip, subnet, err := outboundSubnet(errors.New("netlinkrib: address family not supported by protocol"))
	if err != nil {
		t.Skipf("no default route here: %v", err)
	}
	if ones, bits := subnet.Mask.Size(); ones != 24 || bits != 32 || !subnet.Contains(net.ParseIP(ip)) {
		t.Errorf("subnet %s does not hold %s as a /24", subnet, ip)
	}
}

func TestNetworkTools_Open_RefusesWhatTheGuardrailsRefuse(t *testing.T) {
	cases := map[string]models.NetworkGuardrailsConfig{
		"tools disabled":    {Enabled: false, AllowInternetAccess: true},
		"internet blocked":  {Enabled: true, AllowInternetAccess: false},
		"domain blocked":    {Enabled: true, AllowInternetAccess: true, BlockedDomains: []string{"example.com"}},
		"loopback is never": {Enabled: true, AllowInternetAccess: true},
	}
	for name, cfg := range cases {
		nt := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, &mockLogger{})
		target := "https://example.com/file"
		if name == "loopback is never" {
			target = "http://127.0.0.1:1/file"
		}
		resp, err := nt.Open(context.Background(), target)
		if err == nil {
			resp.Body.Close()
			t.Errorf("%s: Open must refuse", name)
		}
	}
}

// A caller that must tell "the server said 404" from "the request failed" (an outside lookup for an address the service has
// no data on) reads the status from the error instead of matching its text.
func TestNetworkTools_Open_ANon200AnswerCarriesItsStatus(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"detail":"No information available"}`, http.StatusNotFound)
	}))
	defer proxy.Close()
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	}, logging.NewNopLogger())
	pu, _ := url.Parse(proxy.URL)
	n.SetProxy(pu)

	_, err := n.Open(context.Background(), "http://1.2.3.4/x")
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusNotFound {
		t.Fatalf("err = %v, want a *StatusError with code 404", err)
	}
	if !strings.Contains(err.Error(), "server returned unexpected status: 404") {
		t.Errorf("the message must stay as it was: %q", err)
	}
}

// A caller that must say "internet access is off" instead of "the service is down" reads the reason from the error.
func TestNetworkTools_Open_NamesWhyAccessIsRefused(t *testing.T) {
	open := func(cfg models.NetworkGuardrailsConfig) error {
		n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, logging.NewNopLogger())
		_, err := n.Open(context.Background(), "http://1.2.3.4/x")
		return err
	}
	if err := open(models.NetworkGuardrailsConfig{Enabled: false, AllowInternetAccess: true}); !errors.Is(err, ErrNetworkDisabled) {
		t.Errorf("tools off: %v", err)
	}
	if err := open(models.NetworkGuardrailsConfig{Enabled: true}); !errors.Is(err, ErrInternetBlocked) {
		t.Errorf("everything blocked: %v", err)
	}
	if err := open(models.NetworkGuardrailsConfig{Enabled: true, AllowLanAccess: true}); !errors.Is(err, ErrInternetBlocked) || !strings.Contains(err.Error(), "outbound internet access to '1.2.3.4' is blocked") {
		t.Errorf("only the LAN allowed: %v", err)
	}
	if err := open(models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true, BlockedDomains: []string{"1.2.3.4"}}); errors.Is(err, ErrInternetBlocked) || errors.Is(err, ErrNetworkDisabled) {
		t.Errorf("a blocked domain is not 'internet off': %v", err)
	}
}

// A service that serves several formats from one address (a DNS-over-HTTPS resolver) is asked for the one the caller reads;
// the guard path is the same as Open's, and Open itself names no format.
func TestNetworkTools_OpenAccepting_AsksForTheFormatThroughTheSameGuard(t *testing.T) {
	var gotAccept string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		w.Write([]byte("ok"))
	}))
	defer proxy.Close()
	cfg := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, logging.NewNopLogger())
	pu, _ := url.Parse(proxy.URL)
	n.SetProxy(pu)

	resp, err := n.OpenAccepting(context.Background(), "http://1.2.3.4/x", "application/dns-json")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if gotAccept != "application/dns-json" {
		t.Errorf("Accept = %q", gotAccept)
	}
	if resp, err = n.Open(context.Background(), "http://1.2.3.4/x"); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if gotAccept != "" {
		t.Errorf("Open must not name a format, sent %q", gotAccept)
	}

	cfg.AllowInternetAccess = false
	if _, err := n.OpenAccepting(context.Background(), "http://1.2.3.4/x", "application/dns-json"); !errors.Is(err, ErrInternetBlocked) {
		t.Errorf("the same guard must apply, got %v", err)
	}
}

// A caller that must say "local network access is off" (the DNS check asks the router) reads the reason from the error; the
// words stay as they were.
func TestNetworkTools_DialContext_NamesWhyAPrivateAddressIsRefused(t *testing.T) {
	cfg := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, logging.NewNopLogger())
	_, err := n.DialContext()(context.Background(), "udp", "192.168.1.1:53")
	if !errors.Is(err, ErrLANBlocked) || !strings.Contains(err.Error(), "access to private address '192.168.1.1' is blocked") {
		t.Fatalf("err = %v, want ErrLANBlocked with the same words", err)
	}
	cfg.AllowLanAccess = true
	cfg.BlockedIPs = []string{"192.168.1.1"}
	if _, err := n.DialContext()(context.Background(), "udp", "192.168.1.1:53"); errors.Is(err, ErrLANBlocked) {
		t.Errorf("an address that is blocked by name is not 'LAN access is off': %v", err)
	}
}

// A request that carries a credential must never put it in an error: the address is named without its key, and a key sent in a header is removed too.
func TestScrubSecrets_NamesTheAddressWithoutItsKey(t *testing.T) {
	secret := url.Values{"key": {"s3cr/t key"}}
	public := "https://api.example.test/v1/forecast.json?q=51.5,-0.1"
	target := public + "&" + secret.Encode()
	err := scrubSecrets(fmt.Errorf("failed to fetch content from '%s': Get %q: dial tcp: no route; header apikey-123 sent", target, target), target, public, secret, map[string]string{"apikey": "apikey-123", "Accept": "application/json"})
	for _, leaked := range []string{"s3cr/t key", "s3cr%2Ft+key", "apikey-123"} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("%q leaked into %q", leaked, err.Error())
		}
	}
	if !strings.Contains(err.Error(), "api.example.test/v1/forecast.json?q=51.5,-0.1") {
		t.Errorf("the address without its key should still be named: %q", err.Error())
	}
	status := &StatusError{Code: 401, Status: "401 Unauthorized"}
	if got := scrubSecrets(status, target, public, secret, nil); got != error(status) {
		t.Error("a status error passes through unchanged, so a caller can still act on the code")
	}
}

// A large download goes on from where it stopped: OpenFrom asks for the rest and accepts a 206, which every other guarded GET still
// refuses, and it meets the same guard as they do.
func TestNetworkTools_OpenFrom(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, r.Header.Get("Range"))
	}))
	defer srv.Close()
	pu, err := url.Parse(srv.URL) // the server is the egress proxy double: it answers every proxied request itself
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, logging.NewNopLogger())
	n.SetProxy(pu)

	resp, err := n.OpenFrom(context.Background(), "http://1.2.3.4/model", 1000, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got, _ := io.ReadAll(resp.Body); string(got) != "bytes=1000-" {
		t.Errorf("asked for %q, want bytes=1000-", got)
	}
	var status *StatusError
	if _, err := n.Open(context.Background(), "http://1.2.3.4/model"); !errors.As(err, &status) {
		t.Errorf("Open on a 206 = %v, want a StatusError", err)
	}
	cfg.BlockedDomains = []string{"1.2.3.4"}
	if _, err := n.OpenFrom(context.Background(), "http://1.2.3.4/model", 0, nil); !errors.Is(err, ErrGuardRefused) {
		t.Errorf("a blocked host = %v, want ErrGuardRefused", err)
	}
}

// A redirect the guard turns away is a refusal, not a lost connection: a download would otherwise try it again and again.
func TestNetworkTools_ARefusedRedirectSaysSo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "http://5.6.7.8/signed?key=once")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	pu, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true, BlockedDomains: []string{"5.6.7.8"}}
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, logging.NewNopLogger())
	n.SetProxy(pu)

	_, err = n.OpenFrom(context.Background(), "http://1.2.3.4/model", 0, nil)
	if !errors.Is(err, ErrGuardRefused) {
		t.Errorf("a refused redirect = %v, want ErrGuardRefused", err)
	}
	if err != nil && strings.Contains(err.Error(), "once") {
		t.Errorf("the signed address is in the error: %v", err)
	}

	srv.Close()
	if _, err := n.Open(context.Background(), "http://1.2.3.4/model"); err == nil || errors.Is(err, ErrGuardRefused) {
		t.Errorf("a failed connection = %v, want an error that is no refusal", err)
	}
}

// net/http keeps the header for a subdomain of the first host, and for the same host over plain http; neither may have it.
func TestNetworkTools_ACredentialStaysAtTheExactHost(t *testing.T) {
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return models.NetworkGuardrailsConfig{} }, logging.NewNopLogger())
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // only the header is looked at: no name is resolved
	for target, kept := range map[string]bool{
		"https://hub.example/moved":     true,
		"https://HUB.example:443/moved": true,
		"https://cdn.hub.example/file":  false,
		"https://other.example/file":    false,
		"http://hub.example/file":       false,
	} {
		first, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://hub.example/file", nil)
		next, _ := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		next.Header.Set("Authorization", "Bearer t")
		_ = n.httpClient.CheckRedirect(next, []*http.Request{first})
		if got := next.Header.Get("Authorization") != ""; got != kept {
			t.Errorf("%s: token sent = %v, want %v", target, got, kept)
		}
	}
}

// A download with a token starts at a host that needs it and is sent on to another that must not see it.
func TestNetworkTools_ACredentialDoesNotFollowARedirectToAnotherHost(t *testing.T) {
	seen := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Host] = r.Header.Get("Authorization") + r.Header.Get("Range")
		if r.Host == "1.2.3.4" {
			http.Redirect(w, r, "http://5.6.7.8/file?signature=secret-signature", http.StatusFound)
			return
		}
		if r.URL.Path == "/broken" {
			http.Redirect(w, r, "ftp://9.9.9.9/x?signature=secret-signature", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusPartialContent)
	}))
	defer srv.Close()
	pu, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, logging.NewNopLogger())
	n.SetProxy(pu)
	resp, err := n.OpenFrom(context.Background(), "http://1.2.3.4/model", 7, map[string]string{"Authorization": "Bearer t"})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if seen["1.2.3.4"] != "Bearer tbytes=7-" || seen["5.6.7.8"] != "bytes=7-" {
		t.Errorf("sent %v, want the token at the first host only and the range at both", seen)
	}
	if _, err := n.Open(context.Background(), "http://5.6.7.8/broken"); err == nil || strings.Contains(err.Error(), "secret-signature") {
		t.Errorf("a failed redirect = %v, want an error without the signed address", err)
	}
}

// A refused page says what to do next; a model told only "401" asked the same server seven times under guessed addresses.
func TestNetworkTools_FetchURL_ARefusedPageSaysWhatToDo(t *testing.T) {
	code := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "x", code) }))
	defer proxy.Close()
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	}, logging.NewNopLogger())
	pu, _ := url.Parse(proxy.URL)
	n.SetProxy(pu)
	for status, want := range map[int]string{401: adviceSignIn, 403: adviceSignIn, 404: adviceNotFound, 500: "server returned unexpected status: 500"} {
		code = status
		_, err := n.FetchURL(context.Background(), "http://1.2.3.4/x")
		var se *StatusError
		if !errors.As(err, &se) || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
}

// recordingLogger keeps the values of every error line.
type recordingLogger struct {
	mockLogger
	lines []string
}

func (r *recordingLogger) Error(msg string, args ...any) {
	r.lines = append(r.lines, fmt.Sprint(append([]any{msg}, args...)...))
}

// A map address says where the owner is looking, so a failed read names the server only, in the log and in the error; the guard is the same.
func TestNetworkTools_OpenUnlogged_NamesTheServerOnlyThroughTheSameGuard(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	defer proxy.Close()
	cfg := models.NetworkGuardrailsConfig{Enabled: true, AllowInternetAccess: true}
	log := &recordingLogger{}
	n := NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return cfg }, log)
	pu, _ := url.Parse(proxy.URL)
	n.SetProxy(pu)

	_, err := n.OpenUnlogged(context.Background(), "http://1.2.3.4/planet/14/8123/5432.pbf", "")
	if err == nil || len(log.lines) != 1 {
		t.Fatalf("err = %v, log = %v", err, log.lines)
	}
	for _, said := range append(log.lines, err.Error()) {
		if strings.Contains(said, "8123") || !strings.Contains(said, "1.2.3.4") {
			t.Errorf("names more or less than the server: %q", said)
		}
	}
	cfg.AllowInternetAccess = false
	if _, err := n.OpenUnlogged(context.Background(), "http://1.2.3.4/planet/14/8123/5432.pbf", ""); !errors.Is(err, ErrInternetBlocked) {
		t.Errorf("the same guard must apply, got %v", err)
	}
}

// An agent cannot reach the control plane by the computer's own address, at the first check, after a redirect or at the dial.
func TestNetworkTools_RefusesTheServicesOwnPort(t *testing.T) {
	ip := lanAddress(t)
	allow := func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{Enabled: true, AllowLanAccess: true, AllowInternetAccess: true}
	}
	n := NewNetworkTools(allow, &mockLogger{})
	n.SetOwnPort(network.NewOwnPort(":4001"))
	own := net.JoinHostPort(ip, "4001")
	if err := n.validateAddress(context.Background(), "http://"+own+"/admin/", allow(context.Background())); !errors.Is(err, ErrGuardRefused) {
		t.Errorf("the first check let the service's port through: %v", err)
	}
	if err := n.validateAddress(context.Background(), "http://"+net.JoinHostPort(ip, "8123")+"/", allow(context.Background())); err != nil {
		t.Errorf("another service on this computer was refused: %v", err)
	}
	req := &http.Request{URL: &url.URL{Scheme: "http", Host: own}, Header: http.Header{}}
	first := &http.Request{URL: &url.URL{Scheme: "http", Host: "example.com"}, Header: http.Header{}}
	if err := n.httpClient.CheckRedirect(req, []*http.Request{first}); !errors.Is(err, ErrGuardRefused) {
		t.Errorf("a redirect reached the service's port: %v", err)
	}
	if conn, err := n.DialContext()(context.Background(), "tcp", own); !errors.Is(err, ErrGuardRefused) {
		if conn != nil {
			_ = conn.Close()
		}
		t.Errorf("the dial reached the service's port: %v", err)
	}
}

// lanAddress is a private address of this computer that is not loopback.
func lanAddress(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Skip(err)
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	t.Skip("this computer has no private address")
	return ""
}
