package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"llm-proxy/models"
)

// proxyFixture is an ExposureHandlers whose stored lists the tests can read back.
type proxyFixture struct {
	h       *ExposureHandlers
	trusted []string
	hosts   []string
	hooks   map[string]models.ConnectorConfig
}

func newProxyFixture() *proxyFixture {
	f := &proxyFixture{hooks: map[string]models.ConnectorConfig{}}
	f.h = NewExposureHandlers(ExposureSource{
		TrustedProxies:  func() []string { return f.trusted },
		AllowedHosts:    func() []string { return f.hosts },
		AddTrustedProxy: func(a string) error { f.trusted = append(f.trusted, a); return nil },
		AddAllowedHost:  func(h string) error { f.hosts = append(f.hosts, h); return nil },
		Registry: func() models.RegistryData {
			return models.RegistryData{Communication: models.CommunicationConfig{Connectors: f.hooks}}
		},
	})
	return f
}

func proxiedRequest(remote, proto string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/admin/api/auth/exposure/trust-proxy", nil)
	r.RemoteAddr = remote
	r.Host = "llm.example.com"
	if proto != "" {
		r.Header.Set("X-Forwarded-Proto", proto)
	}
	return r
}

func TestTrustProxy_StoresTheExactPeerOfAnHTTPSRequest(t *testing.T) {
	f := newProxyFixture()
	w := httptest.NewRecorder()
	f.h.TrustProxy(w, proxiedRequest("127.0.0.1:51234", "https"))
	if w.Code != http.StatusOK || !slices.Equal(f.trusted, []string{"127.0.0.1"}) {
		t.Fatalf("code %d, trusted %v", w.Code, f.trusted)
	}
}

func TestTrustProxy_IsIdempotent(t *testing.T) {
	f := newProxyFixture()
	for range 2 {
		f.h.TrustProxy(httptest.NewRecorder(), proxiedRequest("[::1]:5000", "https"))
	}
	if len(f.trusted) != 1 || f.trusted[0] != "::1" {
		t.Errorf("trusted = %v", f.trusted)
	}
}

func TestTrustProxy_RefusesWhatItCannotVouchFor(t *testing.T) {
	cases := map[string]*http.Request{
		"a public peer":              proxiedRequest("203.0.113.7:4000", "https"),
		"no forwarded protocol":      proxiedRequest("127.0.0.1:4000", ""),
		"a plain http proxy":         proxiedRequest("127.0.0.1:4000", "http"),
		"https claimed then http":    proxiedRequest("127.0.0.1:4000", "https, http"),
		"an address that is no peer": proxiedRequest("not-an-address", "https"),
	}
	for name, r := range cases {
		f := newProxyFixture()
		w := httptest.NewRecorder()
		f.h.TrustProxy(w, r)
		if w.Code != http.StatusConflict || len(f.trusted) != 0 {
			t.Errorf("%s: code %d, trusted %v", name, w.Code, f.trusted)
		}
	}
}

func confirmedRequest(remote, proto, body string) *http.Request {
	r := proxiedRequest(remote, proto)
	r.Body = io.NopCloser(strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

// A proxy on another machine of the home network (cloudflared on a different computer, a Docker bridge) connects from a
// private address. It can be trusted, but only when the person confirms that exact address.
func TestTrustProxy_APrivatePeerNeedsItsOwnAddressConfirmed(t *testing.T) {
	for _, peer := range []string{"192.168.1.9", "10.0.0.5", "172.17.0.1", "[fd00::5]"} {
		addr := strings.Trim(peer, "[]")
		f := newProxyFixture()
		w := httptest.NewRecorder()
		f.h.TrustProxy(w, proxiedRequest(peer+":4000", "https"))
		if w.Code != http.StatusConflict || len(f.trusted) != 0 {
			t.Errorf("%s without a confirmation: code %d, trusted %v", peer, w.Code, f.trusted)
		}
		w = httptest.NewRecorder()
		f.h.TrustProxy(w, confirmedRequest(peer+":4000", "https", `{"address":"`+addr+`"}`))
		if w.Code != http.StatusOK || !slices.Equal(f.trusted, []string{addr}) {
			t.Errorf("%s confirmed: code %d, trusted %v", peer, w.Code, f.trusted)
		}
	}
}

func TestTrustProxy_ARemotePeerIsNeverTrustedOnAnotherAddressOrARange(t *testing.T) {
	for _, body := range []string{`{"address":"192.168.1.10"}`, `{"address":"192.168.1.0/24"}`, `{"address":"0.0.0.0/0"}`, `{"address":""}`, `not json`} {
		f := newProxyFixture()
		w := httptest.NewRecorder()
		f.h.TrustProxy(w, confirmedRequest("192.168.1.9:4000", "https", body))
		if w.Code != http.StatusConflict || len(f.trusted) != 0 {
			t.Errorf("%s: code %d, trusted %v", body, w.Code, f.trusted)
		}
	}
}

func TestTrustProxy_APublicPeerIsRefusedEvenConfirmed(t *testing.T) {
	f := newProxyFixture()
	w := httptest.NewRecorder()
	f.h.TrustProxy(w, confirmedRequest("203.0.113.7:4000", "https", `{"address":"203.0.113.7"}`))
	if w.Code != http.StatusConflict || len(f.trusted) != 0 {
		t.Errorf("code %d, trusted %v", w.Code, f.trusted)
	}
}

func TestDescribeConnection_ARemotePrivatePeerIsOfferedWithAConfirmation(t *testing.T) {
	got := describeConnection(proxiedRequest("192.168.1.9:4000", "https"), nil, nil)
	if !got.CanTrustPeer || !got.PeerRemote {
		t.Errorf("%+v", got)
	}
	if got := describeConnection(proxiedRequest("127.0.0.1:4000", "https"), nil, nil); got.PeerRemote {
		t.Errorf("a loopback peer needs no confirmation: %+v", got)
	}
}

func TestTrustProxy_TakesNoAddressFromTheRequest(t *testing.T) {
	f := newProxyFixture()
	r := proxiedRequest("127.0.0.1:4000", "https")
	r.Header.Set("X-Forwarded-For", "0.0.0.0/0")
	f.h.TrustProxy(httptest.NewRecorder(), r)
	if !slices.Equal(f.trusted, []string{"127.0.0.1"}) {
		t.Errorf("trusted = %v", f.trusted)
	}
}

func hostRequest(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/admin/api/auth/exposure/allowed-hosts", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestAddAllowedHost_AddsANormalizedName(t *testing.T) {
	f := newProxyFixture()
	w := httptest.NewRecorder()
	f.h.AddAllowedHost(w, hostRequest(`{"host":"  LLM.Example.com "}`))
	if w.Code != http.StatusOK || !slices.Equal(f.hosts, []string{"llm.example.com"}) {
		t.Fatalf("code %d, hosts %v", w.Code, f.hosts)
	}
	f.h.AddAllowedHost(httptest.NewRecorder(), hostRequest(`{"host":"llm.example.com"}`))
	if len(f.hosts) != 1 {
		t.Errorf("a name already listed is not added twice: %v", f.hosts)
	}
}

func TestAddAllowedHost_RefusesWhatIsNotAName(t *testing.T) {
	for _, bad := range []string{"", "https://llm.example.com", "llm.example.com:443", "llm.example.com/admin", "a b", "*.example.com", "localhost", "192.168.1.5", "-bad.example.com", "x", strings.Repeat("a", 260) + ".com"} {
		f := newProxyFixture()
		w := httptest.NewRecorder()
		f.h.AddAllowedHost(w, hostRequest(`{"host":"`+bad+`"}`))
		if w.Code != http.StatusBadRequest || len(f.hosts) != 0 {
			t.Errorf("%q: code %d, hosts %v", bad, w.Code, f.hosts)
		}
	}
}

func TestAddAllowedHost_RefusesTheHostOfARegisteredWebhook(t *testing.T) {
	f := newProxyFixture()
	c := inboundConnector("secret")
	c.WebhookURL = "https://Bot.Example.com/api/v1/webhooks/telegram"
	f.hooks["telegram"] = c
	w := httptest.NewRecorder()
	f.h.AddAllowedHost(w, hostRequest(`{"host":"bot.example.com"}`))
	if w.Code != http.StatusConflict || len(f.hosts) != 0 {
		t.Errorf("a public webhook tunnel must not also open /admin: code %d, hosts %v", w.Code, f.hosts)
	}
}

func TestDescribeConnection_SaysWhatTheServerSaw(t *testing.T) {
	r := proxiedRequest("127.0.0.1:4000", "https")
	got := describeConnection(r, nil, []string{"llm.example.com"})
	if got.Peer != "127.0.0.1" || got.ForwardedProto != "https" || got.PeerTrusted || !got.CanTrustPeer || !got.HostListed || got.Host != "llm.example.com" {
		t.Errorf("%+v", got)
	}
	got = describeConnection(r, []string{"127.0.0.1"}, nil)
	if !got.PeerTrusted || got.CanTrustPeer || got.HostListed {
		t.Errorf("a trusted peer is not offered again: %+v", got)
	}
}
