package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"llm-proxy/internal/platform/logging"
	api "llm-proxy/internal/transport/http"
	"llm-proxy/models"
)

// exposureConnection is how the request that asked for the card reached the server, so the page can tell the person what
// to do next without them reading a header. Peer is the address the connection came from (a proxy on this machine shows
// as 127.0.0.1), ForwardedProto what that proxy claims the browser used. Nothing here is secret.
type exposureConnection struct {
	Peer           string `json:"peer"`
	ForwardedProto string `json:"forwarded_proto,omitempty"`
	// PeerTrusted: the peer is already in server.trusted_proxies, so its forwarded protocol is believed.
	PeerTrusted bool   `json:"peer_trusted"`
	Host        string `json:"host"`
	// HostListed: the name this page was opened under is in server.allowed_hosts (an IP or machine name needs no entry).
	HostListed bool `json:"host_listed"`
	// CanTrustPeer: the peer is on this machine or at a private address of the home network, says HTTPS, and is not
	// trusted yet, so one click can trust it.
	CanTrustPeer bool `json:"can_trust_peer"`
	// PeerRemote: the peer is another machine (or a Docker network), so the click must confirm its address.
	PeerRemote bool `json:"peer_remote"`
}

// describeConnection reads the connection facts from the request and the two stored lists.
func describeConnection(r *http.Request, trusted, allowed []string) exposureConnection {
	c := exposureConnection{Host: strings.ToLower(hostWithoutPort(r.Host)), ForwardedProto: api.ForwardedProto(r)}
	peer, ok := api.PeerAddr(r)
	if !ok {
		return c
	}
	c.Peer = peer.String()
	c.PeerTrusted = api.TrustedPeer(r, trusted)
	c.CanTrustPeer = trustablePeer(r) && !c.PeerTrusted
	c.PeerRemote = !peer.IsLoopback()
	c.HostListed = slices.ContainsFunc(allowed, func(h string) bool { return strings.EqualFold(strings.TrimSpace(h), c.Host) })
	return c
}

// trustablePeer reports whether this request's peer may be offered for trust: a connection from this machine or from a
// private address (10/8, 172.16/12, 192.168/16, fc00::/7: another computer at home, a Docker bridge) that says the browser
// used HTTPS. A public address is never offered, and neither is a range: a wrong range lets anyone forge the forwarded
// address the sign-in lockout counts.
func trustablePeer(r *http.Request) bool {
	peer, ok := api.PeerAddr(r)
	return ok && (peer.IsLoopback() || peer.IsPrivate()) && api.ForwardedProto(r) == "https"
}

func hostWithoutPort(hostport string) string {
	if u, err := url.Parse("//" + hostport); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return hostport
}

// TrustProxy handles POST /admin/api/auth/exposure/trust-proxy. It trusts the exact address this very request came from,
// only when that is this machine or a private address and the proxy says the browser used HTTPS. A proxy on another
// machine must also be confirmed: the body {"address": "..."} has to equal the peer, so the person has seen which machine
// is being trusted; a different address, a range or an empty value is refused. It needs the passphrase again (a step-up
// route), which a script token never has.
func (h *ExposureHandlers) TrustProxy(w http.ResponseWriter, r *http.Request) {
	if !trustablePeer(r) {
		writeJSONError(w, http.StatusConflict, "open this page through your proxy over https first: this request did not come from a proxy on this machine or your home network saying https")
		return
	}
	peer, _ := api.PeerAddr(r)
	if !peer.IsLoopback() && !confirmsPeer(r, peer) {
		writeJSONError(w, http.StatusConflict, "confirm the address of the proxy: "+peer.String())
		return
	}
	if h.src.AddTrustedProxy == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "the trusted proxies cannot be saved here")
		return
	}
	if !slices.Contains(h.trustedList(), peer.String()) {
		if err := h.src.AddTrustedProxy(peer.String()); err != nil {
			logging.Error("trusted proxy not saved", "error", err)
			writeJSONError(w, http.StatusInternalServerError, "the trusted proxy could not be saved")
			return
		}
	}
	respondJSON(w, describeConnection(r, h.trustedList(), h.allowedList()))
}

// confirmsPeer reports whether the request body names exactly the peer's own address.
func confirmsPeer(r *http.Request, peer netip.Addr) bool {
	var req struct {
		Address string `json:"address"`
	}
	if r.Body == nil || json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req) != nil {
		return false
	}
	got, err := netip.ParseAddr(strings.TrimSpace(req.Address))
	return err == nil && got.Unmap() == peer
}

func (h *ExposureHandlers) trustedList() []string {
	if h.src.TrustedProxies == nil {
		return nil
	}
	return h.src.TrustedProxies()
}

func (h *ExposureHandlers) allowedList() []string {
	if h.src.AllowedHosts == nil {
		return nil
	}
	return h.src.AllowedHosts()
}

// hostLabel is one DNS label: letters, digits and inner hyphens.
var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

var errNotAHostName = errors.New("enter the name only, such as llm.example.com: no http://, port, path or wildcard")

// NormalizeHostName lower-cases and checks a name for server.allowed_hosts. An IP address, localhost and this machine's
// own name need no entry, so they are refused rather than stored for nothing.
func NormalizeHostName(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	name = strings.TrimSuffix(name, ".")
	if name == "" || len(name) > 253 || !strings.Contains(name, ".") {
		return "", errNotAHostName
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return "", errors.New("an IP address needs no entry: it is always allowed")
	}
	for _, label := range strings.Split(name, ".") {
		if !hostLabel.MatchString(label) {
			return "", errNotAHostName
		}
	}
	return name, nil
}

// WebhookHostNames are the host names of the registered webhook addresses, lower-cased.
func WebhookHostNames(reg models.RegistryData) []string {
	var out []string
	for _, c := range reg.Communication.Connectors {
		if u, err := url.Parse(c.WebhookURL); err == nil && u.Hostname() != "" {
			out = append(out, strings.ToLower(u.Hostname()))
		}
	}
	return out
}

// webhookHosts are the host names of the registered webhook addresses, lower-cased.
func (h *ExposureHandlers) webhookHosts() []string {
	if h.src.Registry == nil {
		return nil
	}
	return WebhookHostNames(h.src.Registry())
}

// AddAllowedHost handles POST /admin/api/auth/exposure/allowed-hosts {"host": "..."}: it lets the admin pages be opened
// under one more name. It only adds (removing a name can lock the person out of the page that removed it). It refuses the
// host of a registered webhook: that name is a public tunnel that must reach /api/v1/webhooks/ and nothing else.
func (h *ExposureHandlers) AddAllowedHost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host string `json:"host"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	name, err := NormalizeHostName(req.Host)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if slices.Contains(h.webhookHosts(), name) {
		writeJSONError(w, http.StatusConflict, "this name is the public address of a webhook: allowing it here would put the admin pages on the internet. Use a different name for the admin pages")
		return
	}
	if h.src.AddAllowedHost == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "the allowed names cannot be saved here")
		return
	}
	if !slices.Contains(h.allowedList(), name) {
		if err := h.src.AddAllowedHost(name); err != nil {
			logging.Error("allowed host not saved", "error", err)
			writeJSONError(w, http.StatusInternalServerError, "the name could not be saved")
			return
		}
	}
	respondJSON(w, struct {
		AllowedHosts []string `json:"allowed_hosts"`
	}{h.allowedList()})
}
