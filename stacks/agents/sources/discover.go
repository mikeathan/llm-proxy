package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"llm-proxy-stacks/agents/certpin"
)

// Finding a service's reads from its API description (ADR-0099). The owner presses "Find reads" on the source form; the stack fetches the
// service's OpenAPI (or Swagger) description, in JSON or YAML, through the guard with the source's own sign-in, and lists the GET operations
// that need no value, for the owner to pick into the form. Nothing is saved and the model never sees it.
const (
	// MaxCandidates bounds the reads a description offers; the rest are counted.
	MaxCandidates = 300
	// maxSpecBytes bounds one description (a large service's runs to a few megabytes).
	maxSpecBytes = 8 << 20
	// specTimeout bounds the whole search for a description, every try included; specTryTimeout bounds one try, so one place that hangs does
	// not use up the search. With the probe's own bound (probe.go) a whole search ends within about 40 seconds.
	specTimeout = 20 * time.Second
	// maxSpecHead is how much of an answer is looked at to tell a YAML description.
	maxSpecHead = 1024
	// maxYAMLBytes bounds a YAML description, below maxSpecBytes: decoding YAML builds a whole node tree first (BenchmarkParseSpec_YAML).
	maxYAMLBytes = 2 << 20
)

// specTryTimeout bounds one try of a description place (see specTimeout). A variable for the tests.
var specTryTimeout = 8 * time.Second

// SpecPaths are the usual places of a description, tried in order when the owner names none: the JSON ones first, then the two usual YAML
// ones (O1, accepted by the owner 2026-12-03). Which one a given service uses is not checked here; the owner can type the path.
var SpecPaths = []string{"/openapi.json", "/swagger.json", "/api-docs/openapi.json", "/api/openapi.json", "/v3/api-docs", "/swagger/v1/swagger.json", "/openapi.yaml", "/swagger.yaml"}

var (
	// ErrNoSpec is no description where it was looked for.
	ErrNoSpec = errors.New("no API description was found there: type its path if you know it, or add reads by hand")
	// ErrSpecTooLarge is a description over the bound (8 MB in JSON, 2 MB in YAML).
	ErrSpecTooLarge = errors.New("the API description is too large to read (8 MB in JSON, 2 MB in YAML)")
)

// Candidate is one read a description offers: the path under the base address, a name the form can save, and what it answers.
type Candidate struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
}

// Description is what was found: where, the service's own title and version, the reads offered, how many operations need a value (a {part}
// in the path or a required query) and how many more there were than the bound.
type Description struct {
	SpecPath   string      `json:"spec_path"`
	Title      string      `json:"title,omitempty"`
	Version    string      `json:"version,omitempty"`
	Reads      []Candidate `json:"reads"`
	NeedValues int         `json:"need_values,omitempty"`
	More       int         `json:"more,omitempty"`
	// Changing counts the operations that are not GET (nothing here can call them); OtherServer is the host of a server the description names
	// that is not the saved one. Findings is the trust check's reading of both (ADR-0110).
	Changing    int       `json:"changing,omitempty"`
	OtherServer string    `json:"other_server,omitempty"`
	Findings    []Finding `json:"findings,omitempty"`
	// Probed says no description was found and Reads are the well-known device paths that answered JSON (probe.go); Locked are those that
	// refused for want of a sign-in, and Partial says the probe's time limit ended it before every path was asked.
	Probed  bool        `json:"probed,omitempty"`
	Locked  []Candidate `json:"locked,omitempty"`
	Partial bool        `json:"partial,omitempty"`
}

// spec holds only what is used of a description, so a large one is not kept whole in memory. Every field carries a yaml tag as well:
// yaml.v3 does not read json tags, and without one it would look for "basepath", not "basePath".
type spec struct {
	OpenAPI string `json:"openapi" yaml:"openapi"`
	Swagger string `json:"swagger" yaml:"swagger"`
	Info    struct {
		Title   string `json:"title" yaml:"title"`
		Version string `json:"version" yaml:"version"`
	} `json:"info" yaml:"info"`
	Servers []struct {
		URL string `json:"url" yaml:"url"`
	} `json:"servers" yaml:"servers"`
	BasePath string              `json:"basePath" yaml:"basePath"`
	Paths    map[string]pathItem `json:"paths" yaml:"paths"`
}

type pathItem struct {
	Get    *op `json:"get" yaml:"get"`
	Post   *op `json:"post" yaml:"post"`
	Put    *op `json:"put" yaml:"put"`
	Patch  *op `json:"patch" yaml:"patch"`
	Delete *op `json:"delete" yaml:"delete"`
}

// changes counts the operations of a path that change something.
func (p pathItem) changes() int {
	n := 0
	for _, o := range []*op{p.Post, p.Put, p.Patch, p.Delete} {
		if o != nil {
			n++
		}
	}
	return n
}

type op struct {
	Summary     string `json:"summary" yaml:"summary"`
	OperationID string `json:"operationId" yaml:"operationId"`
	Parameters  []struct {
		In       string `json:"in" yaml:"in"`
		Required bool   `json:"required" yaml:"required"`
	} `json:"parameters" yaml:"parameters"`
}

func (o *op) needsValue() bool {
	for _, p := range o.Parameters {
		if p.Required && p.In == "query" {
			return true
		}
	}
	return false
}

// ParseSpec reads a description and lists its reads under base. Every offered path passes the same check a saved read does (joinPath), so a
// server named in the description can never move a read to another host.
func ParseSpec(raw []byte, base *url.URL) (Description, error) {
	sp, err := decodeSpec(raw)
	if err != nil {
		return Description{}, err
	}
	d := Description{Title: clean(sp.Info.Title, 120), Version: clean(sp.Info.Version, 40), Reads: []Candidate{}}
	prefix := specPrefix(sp, base)
	paths := make([]string, 0, len(sp.Paths))
	for p := range sp.Paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	taken := map[string]bool{}
	for _, item := range sp.Paths {
		d.Changing += item.changes()
	}
	d.OtherServer = otherServer(sp, base)
	for _, p := range paths {
		get := sp.Paths[p].Get
		switch {
		case get == nil:
			continue
		case strings.Contains(p, "{") || get.needsValue():
			d.NeedValues++
			continue
		}
		full := prefix + p
		if _, err := joinPath(base, full); err != nil {
			continue
		}
		if len(d.Reads) == MaxCandidates {
			d.More++
			continue
		}
		d.Reads = append(d.Reads, Candidate{Path: full, Name: readName(full, taken), About: about(get)})
	}
	sort.SliceStable(d.Reads, func(i, j int) bool { return d.Reads[i].Path < d.Reads[j].Path })
	d.Findings = ReviewDescription(d)
	return d, nil
}

// decodeSpec reads an OpenAPI 3 or Swagger 2 description, in JSON first and then, when it looks like one, in YAML under its own bound.
func decodeSpec(raw []byte) (spec, error) {
	var sp spec
	if err := json.Unmarshal(raw, &sp); err != nil {
		if !looksLikeYAMLSpec(raw) {
			return spec{}, ErrNoSpec
		}
		if len(raw) > maxYAMLBytes {
			return spec{}, ErrSpecTooLarge
		}
		sp = spec{}
		if yaml.Unmarshal(raw, &sp) != nil {
			return spec{}, ErrNoSpec
		}
	}
	if (sp.OpenAPI == "" && sp.Swagger == "") || sp.Paths == nil {
		return spec{}, ErrNoSpec
	}
	return sp, nil
}

func looksLikeYAMLSpec(raw []byte) bool {
	head := raw[:min(len(raw), maxSpecHead)]
	return bytes.Contains(head, []byte("openapi:")) || bytes.Contains(head, []byte("swagger:"))
}

// specPrefix is the path every operation sits under: the first server's (OpenAPI 3) or the base path (Swagger 2). A server on another host
// gives nothing, and a part the base address already holds is not repeated.
func specPrefix(sp spec, base *url.URL) string {
	prefix := sp.BasePath
	if len(sp.Servers) > 0 {
		prefix = serverPath(sp.Servers[0].URL, base)
	}
	if strings.ContainsAny(prefix, "{ ") || !strings.HasPrefix(prefix, "/") {
		return ""
	}
	prefix = strings.TrimRight(prefix, "/")
	if bp := strings.TrimRight(base.Path, "/"); bp != "" && strings.HasPrefix(prefix, bp) {
		prefix = strings.TrimPrefix(prefix, bp)
	}
	return prefix
}

// otherServer is the host of the first absolute server of the description that is not the saved host, or "".
func otherServer(sp spec, base *url.URL) string {
	for _, sv := range sp.Servers {
		if u, err := url.Parse(sv.URL); err == nil && u.IsAbs() && !strings.EqualFold(u.Host, base.Host) {
			return clean(u.Host, 80)
		}
	}
	return ""
}

func serverPath(raw string, base *url.URL) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.IsAbs() && !strings.EqualFold(u.Host, base.Host) {
		return ""
	}
	return u.Path
}

func about(o *op) string {
	if s := clean(o.Summary, maxAboutLen); s != "" {
		return s
	}
	return clean(o.OperationID, maxAboutLen)
}

// readName makes a saved-read name from a path: its last part, or the last two when the last is taken, then a number.
func readName(path string, taken map[string]bool) string {
	parts := strings.FieldsFunc(strings.SplitN(path, "?", 2)[0], func(r rune) bool { return r == '/' })
	last, prev := "read", ""
	if n := len(parts); n > 0 {
		last = parts[n-1]
		if n > 1 {
			prev = parts[n-2]
		}
	}
	tries := []string{nameOf(last), nameOf(prev + "-" + last)}
	for _, c := range tries {
		if !taken[c] {
			taken[c] = true
			return c
		}
	}
	for n := 2; ; n++ {
		suffix := fmt.Sprintf("-%d", n)
		c := strings.TrimRight(tries[0][:min(len(tries[0]), maxNameLen-len(suffix))], "-") + suffix
		if !taken[c] {
			taken[c] = true
			return c
		}
	}
}

// nameOf shapes text into a name the form accepts: lower-case letters, digits and hyphens, starting with a letter, at most maxNameLen.
func nameOf(text string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		name = "r-" + name
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	return strings.TrimRight(name, "-")
}

func clean(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n-1]) + "…"
	}
	return s
}

// Discover looks for the source's description: at specPath when the owner typed one, else at each of SpecPaths in turn, stopping at the
// first. Each request carries the source's sign-in and goes through the guard; a refusal of the sign-in stops the search at once. When the
// usual places hold no description, the well-known device paths are asked instead (probe.go), but only of an address on the home network
// (certpin.IsLANHost): a service on the internet, such as a cloud API with the owner's key, never gets guessed requests. A typed path is the
// owner's choice and is not followed by a probe.
func (r *Reader) Discover(ctx context.Context, s Source, specPath string) (Description, error) {
	base, err := validateBase(s.URL)
	if err != nil {
		return Description{}, err
	}
	si, err := r.headers(ctx, s)
	if err != nil {
		return Description{}, err
	}
	paths := SpecPaths
	if specPath != "" {
		paths = []string{strings.TrimSpace(specPath)}
	}
	d, err := r.findDescription(ctx, s, base, si, paths)
	if !errors.Is(err, ErrNoSpec) || specPath != "" || !certpin.IsLANHost(base.Hostname()) {
		return d, err
	}
	return r.probe(ctx, s, base, si)
}

// findDescription tries each path under one time limit and gives the first description, or ErrNoSpec.
func (r *Reader) findDescription(ctx context.Context, s Source, base *url.URL, si signIn, paths []string) (Description, error) {
	ctx, cancel := context.WithTimeout(ctx, specTimeout)
	defer cancel()
	for _, p := range paths {
		d, err := r.tryDescriptionWithin(ctx, s, base, si, p)
		switch {
		case errors.Is(err, ErrNoSpec):
			continue
		case errors.Is(err, ErrTimeout) && len(paths) > 1 && ctx.Err() == nil:
			continue // one place that hangs does not use up the search
		}
		return d, err
	}
	return Description{}, ErrNoSpec
}

// tryDescriptionWithin is one try under its own limit (specTryTimeout).
func (r *Reader) tryDescriptionWithin(ctx context.Context, s Source, base *url.URL, si signIn, path string) (Description, error) {
	ctx, cancel := context.WithTimeout(ctx, specTryTimeout)
	defer cancel()
	return r.tryDescription(ctx, s, base, si, path)
}

func (r *Reader) tryDescription(ctx context.Context, s Source, base *url.URL, si signIn, path string) (Description, error) {
	u, err := joinPath(base, path)
	if err != nil {
		return Description{}, err
	}
	raw, status, err := r.request(ctx, s, si, u.String(), maxSpecBytes)
	switch {
	case errors.Is(err, errOverLimit):
		return Description{}, ErrSpecTooLarge
	case err != nil:
		return Description{}, err
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Description{}, fmt.Errorf("%w (HTTP %d)", ErrStatus, status)
	case status < 200 || status > 299:
		return Description{}, ErrNoSpec
	}
	d, err := ParseSpec(raw, base)
	if err != nil {
		return Description{}, err
	}
	d.SpecPath = path
	return d, nil
}
