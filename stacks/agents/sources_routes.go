package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"llm-proxy-stacks/agents/certpin"
	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The HTTP sources module, its routes and its vault purpose (plan sources-and-panels). Every write and the test are step-up routes (owner
// decision P7): a saved source is a request the model can make without asking.
const (
	SourcesModuleID = "http_sources"
	// RouteSources lists (GET), adds (POST), changes (PUT, the name in the body) and removes (DELETE, the name in the query) a source.
	RouteSources = "/admin/api/sources"
	// RouteSourcesTest makes one read of a source once and shows what it answered, so the owner can pick its values: a saved source named in
	// the body, or the entry as typed when the body holds an address; "read" names the read (the first when empty).
	RouteSourcesTest = "/admin/api/sources/test"
	// RouteSourcesDiscover looks for a source's API description and lists the reads it offers (ADR-0099); it saves nothing. Like the test
	// route it may use the sealed sign-in, so it is step-up.
	RouteSourcesDiscover = "/admin/api/sources/discover"
	sourcesVaultPurpose  = "sources"
	// maxSample bounds the answer the test route shows as text.
	maxSample = 8 * 1024
	// maxTree bounds the answer the test route hands the form to pick values from; a larger one is shown only as text. It is the read's own
	// cap: only the owner's screen reads it, and the screen draws it folded.
	maxTree = 1 << 20
)

// ProposeSourceTool is the tool the model drafts a source with; the chat shows the draft on a card whose button opens the form, filled in.
// SourceCardKind is the kind of that card.
const (
	ProposeSourceTool = stacksdk.ProposeSourceTool // the SDK holds the name: the core's next steps name it too
	SourceCardKind    = "source_draft"
)

var errSourcesOff = stacksdk.Errorf(stacksdk.CodeUnavailable, "HTTP sources are switched off: switch them on under Stacks")

// sourceBody is what a route reads: an entry, and the sign-in value in the clear, which is sealed at once and never kept or returned.
type sourceBody struct {
	Name       string `json:"name"`
	About      string `json:"about"`
	URL        string `json:"url"`
	Enabled    *bool  `json:"enabled"`
	AuthKind   string `json:"auth_kind"`
	AuthHeader string `json:"auth_header"`
	// TokenPath and TokenScheme belong to the exchange sign-in (ADR-0146): where the key is traded for a token, and the word before the key.
	TokenPath   string  `json:"token_path"`
	TokenScheme string  `json:"token_scheme"`
	Secret      *string `json:"secret"`
	// SignIn is the steps of a steps sign-in (ADR-0149); Secrets are its secrets as typed, by name, sealed together. Leaving them out keeps the
	// stored ones; typing one means typing them all, since the stored ones are never opened to be merged.
	SignIn  *sources.SignIn   `json:"sign_in"`
	Secrets map[string]string `json:"secrets"`
	// Every is the least time in seconds between two requests for one read (0: the reader's own 30 s); PanelsOnly keeps the source off the chat.
	Every      int  `json:"every"`
	PanelsOnly bool `json:"panels_only"`
	// Category is the heading the screen lists the source under (sources.Categories); empty is Other.
	Category string `json:"category"`
	// CertPEM is the one certificate an https service must present; empty trusts what the system trusts.
	CertPEM string         `json:"cert_pem"`
	Reads   []sources.Read `json:"reads"`
	// Read names the read the test route makes.
	Read string `json:"read"`
	// SpecPath is where the discover route looks for the description; empty tries the usual places.
	SpecPath string `json:"spec_path"`
}

func (b sourceBody) entryOf() sources.Source {
	enabled := true
	if b.Enabled != nil {
		enabled = *b.Enabled
	}
	return sources.Source{
		Name: b.Name, About: b.About, URL: b.URL, Enabled: enabled,
		Auth:    mcpclient.Auth{Kind: mcpclient.AuthKind(b.AuthKind), Header: b.AuthHeader, TokenPath: b.TokenPath, Scheme: b.TokenScheme},
		SignIn:  b.SignIn,
		CertPEM: b.CertPEM,
		Reads:   b.Reads,
		Every:   b.Every, PanelsOnly: b.PanelsOnly, Category: b.Category,
	}.Normalize()
}

// sourceView is one source as the screen shows it: never the sign-in value.
type sourceView struct {
	Name       string             `json:"name"`
	About      string             `json:"about,omitempty"`
	URL        string             `json:"url"`
	Host       string             `json:"host"`
	Enabled    bool               `json:"enabled"`
	AuthKind   mcpclient.AuthKind `json:"auth_kind"`
	AuthHeader string             `json:"auth_header,omitempty"`
	TokenPath  string             `json:"token_path,omitempty"`
	Scheme     string             `json:"token_scheme,omitempty"`
	HasSecret  bool               `json:"has_secret"`
	// SignIn is the steps of a steps sign-in (no secret in them), and SecretHosts the hosts each secret is sent to, for the form to say.
	SignIn      *sources.SignIn     `json:"sign_in,omitempty"`
	SecretHosts map[string][]string `json:"secret_hosts,omitempty"`
	Every       int                 `json:"every,omitempty"`
	PanelsOnly  bool                `json:"panels_only,omitempty"`
	Category    string              `json:"category,omitempty"`
	// KeyEndsSoon is set when the service cut the last token short: the key ends within a day and a new one is needed.
	KeyEndsSoon bool `json:"key_ends_soon,omitempty"`
	// CertPEM and Certificate are the certificate the source trusts, when it trusts one: the PEM is public, and Certificate says who it names,
	// until when, and its fingerprint.
	CertPEM     string               `json:"cert_pem,omitempty"`
	Certificate *certpin.Certificate `json:"certificate,omitempty"`
	Reads       []sources.Read       `json:"reads"`
	Tool        string               `json:"tool"`
	// Findings is the trust check's reading of the entry, in fixed words.
	Findings []sources.Finding `json:"findings,omitempty"`
	// Moved names the reads that answered before and now get a 404: the screen offers to find them again in the service's API description.
	Moved []string `json:"moved,omitempty"`
	// Templates are the usual panels this source can have now (templates.go): each is a panel ready to save through the panels route.
	Templates []templateOffer `json:"templates,omitempty"`
}

func viewOfSource(s sources.Source, now time.Time) sourceView {
	kind := s.Auth.Kind
	if kind == "" {
		kind = mcpclient.AuthNone
	}
	v := sourceView{
		Name: s.Name, About: s.About, URL: s.URL, Host: s.Host(), Enabled: s.Enabled, AuthKind: kind, AuthHeader: s.Auth.Header,
		TokenPath: s.Auth.TokenPath, Scheme: s.Auth.Scheme, Every: s.Every, PanelsOnly: s.PanelsOnly, Category: s.Category,
		HasSecret: s.Auth.Sealed != "", Reads: append([]sources.Read{}, s.Reads...), Tool: sources.ToolName(s.Name), Findings: sources.Review(s), CertPEM: s.CertPEM,
	}
	if c, ok := s.Trusted(now); ok {
		v.Certificate = &c
	}
	if s.SignIn != nil {
		v.SignIn, v.SecretHosts = s.SignIn, s.SignIn.SecretHosts()
	}
	return v
}

// typedSecret is the value a save or a test seals: the one typed, or for a steps sign-in its typed secrets as one JSON object. nil keeps the
// stored value. Every secret the steps name must be typed, and no other.
func typedSecret(b sourceBody) (*string, string) {
	if b.AuthKind != string(mcpclient.AuthSteps) || b.Secrets == nil {
		return b.Secret, ""
	}
	if b.SignIn == nil || len(b.Secrets) != len(b.SignIn.Secrets) {
		return nil, "type every secret of the sign-in"
	}
	for _, name := range b.SignIn.Secrets {
		if strings.TrimSpace(b.Secrets[name]) == "" {
			return nil, "type every secret of the sign-in: " + name + " is empty"
		}
	}
	raw, err := json.Marshal(b.Secrets)
	if err != nil {
		return nil, "the secrets could not be written"
	}
	text := string(raw)
	return &text, ""
}

// untrustedView is what a screen needs when a read failed on the service's certificate: the certificate presented, and whether the source already
// trusted another (the service's certificate changed).
type untrustedView struct {
	Certificate certpin.Certificate `json:"certificate"`
	Changed     bool                `json:"changed,omitempty"`
}

// untrustedOf is the view of a failure that is an untrusted certificate, or nil for any other failure.
func untrustedOf(err error) *untrustedView {
	var u *certpin.UntrustedError
	if !errors.As(err, &u) {
		return nil
	}
	return &untrustedView{Certificate: u.Cert, Changed: u.Changed}
}

// testAnswer is what the test route says: whether the read worked, a warning when it answered without any of the values asked of it, the
// values it picked, and the answer to pick more from (Answer when it is small enough to draw as a tree, Sample as text).
type testAnswer struct {
	OK      bool   `json:"ok"`
	Read    string `json:"read,omitempty"`
	Problem string `json:"problem,omitempty"`
	// Asked is the path the read asked, with its date places filled; Size is the answer's size in bytes.
	Asked string `json:"asked,omitempty"`
	Size  int    `json:"size,omitempty"`
	// Untrusted is set when the problem is the service's certificate: the owner can trust the one presented and test again.
	Untrusted *untrustedView  `json:"untrusted,omitempty"`
	Warning   string          `json:"warning,omitempty"`
	Values    []sources.Value `json:"values,omitempty"`
	Answer    any             `json:"answer,omitempty"`
	Sample    string          `json:"sample,omitempty"`
	// Findings is the trust check's reading of the entry tested, in fixed words.
	Findings []sources.Finding `json:"findings,omitempty"`
	// Steps is each sign-in step's outcome, for a source that signs in with steps.
	Steps []sources.StepOutcome `json:"steps,omitempty"`
}

// warnAllMissing is the test route's warning for a read that answered without any of its values.
const warnAllMissing = "it answered, but none of the values is in the answer: check the read's path, or pick the values from the answer below"

// dryWarning words, for the owner who is testing a read, the fields that came back empty while the rest had values.
func dryWarning(dry []sources.Field) string {
	parts := make([]string, 0, len(dry))
	for _, f := range dry {
		parts = append(parts, f.Label+" ("+f.Path+")")
	}
	return "it answered, but " + strings.Join(parts, ", ") + " is empty in every item while the other values are there: the service may need a user or another parameter in the path"
}

type sourceRoute func(context.Context, *toolsState, stacksdk.Request) stacksdk.Response

// handleSources answers the sources routes; found is false for any other request.
func (s *Stack) handleSources(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	var fn sourceRoute
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RouteSources:
		fn = s.sourcesList
	case http.MethodPost + " " + RouteSources:
		fn = s.sourcesAdd
	case http.MethodPut + " " + RouteSources:
		fn = s.sourcesChange
	case http.MethodDelete + " " + RouteSources:
		fn = s.sourcesRemove
	case http.MethodPost + " " + RouteSourcesDiscover:
		fn = s.sourcesDiscover
	case http.MethodPost + " " + RouteSourcesTest:
		fn = s.sourcesTest
	default:
		return stacksdk.Response{}, false
	}
	t := s.toolsNow()
	if t == nil {
		return failure(http.StatusServiceUnavailable, "the agents stack is not running"), true
	}
	return fn(ctx, t, req), true
}

func (s *Stack) sourcesList(ctx context.Context, t *toolsState, _ stacksdk.Request) stacksdk.Response {
	set := s.w.settings(ctx)
	views := make([]sourceView, 0, len(set.Sources))
	for _, src := range set.Sources {
		v := viewOfSource(src, s.now())
		v.Templates = slices.DeleteFunc(offersFor(src), func(o templateOffer) bool {
			// A panel with the id the template would get is already saved: offering it again would only be refused.
			return slices.ContainsFunc(set.Panels, func(p panels.Panel) bool { return p.ID == o.Panel.Normalize().ID })
		})
		if t != nil {
			v.KeyEndsSoon = t.reader.KeyEndsSoon(src)
			for _, st := range t.reader.States(src) {
				if st.State == sources.StateMoved {
					v.Moved = append(v.Moved, st.Name)
				}
			}
		}
		views = append(views, v)
	}
	return ok(map[string]any{"enabled": !set.SourcesOff, "sources": views, "presets": presetViews()})
}

func decodeSource(req stacksdk.Request) (sourceBody, string) {
	var b sourceBody
	if len(req.Body) > maxBody {
		return b, "the request is too large"
	}
	if err := json.Unmarshal(req.Body, &b); err != nil {
		return b, "the request must be a JSON object"
	}
	return b, ""
}

func sourceMessage(err error) string {
	return strings.TrimPrefix(err.Error(), sources.ErrInvalid.Error()+": ")
}

func (s *Stack) sourcesAdd(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	b, msg := decodeSource(req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src := b.entryOf()
	if err := src.Validate(); err != nil {
		return failure(http.StatusBadRequest, sourceMessage(err))
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	list := s.w.settings(ctx).Sources
	switch {
	case slices.ContainsFunc(list, func(o sources.Source) bool { return o.Name == src.Name }):
		return failure(http.StatusConflict, "a source with that name is already listed")
	case len(list) >= sources.MaxSources:
		return failure(http.StatusBadRequest, "at most 32 sources can be listed")
	}
	typed, msg := typedSecret(b)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	sealed, msg := s.sealFor(ctx, sourcesVaultPurpose, src.Auth, typed)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src.Auth.Sealed = sealed
	if err := s.saveSources(ctx, t, append(slices.Clone(list), src)); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the source")
	}
	resp := ok(viewOfSource(src, s.now()))
	resp.Status = http.StatusCreated
	return resp
}

func (s *Stack) sourcesChange(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	b, msg := decodeSource(req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src := b.entryOf()
	if err := src.Validate(); err != nil {
		return failure(http.StatusBadRequest, sourceMessage(err))
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	list := s.w.settings(ctx).Sources
	at := slices.IndexFunc(list, func(o sources.Source) bool { return o.Name == src.Name })
	if at < 0 {
		return failure(http.StatusNotFound, "no source with that name")
	}
	typed, msg := typedSecret(b)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	sealed, msg := s.keptOrNewSecret(ctx, list[at], src, typed)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src.Auth.Sealed = sealed
	list = slices.Clone(list)
	list[at] = src
	if err := s.saveSources(ctx, t, list); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the source")
	}
	return ok(viewOfSource(src, s.now()))
}

// keptOrNewSecret is the sealed value a changed source keeps: a new one typed, none for a sign-in that needs none, or the stored one, which
// goes only to the host and the way of signing in it was given for.
func (s *Stack) keptOrNewSecret(ctx context.Context, old, next sources.Source, typed *string) (string, string) {
	switch {
	case typed != nil:
		return s.sealFor(ctx, sourcesVaultPurpose, next.Auth, typed)
	case !next.Auth.NeedsSecret():
		return "", ""
	case old.Auth.Kind != next.Auth.Kind || old.Auth.Header != next.Auth.Header || old.Auth.TokenPath != next.Auth.TokenPath ||
		old.Auth.Scheme != next.Auth.Scheme || !sameHost(old.URL, next.URL) || sources.SecretsMoved(old.SignIn, next.SignIn) ||
		!slices.Equal(secretNames(old.SignIn), secretNames(next.SignIn)):
		return "", "the address or the sign-in changed, so enter the sign-in value again: a stored value is never sent to another address"
	}
	return old.Auth.Sealed, ""
}

// secretNames are the names of a sign-in's secrets; nil without steps.
func secretNames(si *sources.SignIn) []string {
	if si == nil {
		return nil
	}
	return si.Secrets
}

func (s *Stack) sourcesRemove(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	name := query.Get("name")
	if err != nil || name == "" {
		return failure(http.StatusBadRequest, "the name of the source to remove is required")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	list := s.w.settings(ctx).Sources
	at := slices.IndexFunc(list, func(o sources.Source) bool { return o.Name == name })
	if at < 0 {
		return failure(http.StatusNotFound, "no source with that name")
	}
	if err := s.saveSources(ctx, t, slices.Delete(slices.Clone(list), at, at+1)); err != nil {
		return failure(http.StatusInternalServerError, "failed to remove the source")
	}
	return stacksdk.Response{Status: http.StatusNoContent}
}

// sourcesTest reads a source once, never from what is kept. A typed entry's sign-in value is sealed in memory for the one read and forgotten.
func (s *Stack) sourcesTest(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	b, msg := decodeSource(req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src, code, msg := s.sourceToTest(ctx, b)
	if msg != "" {
		return failure(code, msg)
	}
	rd, found := src.ReadNamed(b.Read)
	if !found && b.Read == "" && len(src.Reads) > 0 {
		rd, found = src.Reads[0], true
	}
	if !found {
		return failure(http.StatusNotFound, "the source has no read by that name")
	}
	asked := t.reader.Asked(rd)
	var steps []sources.StepOutcome
	if src.Auth.Kind == mcpclient.AuthSteps {
		// The steps run first, one by one, so the form shows which one failed and what each found before any read is made.
		steps = t.reader.TrySignIn(ctx, src)
		if at := slices.IndexFunc(steps, func(o sources.StepOutcome) bool { return !o.OK }); at >= 0 {
			return ok(testAnswer{Read: rd.Name, Problem: steps[at].Error, Steps: steps})
		}
	}
	reading, err := t.reader.Fetch(ctx, src, rd)
	if err != nil {
		return ok(testAnswer{Read: rd.Name, Asked: asked, Problem: err.Error(), Untrusted: untrustedOf(err), Steps: steps})
	}
	size := sizeOf(reading.Body)
	out := testAnswer{OK: true, Read: rd.Name, Asked: asked, Size: size, Values: reading.Values, Sample: sample(reading.Body), Answer: tree(reading.Body, size), Findings: sources.Review(src), Steps: steps}
	if reading.AllMissing() {
		out.Warning = warnAllMissing
	} else if dry := reading.Dry(rd); len(dry) > 0 {
		out.Warning = dryWarning(dry)
	}
	return ok(out)
}

// discoverAnswer is the discover route's answer: what was found, or the problem in fixed words.
type discoverAnswer struct {
	OK      bool                 `json:"ok"`
	Problem string               `json:"problem,omitempty"`
	Found   *sources.Description `json:"found,omitempty"`
	// Untrusted is set when the problem is the service's certificate (see testAnswer).
	Untrusted *untrustedView `json:"untrusted,omitempty"`
}

// sourcesDiscover looks for the API description of a saved source, or of the entry as typed (which needs no read yet).
func (s *Stack) sourcesDiscover(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	b, msg := decodeSource(req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src, code, msg := s.sourceToReach(ctx, b, sources.Source.ValidateService)
	if msg != "" {
		return failure(code, msg)
	}
	d, err := t.reader.Discover(ctx, src, b.SpecPath)
	if err != nil {
		return ok(discoverAnswer{Problem: sourceMessage(err), Untrusted: untrustedOf(err)})
	}
	return ok(discoverAnswer{OK: true, Found: &d})
}

// sourceToTest is the saved source named in b when b has no address, else b's typed entry checked and with its sign-in sealed in memory.
// On failure it gives the status and the message.
func (s *Stack) sourceToTest(ctx context.Context, b sourceBody) (sources.Source, int, string) {
	return s.sourceToReach(ctx, b, sources.Source.Validate)
}

// sourceToReach is sourceToTest with the check a typed entry must pass.
func (s *Stack) sourceToReach(ctx context.Context, b sourceBody, check func(sources.Source) error) (sources.Source, int, string) {
	if b.URL == "" {
		list := s.w.settings(ctx).Sources
		at := slices.IndexFunc(list, func(o sources.Source) bool { return o.Name == b.Name })
		if at < 0 {
			return sources.Source{}, http.StatusNotFound, "no source with that name"
		}
		return list[at], 0, ""
	}
	if b.Name == "" {
		b.Name = "test"
	}
	src := b.entryOf()
	if err := check(src); err != nil {
		return sources.Source{}, http.StatusBadRequest, sourceMessage(err)
	}
	typed, msg := typedSecret(b)
	if msg != "" {
		return sources.Source{}, http.StatusBadRequest, msg
	}
	sealed, msg := s.testSecret(ctx, src, typed)
	if msg != "" {
		return sources.Source{}, http.StatusBadRequest, msg
	}
	src.Auth.Sealed = sealed
	return src, 0, ""
}

// tree is the decoded answer when it is JSON and small enough for the form to draw and pick from, else nil.
func tree(body any, size int) any {
	if _, isText := body.(string); isText || size == 0 || size > maxTree {
		return nil
	}
	return body
}

// sizeOf is the size in bytes of an answer as JSON (or as text), zero when it cannot be written.
func sizeOf(body any) int {
	if text, isText := body.(string); isText {
		return len(text)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return 0
	}
	return len(b)
}

// testSecret is the sealed value a typed entry is tested with: the one typed, or, for an edit of a saved source with the box left empty, the
// stored one under the same rule as a save (same host, same sign-in).
func (s *Stack) testSecret(ctx context.Context, src sources.Source, typed *string) (string, string) {
	if typed == nil {
		list := s.w.settings(ctx).Sources
		if at := slices.IndexFunc(list, func(o sources.Source) bool { return o.Name == src.Name }); at >= 0 {
			return s.keptOrNewSecret(ctx, list[at], src, nil)
		}
	}
	return s.sealFor(ctx, sourcesVaultPurpose, src.Auth, typed)
}

// sample is the answer as indented JSON (or its text), cut for the screen.
func sample(body any) string {
	text, isText := body.(string)
	if !isText {
		b, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			return ""
		}
		text = string(b)
	}
	if len(text) > maxSample {
		return stacksdk.CleanText(text, maxSample) + "\n…"
	}
	return text
}

// saveSources writes the list and forgets what was read from sources no longer listed.
// saveSources saves the owner's change of the list and notes it in the change ledger.
func (s *Stack) saveSources(ctx context.Context, t *toolsState, list []sources.Source) error {
	before := s.w.settings(ctx).Sources
	if err := s.persistSources(ctx, t, list); err != nil {
		return err
	}
	s.recordSources(before, list)
	return nil
}

// persistSources writes the list and forgets what the reader kept for sources that are gone; an undo uses it directly, since it ends the
// ledger entry it reverses instead of adding one.
func (s *Stack) persistSources(ctx context.Context, t *toolsState, list []sources.Source) error {
	doc, err := json.Marshal(map[string][]sources.Source{"http_sources": list})
	if err != nil {
		return err
	}
	if err := s.w.config.Save(ctx, doc); err != nil {
		return err
	}
	t.reader.Forget(list)
	return nil
}

// proposeSourceDescription tells the model what a source is and that it never holds the key.
const proposeSourceDescription = "Draft an HTTP source for the owner to set up: a service with one base address and named reads, each a GET path under it and optionally the values to pick out of its JSON answer " +
	"(paths: keys joined by dots, [n] for a position, [*] for every item). Never put a key or token anywhere: the owner types it in the form. " +
	"To add a read to a saved source, give its name, address and only the new reads. " +
	"For a list, pick only the values the answer needs (list[*].field, and a total if any); a time or size number gets the unit the service sends (ticks, ms, s, min, h, d, B, KB…TB), never your conversion. The owner tests and saves the card; this tool saves and reads nothing. " +
	"Not for weather: it is built in (the weather tool); never look the place up. " +
	"Draft when the owner asks for a source or a read, or no saved read can answer. " + stacksdk.DraftFixRule

// sourceFull is propose_source's answer when the reads it adds would take a saved source past its bound.
const sourceFull = "the saved source %q would have more than %d reads with these: the owner removes a read in the form first, or the draft replaces a read of the same name"

// proposeSourceSchema is the tool's argument schema: a source as the form holds it, with no sign-in value.
const proposeSourceSchema = `{"type":"object","required":["name","url","reads"],"properties":{"name":{"type":"string","description":"lower-case letters, digits and hyphens, such as jellyfin"},"about":{"type":"string","description":"one line saying what it answers"},"url":{"type":"string","description":"the base address, such as http://192.168.50.10:8096, with no path to a read and no query"},"auth_kind":{"type":"string","enum":["none","bearer","basic","header","query"]},"auth_header":{"type":"string","description":"the header's name when auth_kind is header, such as Authorization, or the query parameter's name when auth_kind is query, such as X-Plex-Token (use query only when the service takes its key in the address and no header); basic signs in with a user name and password the owner types"},"reads":{"type":"array","minItems":1,"maxItems":16,"items":{"type":"object","required":["name","path"],"properties":{"name":{"type":"string"},"path":{"type":"string","description":"starts with /, such as /Items/Counts"},"method":{"type":"string","enum":["GET","POST"],"description":"GET unless the service takes its question only in a body (GraphQL, a search); then POST with a body"},"body":{"type":"string","description":"the fixed JSON body of a POST read, such as {\"query\":\"{ series { title } }\"}; never a key"},"about":{"type":"string"},"fields":{"type":"array","items":{"type":"object","required":["label","path"],"properties":{"label":{"type":"string"},"path":{"type":"string"},"unit":{"type":"string","description":"what the service sends the number in: ticks, ms, s, min, h, d for a time; B, KB, MB, GB, TB for a size"}}}}}}}}}`

func proposeSourceTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposeSourceTool, Title: "Propose an HTTP source", Source: "sources",
		Description: proposeSourceDescription, Schema: json.RawMessage(proposeSourceSchema),
	}
}

// sourceDraft is what a source draft card carries: the entry (never a sign-in value), its host in full for the owner to check, and whether
// it changes a saved source of the same name.
type sourceDraft struct {
	sourceView
	Changes bool `json:"changes,omitempty"`
}

// proposeSource checks a drafted source and hands it to the chat as a card. A secret in the arguments is dropped, never kept or shown: the
// key is typed by the owner in the form (ADR-0098). Nothing is read: the owner tests the draft before saving it.
func (s *Stack) proposeSource(set settings, args json.RawMessage) stacksdk.ToolResult {
	var b sourceBody
	if err := json.Unmarshal(args, &b); err != nil {
		return stacksdk.ToolResult{IsError: true, Text: "the arguments must be a source: a name, a base address and its reads"}
	}
	// A draft is the model's, and a prompt-injected answer could plant a certificate in it: the draft never carries one of its own. A change to a saved
	// source keeps that source's certificate (WithDraft), and the owner trusts a new one only by pressing the button.
	b.Secret, b.Enabled, b.CertPEM = nil, nil, ""
	// A key traded for a token is set up from a known service or by the owner in the form, never drafted: the draft would name where the key goes.
	if b.AuthKind == string(mcpclient.AuthExchange) {
		return stacksdk.ToolResult{IsError: true, Text: "a source whose key is traded for a token is added by the owner from Add a known service under Agents, Tools; it is not drafted"}
	}
	// Sign-in steps name where a password is sent: the owner writes them or picks a cloud service, and the model never drafts them (ADR-0149).
	if b.AuthKind == string(mcpclient.AuthSteps) || b.SignIn != nil {
		return stacksdk.ToolResult{IsError: true, Text: "a source that signs in with steps is added by the owner from Cloud services under Sources; it is not drafted"}
	}
	b.TokenPath, b.TokenScheme, b.Secrets = "", "", nil
	src := b.entryOf()
	saved := slices.IndexFunc(set.Sources, func(o sources.Source) bool { return o.Name == src.Name })
	changes, merged := saved >= 0, false
	if changes {
		src, merged = set.Sources[saved].WithDraft(src)
	}
	if merged && len(src.Reads) > sources.MaxReads {
		return stacksdk.ToolResult{IsError: true, Text: fmt.Sprintf(sourceFull, src.Name, sources.MaxReads)}
	}
	if err := src.Validate(); err != nil {
		return stacksdk.ToolResult{IsError: true, Text: sourceMessage(err)}
	}
	view := viewOfSource(src, s.now())
	view.HasSecret = false
	data, err := json.Marshal(sourceDraft{sourceView: view, Changes: changes})
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: "the draft could not be written"}
	}
	text := "The source " + strconv.Quote(src.Name) + " at " + src.Host() + " is checked and shown to the owner on a card. It is not saved and was not read: the owner opens it, types the key if it needs one, tests it and saves it."
	switch {
	case merged:
		text += " It changes the saved source of that name: it adds these reads to it and keeps its other reads and its sign-in."
	case changes:
		text += " It replaces the saved source of that name at a new address: its other reads and its sign-in are not kept, and the owner types the key again."
	}
	return stacksdk.ToolResult{Text: text, Card: stacksdk.ToolCard{Kind: SourceCardKind, Data: data}}
}
