package nmap

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"llm-proxy/internal/core/netaudit"
)

// Some rules in nmap's probe file give a version that is written into the rule, not read from the reply (Samba is "4.6.2" for any
// server that answers a certain way). The XML does not say which it was, so the file is read to know them: a product and version
// that only rules whose pattern does not contain that version can produce.

const (
	probeFile        = "nmap-service-probes"
	maxProbeLine     = 64 << 10
	matchDirective   = "match "
	softDirective    = "softmatch "
	templateVariable = "$"
)

// fixedVersions reads the probe file and returns the product and version pairs no rule reads from the reply. A file that cannot
// be read gives none, so nothing is marked.
func fixedVersions(dataDir string) map[string]bool {
	f, err := os.Open(filepath.Join(dataDir, probeFile))
	if err != nil {
		return nil
	}
	defer f.Close()
	fixed, read := map[string]bool{}, map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 4<<10), maxProbeLine)
	for sc.Scan() {
		product, version, fromReply, ok := literalRule(sc.Text())
		switch key := versionKey(product, version); {
		case !ok:
		case fromReply:
			read[key] = true
		default:
			fixed[key] = true
		}
	}
	for key := range read {
		delete(fixed, key)
	}
	return fixed
}

func versionKey(product, version string) string { return product + "\x00" + version }

// literalRule reads one match line that names a product and a version with no variable in either. fromReply is true when the
// version is part of the pattern, so the reply showed it.
func literalRule(line string) (product, version string, fromReply, ok bool) {
	rest, found := strings.CutPrefix(line, matchDirective)
	if !found {
		if rest, found = strings.CutPrefix(line, softDirective); !found {
			return "", "", false, false
		}
	}
	_, rest, found = strings.Cut(rest, " m")
	if !found {
		return "", "", false, false
	}
	pattern, rest, found := delimited(rest)
	if !found {
		return "", "", false, false
	}
	product, version = field(rest, " p"), field(rest, " v")
	if product == "" || version == "" || strings.Contains(product+version, templateVariable) {
		return "", "", false, false
	}
	return product, version, strings.Contains(strings.ReplaceAll(pattern, `\`, ""), version), true
}

// delimited reads "|text|" where the first character is the delimiter.
func delimited(s string) (text, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	return strings.Cut(s[1:], s[:1])
}

func field(rest, name string) string {
	_, after, found := strings.Cut(rest, name)
	if !found {
		return ""
	}
	text, _, ok := delimited(after)
	if !ok {
		return ""
	}
	return text
}

// markFixedVersions marks each port whose product and version only a fixed rule can produce.
func markFixedVersions(hosts []netaudit.Host, dataDir string) []netaudit.Host {
	fixed := fixedVersions(dataDir)
	for h := range hosts {
		for p := range hosts[h].Ports {
			port := &hosts[h].Ports[p]
			port.VersionUnconfirmed = fixed[versionKey(port.Product, port.Version)]
		}
	}
	return hosts
}
