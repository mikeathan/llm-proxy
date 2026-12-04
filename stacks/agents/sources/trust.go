package sources

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// The trust check (ADR-0110): a look at a source, or at an API description, that says in fixed words what the owner should know before saving
// it. It is a pure function over the entry, run only when the owner presses Test or Find reads or opens the list, so it adds no request, no
// background work and no prompt. It never refuses: it informs; a refusal belongs to Validate.
const (
	// LevelWarn is worth reading before saving; LevelNote is for information.
	LevelWarn = "warn"
	LevelNote = "note"
)

// Finding is one thing the check found, in fixed words.
type Finding struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// actionWords are path words that name an action. Every read is a GET, but a service may act on one: a GET that restarts, deletes or
// switches something is a known way for a "read" to do harm.
var actionWords = map[string]bool{
	"delete": true, "remove": true, "restart": true, "reboot": true, "shutdown": true, "poweroff": true, "kill": true,
	"reset": true, "clear": true, "purge": true, "wipe": true, "disable": true, "enable": true, "stop": true, "start": true, "toggle": true,
	"logout": true, "revoke": true, "drop": true, "format": true,
}

// tokenShaped is a long run of letters and digits with no spaces, such as a key pasted into a query value.
var tokenShaped = regexp.MustCompile(`^[A-Za-z0-9_\-]{24,}$`)

// Review says what the owner should know about a source: where it sends, what travels with it, and what its reads might do.
func Review(s Source) []Finding {
	out := ReviewAddress(s.URL, s.Auth.NeedsSecret())
	for _, rd := range s.Reads {
		if w := actionWord(rd.Path); w != "" {
			out = append(out, Finding{LevelWarn, "The read " + quoteName(rd.Name) + " has \"" + w + "\" in its address. Reads only ask, but some services act on a GET: check what it does before saving."})
		}
		if v := tokenInQuery(rd.Path); v {
			out = append(out, Finding{LevelWarn, "The read " + quoteName(rd.Name) + " has a value in its address that looks like a key. A key belongs in the sign-in box, where it is kept sealed."})
		}
	}
	return out
}

// ReviewAddress says what the owner should know about where an address sends and whether a sign-in value travels with it. It serves HTTP
// sources and MCP servers alike.
func ReviewAddress(raw string, needsKey bool) []Finding {
	base, err := validateBase(raw)
	if err != nil {
		return nil
	}
	switch {
	case base.Scheme == "http" && !isLANHost(base.Hostname()):
		return []Finding{{LevelWarn, "This address is on the internet over plain http: anyone on the way can read what is sent and received" + keyClause(needsKey) + ". Use https if the service offers it."}}
	case base.Scheme == "http" && needsKey:
		return []Finding{{LevelNote, "The sign-in value is sent over plain http on your own network: anyone who can see this network's traffic can read it."}}
	case needsKey:
		return []Finding{{LevelNote, "The sign-in value is sent to " + base.Host + " with every read, and only to it."}}
	}
	return nil
}

func keyClause(needsKey bool) string {
	if needsKey {
		return ", the sign-in value included"
	}
	return ""
}

// quoteName shows a read's name, which Validate limits to plain characters.
func quoteName(name string) string { return "\"" + name + "\"" }

// actionWord is the first path segment (or word of one) that names an action, or "".
func actionWord(path string) string {
	p, _, _ := strings.Cut(path, "?")
	for _, seg := range strings.FieldsFunc(strings.ToLower(p), func(r rune) bool { return r == '/' || r == '-' || r == '_' || r == '.' }) {
		if actionWords[seg] {
			return seg
		}
	}
	return ""
}

// tokenInQuery says a query value looks like a key (secretInQuery already refuses the usual names).
func tokenInQuery(path string) bool {
	u, err := url.Parse(path)
	if err != nil {
		return false
	}
	for _, vs := range u.Query() {
		for _, v := range vs {
			if tokenShaped.MatchString(v) && strings.ContainsAny(v, "0123456789") && strings.ContainsAny(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
				return true
			}
		}
	}
	return false
}

// isLANHost says the host is this computer or on a private network: a private, loopback or link-local address, a name with no dot, or .local.
func isLANHost(host string) bool {
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast()
	}
	h := strings.ToLower(host)
	return !strings.Contains(h, ".") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".home.arpa")
}

// ReviewDescription says what an API description tells the owner beyond its reads: how many operations change things (which no read can
// call), and a server named on another host (reads go only to the address saved, never to it).
func ReviewDescription(d Description) []Finding {
	var out []Finding
	if d.Changing > 0 {
		out = append(out, Finding{LevelNote, "The description also lists operations that change things (POST, PUT, PATCH or DELETE). Only GET reads can be saved here, so nothing will call them."})
	}
	if d.OtherServer != "" {
		out = append(out, Finding{LevelWarn, "The description names another server, " + d.OtherServer + ". Reads go only to the address you saved, never to a server a description names."})
	}
	return out
}
