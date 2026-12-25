package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/network"
	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

// NetworkTools provides native capability-based network operations.
type NetworkTools struct {
	configProvider func(ctx context.Context) models.NetworkGuardrailsConfig
	httpClient     *http.Client
	logger         logging.Logger
	// proxyAddr is the configured egress-proxy "host:port" ("" = direct). The
	// guarded DialContext must allow dialing THIS address (loopback) even
	// though loopback is otherwise blocked for agents — the policy applies to
	// the proxied target, not to the proxy itself. Set once at construction
	// (composition root) before the client serves any request.
	proxyAddr string

	// egressAllows is the operator's egress allow-list, set only when the egress proxy runs (SetEgressPolicy). HTTP
	// traffic meets it in the proxy; a connector that dials a socket itself, such as SMTP, asks EgressAllows first so the
	// list means the same for every connector.
	egressAllows func(host string) bool

	// ownPort refuses this service's own port on this computer's addresses (SetOwnPort); nil refuses nothing.
	ownPort *network.OwnPort
}

func NewNetworkTools(provider func(ctx context.Context) models.NetworkGuardrailsConfig, logger logging.Logger) *NetworkTools {
	n := &NetworkTools{
		configProvider: provider,
		logger:         logger,
	}

	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	// Custom transport with DialContext for DNS rebinding protection and connection pooling
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// Dialing the configured egress proxy itself is permitted by
			// construction: it is the single loopback exception. For proxied
			// requests the full LAN/internet policy runs in validateAddress (the
			// original URL and every redirect target), and the proxy applies
			// network.CheckAlwaysBlocked to the IP it actually dials. Residual: the
			// proxy resolves the name again without the LAN policy, so a DNS answer
			// that changes to a LAN address between the two lookups is not caught.
			// Requests that do not ride the proxy (no SetProxy) go through the full
			// validation here, on the dialed IP.
			if addr == n.proxyAddr {
				return dialer.DialContext(ctx, network, addr)
			}

			cfg := n.configProvider(ctx)

			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("invalid address format: %w", err)
			}

			// Use pure-Go resolver (PreferGo) scoped to network tool; respects
			// context cancellation where the default cgo resolver does not.
			ips, err := (&net.Resolver{PreferGo: true}).LookupIP(ctx, "ip", host)
			if err != nil {
				return nil, fmt.Errorf("DNS lookup failed: %w", err)
			}

			// Validate all resolved IPs to prevent rebinding attacks
			for _, ip := range ips {
				if err := n.validateTarget(ip, port, cfg); err != nil {
					return nil, err
				}
			}

			// Dial the first resolved IP
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	n.httpClient = &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("too many redirects")
			}
			keepCredentialAtHost(req, via[0])
			// Each redirect target gets the same pre-check as the original URL.
			// Without a proxy the dial guard would also catch it, but with the
			// egress proxy on, the transport only dials the proxy, so this is the
			// only place the LAN/internet policy sees a redirect.
			return n.validateAddress(req.Context(), req.URL.String(), n.configProvider(req.Context()))
		},
	}

	return n
}

// keepCredentialAtHost takes the Authorization header off a redirect that leaves the first request's host or its encryption. net/http
// does so for an unrelated host only: a subdomain would still get it.
func keepCredentialAtHost(req, first *http.Request) {
	sameHost := strings.EqualFold(req.URL.Hostname(), first.URL.Hostname())
	if !sameHost || (first.URL.Scheme == "https" && req.URL.Scheme != "https") {
		req.Header.Del("Authorization")
	}
}

// FetchURL downloads the content of a remote URL.
func (n *NetworkTools) Config(ctx context.Context) models.NetworkGuardrailsConfig {
	return n.configProvider(ctx)
}

// ErrNetworkDisabled and ErrInternetBlocked are why a request was refused before it was made: the network tools are switched
// off, or the guardrails allow no internet access. A caller wraps them with its own wording; errors.Is finds them.
var (
	ErrNetworkDisabled = errors.New("network tools are disabled")
	ErrInternetBlocked = errors.New("internet access is blocked")
)

// StatusError is the error Open returns for an answer that is not a 200, so a caller can act on the status without matching text.
type StatusError struct {
	Code   int
	Status string
}

func (e *StatusError) Error() string { return "server returned unexpected status: " + e.Status }

// Open makes a guarded GET and returns the response for the caller to stream and close: network tools on, internet
// access allowed, the host not blocked, every resolved address and redirect target vetted. Only a 200 answer is returned.
// FetchURL reads such a response as capped text; a caller that needs more (an operator-triggered download of a data file)
// streams the body itself and sets its own cap.
func (n *NetworkTools) Open(ctx context.Context, targetURL string) (*http.Response, error) {
	return n.OpenAccepting(ctx, targetURL, "")
}

// OpenAccepting is Open for a service that serves several formats from one address: accept, if not empty, is sent as the
// Accept header. The guard path is the same.
func (n *NetworkTools) OpenAccepting(ctx context.Context, targetURL, accept string) (*http.Response, error) {
	return n.OpenWith(ctx, targetURL, accept, nil)
}

// OpenUnlogged is OpenAccepting for an address that says something about the owner, such as the part of a map they look at: a log line and an error name the
// server only. The guard path is the same.
func (n *NetworkTools) OpenUnlogged(ctx context.Context, targetURL, accept string) (*http.Response, error) {
	return n.open(ctx, guardedGet{url: targetURL, logURL: ExtractHost(targetURL), accept: accept, client: n.httpClient})
}

// OpenWith is OpenAccepting for a service that needs request headers of its own (an API key). The guard path is the same; a redirect to
// another host does not get an Authorization header (keepCredentialAtHost);
// the caller must never put a header it would not want a log to hold, and the failure log names the URL only.
func (n *NetworkTools) OpenWith(ctx context.Context, targetURL, accept string, headers map[string]string) (*http.Response, error) {
	return n.open(ctx, guardedGet{url: targetURL, logURL: targetURL, accept: accept, headers: headers, client: n.httpClient})
}

// OpenFrom is OpenWith for a large file fetched in more than one go: it asks for the bytes from offset to the end. The answer is a 206 that
// starts there, or a 200 with the whole file from a server that does not do ranges, so the caller must look at the status before it
// appends. The guard path is the same as Open's.
func (n *NetworkTools) OpenFrom(ctx context.Context, targetURL string, offset int64, headers map[string]string) (*http.Response, error) {
	all := map[string]string{"Range": fmt.Sprintf("bytes=%d-", offset)}
	maps.Copy(all, headers)
	return n.open(ctx, guardedGet{url: targetURL, logURL: targetURL, headers: all, client: n.httpClient, partial: true})
}

// OpenCredentialed is OpenWith for a request that carries a credential, in a header or in the address (secret is added to publicURL's query). The
// credential is kept out of every log line and error (the address is shown without it), and a redirect is not followed, so a key is never sent to
// whatever address an answer points at. The guard path is otherwise the same.
func (n *NetworkTools) OpenCredentialed(ctx context.Context, publicURL string, secret url.Values, accept string, headers map[string]string) (*http.Response, error) {
	target := publicURL
	if len(secret) > 0 {
		sep := "?"
		if strings.Contains(publicURL, "?") {
			sep = "&"
		}
		target += sep + secret.Encode()
	}
	client := *n.httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := n.open(ctx, guardedGet{url: target, logURL: publicURL, accept: accept, headers: headers, client: &client})
	if err != nil {
		return nil, scrubSecrets(err, target, publicURL, secret, headers)
	}
	return resp, nil
}

// scrubSecrets rewrites an error so it names publicURL, never the address with its key, and holds no secret value (as typed or percent-encoded).
func scrubSecrets(err error, target, publicURL string, secret url.Values, headers map[string]string) error {
	var se *StatusError
	if errors.As(err, &se) {
		return err
	}
	text := strings.ReplaceAll(err.Error(), target, publicURL)
	var values []string
	for _, vs := range secret {
		values = append(values, vs...)
	}
	for name, v := range headers {
		if !strings.EqualFold(name, "Accept") {
			values = append(values, v)
		}
	}
	for _, v := range values {
		if v != "" {
			text = strings.ReplaceAll(strings.ReplaceAll(text, v, "***"), url.QueryEscape(v), "***")
		}
	}
	return errors.New(text)
}

// guardedGet is one request open makes. logURL is what a log line or error may name; partial accepts a 206 as well as a 200.
type guardedGet struct {
	url, logURL, accept string
	headers             map[string]string
	client              *http.Client
	partial             bool
}

func (g guardedGet) accepts(status int) bool {
	return status == http.StatusOK || (g.partial && status == http.StatusPartialContent)
}

// open is the guarded GET behind OpenWith, OpenFrom and OpenCredentialed.
func (n *NetworkTools) open(ctx context.Context, get guardedGet) (*http.Response, error) {
	targetURL, logURL := get.url, get.logURL
	cfg := n.configProvider(ctx)
	if !cfg.Enabled {
		return nil, ErrNetworkDisabled
	}

	if !cfg.AllowInternetAccess && !cfg.AllowLanAccess {
		return nil, fmt.Errorf("network access is fully blocked by guardrails: %w", ErrInternetBlocked)
	}

	// Security Check: Blocked Domains
	host := ExtractHost(targetURL)
	if err := ValidateDomainBoundary(host, cfg.BlockedDomains); err != nil {
		return nil, err
	}

	// Initial pre-check (best effort, real check is in DialContext)
	if err := n.validateAddress(ctx, targetURL, cfg); err != nil {
		return nil, err
	}

	// Use the shared httpClient which has the security-locked DialContext and pooling
	req, err := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare request: %w", err)
	}
	req.Header.Set("User-Agent", "LLM-Proxy-Agent/1.0")
	if get.accept != "" {
		req.Header.Set("Accept", get.accept)
	}
	for name, value := range get.headers {
		req.Header.Set(name, value)
	}

	resp, err := get.client.Do(req)
	if err != nil {
		err = withoutAddress(err)
		n.logger.Error("Network fetch failed", "url", logURL, "error", strings.ReplaceAll(err.Error(), targetURL, logURL))
		return nil, fetchError{msg: fmt.Sprintf("failed to fetch content from '%s': %s", logURL, strings.ReplaceAll(err.Error(), targetURL, logURL)), cause: err}
	}
	if !get.accepts(resp.StatusCode) {
		resp.Body.Close()
		return nil, &StatusError{Code: resp.StatusCode, Status: resp.Status}
	}
	return resp, nil
}

// fetchError is a request that failed on its way. It has no Unwrap, so the cause's own words stay out of reach, and answers errors.Is
// only for a refusal by the owner's network settings, which a redirect or the dial can meet after the first check has passed.
type fetchError struct {
	msg   string
	cause error
}

func (e fetchError) Error() string { return e.msg }

func (e fetchError) Is(target error) bool {
	refusal := target == ErrGuardRefused || target == ErrLANBlocked || target == ErrInternetBlocked
	return refusal && errors.Is(e.cause, target)
}

// withoutAddress is why a request failed, without the address net/http puts in front: after a redirect that is one the caller never named,
// often signed for a while and as good as a key.
func withoutAddress(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func (n *NetworkTools) FetchURL(ctx context.Context, targetURL string) (string, error) {
	cfg := n.configProvider(ctx)
	resp, err := n.Open(ctx, targetURL)
	if err != nil {
		return "", withStatusAdvice(err)
	}
	defer resp.Body.Close()

	limit := units.KiB(cfg.MaxFetchSizeKB)
	if limit <= 0 {
		limit = units.MiB(1) // 1 MiB default
	}

	lr := &io.LimitedReader{R: resp.Body, N: limit}
	data, err := io.ReadAll(lr)
	if err != nil && err != io.EOF {
		return "", err
	}

	capChars := proxy.ResultCap(ctx)
	shown, full := fetchedText(resp.Header.Get("Content-Type"), data, lr.N <= 0, capChars)
	out := fitHeadTail(shown, capChars)
	n.reportCut(full, capChars, out)
	return out, nil
}

// What a model can do about a refused page; without it, it asks the same server again under guessed addresses.
const (
	adviceSignIn   = "the address wants a sign-in, which fetch_url cannot give, so do not try it again; if one of your tools reads this service, use that tool, otherwise tell the owner"
	adviceNotFound = "nothing is at this address; do not guess another one: use a link you were given or have read"
)

// withStatusAdvice adds what to do next to a page the server refused.
func withStatusAdvice(err error) error {
	var status *StatusError
	if !errors.As(err, &status) {
		return err
	}
	switch status.Code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: %s", err, adviceSignIn)
	case http.StatusNotFound, http.StatusGone:
		return fmt.Errorf("%w: %s", err, adviceNotFound)
	}
	return err
}

// reportCut logs a fetch whose page exceeded the cap, in the format of the agent's own "tool result cut" line: what the
// page held and what was kept, both JSON-encoded, once per fetch. The tool cuts its output before the agent's generic cut
// sees it, so that cut never counted this one.
func (n *NetworkTools) reportCut(full, capChars int, kept string) {
	if full > capChars {
		n.logger.Info("tool result cut", "tool", "fetch_url", "chars", full, "kept", proxy.EncodedLen(kept))
	}
}

// guardrailCutNote follows a body the size guardrail stopped reading.
const guardrailCutNote = "\n... (content truncated by network guardrails)"

// fetchedText is what the model reads of a response: an HTML page as its readable text (the result cap would
// otherwise spend itself on the page's markup), anything else as it came. cutShort marks a body the size
// guardrail stopped reading.
func fetchedText(contentType string, data []byte, cutShort bool, capChars int) (shown string, full int) {
	text := string(data)
	note := ""
	if cutShort {
		note = guardrailCutNote
	}
	if isHTML(contentType, data) {
		text = htmlToText(text)
		full = proxy.EncodedLen(text) + proxy.EncodedLen(note)
		text = pageHead(text, proxy.EncodedLen(note), capChars)
	} else {
		full = proxy.EncodedLen(text) + proxy.EncodedLen(note)
	}
	return text + note, full
}

// validateAddress ensures the target host complies with LAN/Internet access rules.
func (n *NetworkTools) validateAddress(ctx context.Context, address string, cfg models.NetworkGuardrailsConfig) error {
	host := ExtractHost(address)

	// Domain Check at label boundaries
	if err := ValidateDomainBoundary(host, cfg.BlockedDomains); err != nil {
		return err
	}

	// SEC-H2: DNS pre-check with pure-Go resolver for context-aware cancellation.
	ips, err := (&net.Resolver{PreferGo: true}).LookupIP(ctx, "ip", host)
	if err != nil {
		// Fail closed, like the dial guard: an address that cannot be classified
		// is not reachable.
		return fmt.Errorf("cannot resolve '%s' to validate it: %w", host, err)
	}

	for _, ip := range ips {
		if err := n.validateTarget(ip, portOf(address), cfg); err != nil {
			return err
		}
	}

	return nil
}

// portOf is the port a request to address goes to.
func portOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// validateTarget is validateIP, and the refusal of this service's own port.
func (n *NetworkTools) validateTarget(ip net.IP, port string, cfg models.NetworkGuardrailsConfig) error {
	if err := n.ownPort.Check(ip, port); err != nil {
		return guardRefusal{msg: err.Error(), cause: err}
	}
	return n.validateIP(ip, cfg)
}

func (n *NetworkTools) validateIP(ip net.IP, cfg models.NetworkGuardrailsConfig) error {
	// SAFETY: unspecified, loopback, link-local and multicast addresses are
	// ALWAYS blocked for agents to prevent poking at host-only services (0.0.0.0
	// routes to localhost) or cloud metadata APIs. One shared classifier.
	if err := network.CheckAlwaysBlocked(ip); err != nil {
		return guardRefusal{msg: err.Error(), cause: err}
	}

	isPrivate := network.IsLAN(ip)

	if isPrivate && !cfg.AllowLanAccess {
		return lanBlockedError{ip: ip.String()}
	}
	if !isPrivate && !cfg.AllowInternetAccess {
		return fmt.Errorf("outbound internet access to '%s' is blocked: %w", ip.String(), ErrInternetBlocked)
	}

	for _, blocked := range cfg.BlockedIPs {
		if ip.String() == blocked {
			return guardRefusal{msg: fmt.Sprintf("access to IP '%s' is explicitly blocked", ip.String())}
		}
	}
	return nil
}

// ErrLANBlocked is what a refused private address is: the network settings do not allow local network access.
var ErrLANBlocked = errors.New("local network access is blocked")

// lanBlockedError keeps the refusal's words and answers errors.Is(err, ErrLANBlocked).
type lanBlockedError struct{ ip string }

func (e lanBlockedError) Error() string { return "access to private address '" + e.ip + "' is blocked" }

func (e lanBlockedError) Is(target error) bool {
	return target == ErrLANBlocked || target == ErrGuardRefused
}

// ErrGuardRefused is what a request the guard turned away is: a blocked domain, a blocked or always-blocked address, or a private
// address the settings do not allow. It is not the switches being off (ErrNetworkDisabled, ErrInternetBlocked) and not a failed
// request.
var ErrGuardRefused = errors.New("the guard refused the address")

// guardRefusal keeps the refusal's words and answers errors.Is(err, ErrGuardRefused) and, if there is one, errors.Is(err, cause).
type guardRefusal struct {
	msg   string
	cause error
}

func (e guardRefusal) Error() string { return e.msg }

func (e guardRefusal) Is(target error) bool { return target == ErrGuardRefused }

func (e guardRefusal) Unwrap() error { return e.cause }

// maxRedirects bounds how many redirects a fetch follows.
const maxRedirects = 5

// GetNetworkInfo returns the local IP and subnet mask.
func (n *NetworkTools) GetNetworkInfo(ctx context.Context) (string, error) {
	cfg := n.configProvider(ctx)
	if !cfg.Enabled || !cfg.AllowLanAccess {
		return "", fmt.Errorf("network discovery is disabled or LAN access is blocked")
	}

	ip, subnet, err := n.getLocalSubnet()
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Local IP: %s\nSubnet Mask: %s\nSubnet CIDR: %s", ip, subnet.Mask.String(), subnet.String()), nil
}

func (n *NetworkTools) getLocalSubnet() (string, *net.IPNet, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		// Listing interfaces needs a netlink socket, which a service run under systemd's RestrictAddressFamilies may not
		// open. The kernel can still say which address the default route sends from (an UDP "connection" sends nothing).
		return outboundSubnet(err)
	}
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String(), ipnet, nil
			}
		}
	}
	return "", nil, fmt.Errorf("no valid local IPv4 address found")
}

// outboundSubnet is the fallback when interfaces cannot be listed: the default route's local address on an assumed /24.
func outboundSubnet(listErr error) (string, *net.IPNet, error) {
	conn, err := net.Dial("udp4", "8.8.8.8:80")
	if err != nil {
		return "", nil, listErr
	}
	defer conn.Close()
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || addr.IP == nil {
		return "", nil, listErr
	}
	ipnet := &net.IPNet{IP: addr.IP.Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)}
	return addr.IP.String(), ipnet, nil
}

// ValidateDomainBoundary checks if a host matches any blocked domains at label boundaries.
func ValidateDomainBoundary(host string, blockedDomains []string) error {
	hostLower := strings.ToLower(host)
	for _, blocked := range blockedDomains {
		blocked = strings.ToLower(blocked)
		if hostLower == blocked || strings.HasSuffix(hostLower, "."+blocked) {
			return guardRefusal{msg: fmt.Sprintf("access to domain '%s' is blocked by guardrails", blocked)}
		}
	}
	return nil
}

func ExtractHost(address string) string {
	u, err := url.Parse(address)
	if err == nil && u.Hostname() != "" {
		return u.Hostname()
	}

	// Fallback for raw hosts or malformed URLs
	host := address
	if strings.Contains(address, "://") {
		parts := strings.Split(address, "://")
		if len(parts) > 1 {
			host = strings.Split(parts[1], "/")[0]
		}
	}

	if strings.Contains(host, ":") {
		h, _, err := net.SplitHostPort(host)
		if err == nil {
			return h
		}
	}
	return host
}

// HTTPClient returns the underlying guarded http.Client.
func (n *NetworkTools) HTTPClient() *http.Client {
	return n.httpClient
}

// SetProxy routes this client's outbound traffic through an HTTP forward proxy
// (egress proxy, sandboxing plan D2). The guarded DialContext remains the
// transport dialer — it now dials the loopback proxy (the single permitted
// loopback exception, see the DialContext above), which resolves and forwards
// per its policy. Agent tool-level guardrails (blocked domains, allow flags,
// scope) still run before the request is sent. Must be called before the
// client serves requests; setting a nil proxyURL is a no-op.
func (n *NetworkTools) SetProxy(proxyURL *url.URL) {
	if proxyURL == nil {
		return
	}
	tr, ok := n.httpClient.Transport.(*http.Transport)
	if !ok {
		return
	}
	n.proxyAddr = proxyURL.Host
	tr.Proxy = http.ProxyURL(proxyURL)
}

// SetEgressPolicy sets the host check EgressAllows applies. Called at start-up, with the same policy the egress proxy
// enforces, and only when the proxy runs.
func (n *NetworkTools) SetEgressPolicy(allows func(host string) bool) { n.egressAllows = allows }

// SetOwnPort refuses requests to this service's own port on this computer's addresses. Set once at construction, for the tools an agent calls; the
// owner's saved sources and the network audit, which looks at this computer too, do not set it.
func (n *NetworkTools) SetOwnPort(own *network.OwnPort) { n.ownPort = own }

// EgressAllows reports whether the operator's egress policy lets this host be reached. True when no policy is set.
func (n *NetworkTools) EgressAllows(host string) bool {
	return n.egressAllows == nil || n.egressAllows(host)
}

// DialContext returns a guarded dial function compatible with http.Transport.DialContext.
func (n *NetworkTools) DialContext() func(ctx context.Context, network, addr string) (net.Conn, error) {
	return n.httpClient.Transport.(*http.Transport).DialContext
}
