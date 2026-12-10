package notifiers

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// The codes a webhook problem is sorted into. The frontend words each one (a plain explanation, the fix, a guide link), so the
// codes are a contract: add a code here and its words in frontend/src/constants/webhookProblems.ts together.
const (
	WebhookDNS          = "dns"          // Telegram cannot find the host name
	WebhookTLS          = "tls"          // the certificate or the TLS handshake was refused
	WebhookTimeout      = "timeout"      // nothing answered in time
	WebhookRefused      = "refused"      // something answered "no": the connection was refused
	WebhookUnauthorized = "unauthorized" // the service said 401: the webhook secret does not match
	WebhookForbidden    = "forbidden"    // 403: something in front of the service (a firewall, a bot rule) refused Telegram
	WebhookNotFound     = "not_found"    // 404: the path is wrong, or the connector is off or has another name
	WebhookRateLimited  = "rate_limited" // 429: normal under load, Telegram tries again
	WebhookServerError  = "server_error" // 500: the service itself failed
	WebhookOriginDown   = "origin_down"  // 502/503/504/520-530/1033: the tunnel is up but cannot reach the service
	WebhookNeedsHTTPS   = "needs_https"  // setWebhook: the address is not https
	WebhookBadPort      = "bad_port"     // setWebhook: Telegram only calls 80, 88, 443 and 8443
	WebhookBotToken     = "bot_token"    // the bot token was rejected
	WebhookOther        = "other"        // anything else: shown as Telegram wrote it
)

var wrongResponse = regexp.MustCompile(`(?i)wrong response from the webhook:\s*(\d{3,4})`)

// ClassifyWebhookProblem sorts what Telegram says about a webhook that fails (getWebhookInfo's last_error_message, or the
// description of a refused setWebhook) into a code. It matches substrings, case-insensitively: the Bot API page documents the
// fields but gives no example text, so these are the phrases Telegram's servers use in practice, and an unknown one is
// WebhookOther, shown to the person as written. "" gives "".
func ClassifyWebhookProblem(message string) string {
	msg := strings.ToLower(strings.TrimSpace(message))
	if msg == "" {
		return ""
	}
	if m := wrongResponse.FindStringSubmatch(msg); m != nil {
		return classifyStatus(m[1])
	}
	for _, rule := range problemPhrases {
		if strings.Contains(msg, rule.phrase) {
			return rule.code
		}
	}
	if msg == "unauthorized" || msg == "not found" {
		return WebhookBotToken // a Bot API answer for a token that does not exist
	}
	return WebhookOther
}

// problemPhrases are checked in order; the more specific phrase comes first.
var problemPhrases = []struct{ phrase, code string }{
	{"https url must be provided", WebhookNeedsHTTPS},
	{"can be set up only on ports", WebhookBadPort},
	{"failed to resolve host", WebhookDNS},
	{"ssl error", WebhookTLS},
	{"certificate", WebhookTLS},
	{"connection timed out", WebhookTimeout},
	{"timeout", WebhookTimeout},
	{"connection refused", WebhookRefused},
}

// classifyStatus is the code for an HTTP status Telegram got back from the webhook. A tunnel answers 502 (and Cloudflare 520
// to 530 and the 1xxx error pages) when it is up but the service behind it is not reachable.
func classifyStatus(status string) string {
	switch status {
	case "401":
		return WebhookUnauthorized
	case "403":
		return WebhookForbidden
	case "404":
		return WebhookNotFound
	case "429":
		return WebhookRateLimited
	case "500":
		return WebhookServerError
	case "502", "503", "504", "520", "521", "522", "523", "524", "525", "526", "527", "530":
		return WebhookOriginDown
	}
	if len(status) == 4 && status[0] == '1' { // Cloudflare's own error pages, such as 1033
		return WebhookOriginDown
	}
	return WebhookOther
}

// WebhookUnreachable is the code for an address Telegram's servers cannot reach from the internet.
const WebhookUnreachable = "unreachable_address"

// webhookPorts are the only ports Telegram delivers webhooks to.
var webhookPorts = map[string]bool{"443": true, "80": true, "88": true, "8443": true}

// CheckWebhookAddress validates a public webhook address before it is sent to Telegram. It returns ("", "") when the
// address is fine, ("", warning) when it is allowed but fragile (a Cloudflare quick tunnel changes on restart), and
// (code, explanation) when it must be refused. The explanation is plain language for the settings page.
func CheckWebhookAddress(raw string) (code, message string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return WebhookNeedsHTTPS, "Enter the full public address starting with https://, for example https://bot.example.com/api/v1/webhooks/<name>."
	}
	if u.Scheme != "https" {
		return WebhookNeedsHTTPS, "Telegram only delivers to https:// addresses. Put the app behind Cloudflare Tunnel or Tailscale Funnel, which give you one."
	}
	host := strings.ToLower(u.Hostname())
	if p := u.Port(); p != "" && !webhookPorts[p] {
		return WebhookBadPort, "Telegram only delivers to ports 443, 80, 88 and 8443. Use one of those on the public address."
	}
	if !isPublicHostName(host) {
		return WebhookUnreachable, "Telegram's servers are on the internet and cannot reach " + host + ". Use the public hostname your tunnel gives you (for example one ending in .ts.net or your own domain)."
	}
	if strings.HasSuffix(host, ".trycloudflare.com") {
		return "", "This is a Cloudflare quick tunnel: its address changes every time it restarts, so the webhook stops working until you register again, and it exposes every page of this app, not only the webhook. Use a named tunnel with the path rule from the guide."
	}
	return "", ""
}

// isPublicHostName is false for what the internet cannot resolve: an IP literal, localhost, a name with no dot and the
// private suffixes.
func isPublicHostName(host string) bool {
	if net.ParseIP(host) != nil || host == "localhost" || !strings.Contains(host, ".") {
		return false
	}
	for _, suffix := range []string{".local", ".internal", ".lan"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}
