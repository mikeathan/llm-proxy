package app

import (
	"slices"
	"strings"

	api "llm-proxy/internal/transport/http"
	handlers "llm-proxy/internal/transport/http/handlers"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// The environment variables that let the operator of a service (a systemd unit, a container) name the front end that
// serves the admin pages, without opening the UI by IP address or editing settings.yml under the service's user.
const (
	// EnvAllowedHosts lists names (comma or space separated) to add to server.allowed_hosts, such as the public name of a
	// Cloudflare Tunnel.
	EnvAllowedHosts = "LLM_PROXY_ALLOWED_HOSTS"
	// EnvTrustedProxies lists addresses or ranges (comma or space separated) to add to server.trusted_proxies, such as
	// 127.0.0.1 for a tunnel or reverse proxy on this machine.
	EnvTrustedProxies = "LLM_PROXY_TRUSTED_PROXIES"
)

// ApplyExposureEnv merges EnvAllowedHosts and EnvTrustedProxies into the stored settings at startup. It only adds: an
// entry already listed is left alone and nothing is ever removed, as with the guide in the UI, so running it on every
// start is harmless and a value dropped from the environment later does not lock anyone out. A name or address that is
// not valid, and the public name of a registered webhook (which must reach /api/v1/webhooks/ and nothing else), is
// skipped with a warning; the rest still apply. An unset variable changes nothing.
func ApplyExposureEnv(dataMgr *storage.DataManager, getenv func(string) string) error {
	hosts := acceptedHosts(splitList(getenv(EnvAllowedHosts)), handlers.WebhookHostNames(dataMgr.Registry().Get()))
	proxies := acceptedProxies(splitList(getenv(EnvTrustedProxies)))
	if len(hosts) == 0 && len(proxies) == 0 {
		return nil
	}
	return dataMgr.System().Update(func(sys *models.SystemConfig) error {
		for _, host := range hosts {
			if !slices.Contains(sys.Server.AllowedHosts, host) {
				sys.Server.AllowedHosts = append(sys.Server.AllowedHosts, host)
				logging.Info("allowed host added from the environment", "host", host)
			}
		}
		for _, proxy := range proxies {
			if !slices.Contains(sys.Server.TrustedProxies, proxy) {
				sys.Server.TrustedProxies = append(sys.Server.TrustedProxies, proxy)
				logging.Info("trusted proxy added from the environment", "proxy", proxy)
			}
		}
		return nil
	})
}

// splitList splits an environment value at commas and white space.
func splitList(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
}

// acceptedHosts keeps the entries that are valid host names and not a webhook's public name, lower-cased and without
// repeats, and warns about each one it drops.
func acceptedHosts(entries, webhookHosts []string) []string {
	var out []string
	for _, entry := range entries {
		name, err := handlers.NormalizeHostName(entry)
		switch {
		case err != nil:
			logging.Warn("ignored an entry of "+EnvAllowedHosts, "entry", entry, "reason", err.Error())
		case slices.Contains(webhookHosts, name):
			logging.Warn("ignored an entry of "+EnvAllowedHosts+": it is the public address of a webhook", "entry", entry)
		case !slices.Contains(out, name):
			out = append(out, name)
		}
	}
	return out
}

// acceptedProxies keeps the entries that are an address or a range, without repeats, and warns about the rest.
func acceptedProxies(entries []string) []string {
	bad := api.InvalidProxyEntries(entries)
	var out []string
	for _, entry := range entries {
		switch {
		case slices.Contains(bad, entry):
			logging.Warn("ignored an entry of "+EnvTrustedProxies+": it is not an address or a range", "entry", entry)
		case !slices.Contains(out, entry):
			out = append(out, entry)
		}
	}
	return out
}
