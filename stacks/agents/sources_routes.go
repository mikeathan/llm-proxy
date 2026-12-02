package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The HTTP sources module, its routes and its vault purpose (plan sources-and-panels). Every write and the test are step-up routes (owner
// decision P7): a saved source is a request the model can make without asking.
const (
	SourcesModuleID = "http_sources"
	// RouteSources lists (GET), adds (POST), changes (PUT, the name in the body) and removes (DELETE, the name in the query) a source.
	RouteSources = "/admin/api/sources"
	// RouteSourcesTest reads a source once and shows what it answered, so the owner can pick its fields: a saved one named in the body, or
	// the entry as typed when the body holds an address.
	RouteSourcesTest    = "/admin/api/sources/test"
	sourcesVaultPurpose = "sources"
	// maxSample bounds the answer the test route shows.
	maxSample = 8 * 1024
)

var errSourcesOff = stacksdk.Errorf(stacksdk.CodeUnavailable, "HTTP sources are switched off: switch them on under Stacks")

// sourceBody is what a route reads: an entry, and the sign-in value in the clear, which is sealed at once and never kept or returned.
type sourceBody struct {
	Name       string          `json:"name"`
	About      string          `json:"about"`
	URL        string          `json:"url"`
	Enabled    *bool           `json:"enabled"`
	AuthKind   string          `json:"auth_kind"`
	AuthHeader string          `json:"auth_header"`
	Secret     *string         `json:"secret"`
	Fields     []sources.Field `json:"fields"`
}

func (b sourceBody) entryOf() sources.Source {
	enabled := true
	if b.Enabled != nil {
		enabled = *b.Enabled
	}
	return sources.Source{
		Name: b.Name, About: b.About, URL: b.URL, Enabled: enabled,
		Auth:   mcpclient.Auth{Kind: mcpclient.AuthKind(b.AuthKind), Header: b.AuthHeader},
		Fields: b.Fields,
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
	HasSecret  bool               `json:"has_secret"`
	Fields     []sources.Field    `json:"fields"`
	Tool       string             `json:"tool"`
}

func viewOfSource(s sources.Source) sourceView {
	kind := s.Auth.Kind
	if kind == "" {
		kind = mcpclient.AuthNone
	}
	return sourceView{
		Name: s.Name, About: s.About, URL: s.URL, Host: s.Host(), Enabled: s.Enabled, AuthKind: kind, AuthHeader: s.Auth.Header,
		HasSecret: s.Auth.Sealed != "", Fields: append([]sources.Field{}, s.Fields...), Tool: sources.ToolName(s.Name),
	}
}

// testAnswer is what the test route says: whether the read worked, the fields it picked and a sample of the answer to pick more from.
type testAnswer struct {
	OK      bool            `json:"ok"`
	Problem string          `json:"problem,omitempty"`
	Values  []sources.Value `json:"values,omitempty"`
	Sample  string          `json:"sample,omitempty"`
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

func (s *Stack) sourcesList(ctx context.Context, _ *toolsState, _ stacksdk.Request) stacksdk.Response {
	set := s.w.settings(ctx)
	views := make([]sourceView, 0, len(set.Sources))
	for _, src := range set.Sources {
		views = append(views, viewOfSource(src))
	}
	return ok(map[string]any{"enabled": !set.SourcesOff, "sources": views})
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
	sealed, msg := s.sealFor(ctx, sourcesVaultPurpose, src.Auth, b.Secret)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src.Auth.Sealed = sealed
	if err := s.saveSources(ctx, t, append(slices.Clone(list), src)); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the source")
	}
	resp := ok(viewOfSource(src))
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
	sealed, msg := s.keptOrNewSecret(ctx, list[at], src, b.Secret)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	src.Auth.Sealed = sealed
	list = slices.Clone(list)
	list[at] = src
	if err := s.saveSources(ctx, t, list); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the source")
	}
	return ok(viewOfSource(src))
}

// keptOrNewSecret is the sealed value a changed source keeps: a new one typed, none for a sign-in that needs none, or the stored one, which
// goes only to the host and the way of signing in it was given for.
func (s *Stack) keptOrNewSecret(ctx context.Context, old, next sources.Source, typed *string) (string, string) {
	switch {
	case typed != nil:
		return s.sealFor(ctx, sourcesVaultPurpose, next.Auth, typed)
	case !next.Auth.NeedsSecret():
		return "", ""
	case old.Auth.Kind != next.Auth.Kind || old.Auth.Header != next.Auth.Header || !sameHost(old.URL, next.URL):
		return "", "the address or the sign-in changed, so enter the sign-in value again: a stored value is never sent to another address"
	}
	return old.Auth.Sealed, ""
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
	var src sources.Source
	if b.URL == "" {
		list := s.w.settings(ctx).Sources
		at := slices.IndexFunc(list, func(o sources.Source) bool { return o.Name == b.Name })
		if at < 0 {
			return failure(http.StatusNotFound, "no source with that name")
		}
		src = list[at]
	} else {
		if b.Name == "" {
			b.Name = "test"
		}
		src = b.entryOf()
		if err := src.Validate(); err != nil {
			return failure(http.StatusBadRequest, sourceMessage(err))
		}
		sealed, msg := s.sealFor(ctx, sourcesVaultPurpose, src.Auth, b.Secret)
		if msg != "" {
			return failure(http.StatusBadRequest, msg)
		}
		src.Auth.Sealed = sealed
	}
	reading, err := t.reader.Fetch(ctx, src)
	if err != nil {
		return ok(testAnswer{Problem: err.Error()})
	}
	return ok(testAnswer{OK: true, Values: reading.Values, Sample: sample(reading.Body)})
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
func (s *Stack) saveSources(ctx context.Context, t *toolsState, list []sources.Source) error {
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
