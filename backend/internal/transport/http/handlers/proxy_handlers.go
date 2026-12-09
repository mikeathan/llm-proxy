package handlers

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"time"

	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/platform/modelstats"
	"llm-proxy/internal/platform/network"
	"llm-proxy/models"
)

type ProxyHandlers struct {
	runtime RuntimeService
	// inbound gates external /v1 callers on local-model residency; nil leaves
	// requests ungated (see inbound_gate.go).
	inbound InboundGate
	// counter counts each call an outside program makes to /v1 (ADR-0085); nil counts nothing.
	counter ModelCallCounter
}

// ModelCallCounter takes one counted model call; modelstats.Store is the one in the service.
type ModelCallCounter interface {
	Record(modelstats.Call)
}

func NewProxyHandlers(runtime RuntimeService) *ProxyHandlers {
	return &ProxyHandlers{runtime: runtime}
}

// SetInboundGate installs the local-model admission gate for external /v1
// callers. Called at the composition root; nil leaves requests ungated.
func (h *ProxyHandlers) SetInboundGate(g InboundGate) { h.inbound = g }

// SetUsageCounter makes the handler count the calls it forwards. Called at the composition root; nil counts nothing.
func (h *ProxyHandlers) SetUsageCounter(c ModelCallCounter) { h.counter = c }

// nextInboundKey mints a waiting caller's identity: its cancel handle, and its
// row key in the operator UI. Cryptographically random because the caller can
// cancel by key on the public /v1 surface — a guessable key would let one caller
// drop another's wait.
func (h *ProxyHandlers) nextInboundKey() string {
	return inboundKeyPrefix + rand.Text()
}

var reverseProxyFactory = func(target string) http.Handler {
	return NewReverseProxy(target)
}

func SetReverseProxyFactory(f func(string) http.Handler) func() {
	orig := reverseProxyFactory
	reverseProxyFactory = f
	return func() {
		reverseProxyFactory = orig
	}
}

// OpenAI-compatible /v1/models response types (DTOs at the edge — the wire
// shape mirrors llama.cpp so external OpenAI-format clients parse it without
// client-side changes; adding a capability later = adding a struct field).
type openAIModelMeta struct {
	NctxTrain     int `json:"n_ctx_train,omitempty"`
	Nctx          int `json:"n_ctx,omitempty"`
	ContextLength int `json:"context_length,omitempty"`
	MaxTokens     int `json:"max_tokens,omitempty"`
}

type openAIModelEntry struct {
	ID                  string          `json:"id"`
	Object              string          `json:"object"`
	Created             int64           `json:"created"`
	OwnedBy             string          `json:"owned_by"`
	MaxTokens           int             `json:"max_tokens,omitempty"`
	MaxCompletionTokens int             `json:"max_completion_tokens,omitempty"`
	Meta                openAIModelMeta `json:"meta"`
}

type openAIModelList struct {
	Object string             `json:"object"`
	Data   []openAIModelEntry `json:"data"`
}

// ModelsListHandler serves the OpenAI-compatible GET /v1/models listing for the
// models this proxy manages. An external OpenAI-format client (e.g. the
// assistant UI's "openai" provider pointed at this proxy instead of at
// llama-server directly) discovers the same metadata a llama.cpp server would
// publish, so metadata keeps being "calculated" from the real model:
//   - owned_by "llamacpp" + meta.n_ctx_train keep the client's local-workload
//     fingerprint (provider_openai_compatible.entryServesLocalWorkload);
//   - meta.n_ctx / context_length is the REAL serving window (the model's
//     launch --ctx-size, or Metadata.Nctx when a /slots probe recorded it) —
//     the client's budget keys on the serving context, not n_ctx_train;
//   - max_tokens / max_completion_tokens publish the output cap.
//
// The ids are the registry names, which is also what the chat proxy routes on
// (EnsureModelProxyHandler), so a client must use these names in requests.
func (h *ProxyHandlers) ModelsListHandler(w http.ResponseWriter, r *http.Request) {
	managed := h.runtime.ListModels()
	list := openAIModelList{Object: "list", Data: make([]openAIModelEntry, 0, len(managed))}
	for _, m := range managed {
		entry := openAIModelEntry{
			ID:      m.Name,
			Object:  "model",
			Created: time.Now().Unix(),
			OwnedBy: m.Provider,
		}
		// Only a model served by llama.cpp here is listed as one: a client reads
		// owned_by and meta.n_ctx_train as the local-workload fingerprint, so a
		// cloud model this proxy fronts must not carry them.
		if h.isLocalWorkload(m) {
			entry.OwnedBy = "llamacpp"
			entry.Meta = llamaCppModelMeta(m)
		}
		if m.MaxTokens > 0 {
			entry.MaxTokens = m.MaxTokens
			entry.MaxCompletionTokens = m.MaxTokens
			entry.Meta.MaxTokens = m.MaxTokens
		}
		list.Data = append(list.Data, entry)
	}
	respondJSON(w, list)
}

// isLocalWorkload classifies m with the runtime's hydrated classifier, falling
// back to the class resolved at the last Sync, then to the config's own signals.
func (h *ProxyHandlers) isLocalWorkload(m models.ModelConfig) bool {
	class := h.runtime.ClassifyModel(m)
	if class == "" {
		class = m.WorkloadClass
	}
	if class == "" {
		class = models.ClassifyConfig(m)
	}
	return class == models.WorkloadLocal
}

// llamaCppModelMeta is the llama.cpp-style meta block for a model served here:
// the training context, and the REAL serving window (launch --ctx-size, or
// Metadata.Nctx when a /slots probe recorded it).
func llamaCppModelMeta(m models.ModelConfig) openAIModelMeta {
	meta := openAIModelMeta{}
	trainCtx := m.MaxTokens
	if m.Metadata != nil && m.Metadata.ContextLength > 0 {
		trainCtx = m.Metadata.ContextLength
	}
	if trainCtx > 0 {
		meta.NctxTrain = trainCtx
	}

	servingCtx := 0
	if m.Metadata != nil && m.Metadata.Nctx > 0 {
		servingCtx = m.Metadata.Nctx
	} else if ctx := orchestrator.ServingContextFromArgs(m.Args); ctx > 0 {
		servingCtx = ctx
	}
	if servingCtx == 0 {
		servingCtx = trainCtx
	}
	if servingCtx > 0 {
		meta.Nctx = servingCtx
		meta.ContextLength = servingCtx
	}
	return meta
}

// bodyModel is the "model" a JSON request body names, or "" when it names none or is not JSON.
func bodyModel(raw []byte) string {
	var payload struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return ""
	}
	return payload.Model
}

// withModel names the model in a JSON request body by modelID. Callers address a model as /v1/models lists it; a cloud
// provider only knows its own id for it. known is the body's model when it was already read ("" when not): a body
// that already names modelID is left as it is, without parsing it again. A body that is not a JSON object, or a model
// without an id, is forwarded untouched. It reports whether it wrote a new body.
func withModel(raw []byte, known, modelID string) ([]byte, bool) {
	if modelID == "" || len(raw) == 0 || known == modelID {
		return nil, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, false
	}
	id := mustJSON(modelID)
	if bytes.Equal(fields["model"], id) {
		return nil, false
	}
	fields["model"] = id
	return composeObject(fields, len(raw)), true
}

// mustJSON encodes a string, which cannot fail.
func mustJSON(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

// composeObject writes a JSON object from fields already known to be valid JSON, keys sorted as json.Marshal sorts
// them. It copies each value as it came instead of re-encoding it: json.Marshal would compact and re-validate every
// value, which for a long chat is a second full pass over megabytes of messages.
func composeObject(fields map[string]json.RawMessage, sizeHint int) []byte {
	out := bytes.NewBuffer(make([]byte, 0, sizeHint+64))
	out.WriteByte('{')
	for i, k := range slices.Sorted(maps.Keys(fields)) {
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(mustJSON(k))
		out.WriteByte(':')
		out.Write(fields[k])
	}
	out.WriteByte('}')
	return out.Bytes()
}

// setInferenceBody puts body on the request as the one to forward.
func setInferenceBody(r *http.Request, body []byte) {
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.Header.Set("Content-Length", strconv.Itoa(len(body)))
}

// setSessionHeader gives an outside caller's request the per-conversation id its provider wants (OpenCode Go's
// x-opencode-session), unless the caller sent one: a client that already tracks its sessions knows better.
func setSessionHeader(r *http.Request, header string, body []byte) {
	if header == "" || r.Header.Get(header) != "" {
		return
	}
	r.Header.Set(header, providers.ConversationSessionID(body))
}

// maxInferenceBody bounds an outside caller's /v1 request. The body is held in memory (the model name is read from it
// and a cloud call rewrites it), and /v1 is open on the LAN until an inference key exists. A long chat with images
// stays well under it.
const maxInferenceBody = 32 << 20

// bufferInferenceBody reads the request body once, within maxInferenceBody, puts it back for the reverse proxy with its length, and
// returns it so the later steps work on these bytes instead of reading the body again. It answers 413 for a body over
// the limit and 400 for one that cannot be read, and reports whether to go on.
func bufferInferenceBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, true
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxInferenceBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return nil, false
		}
		writeJSONError(w, http.StatusBadRequest, "could not read the request body")
		return nil, false
	}
	// With its length, whether or not a later step rewrites it: a body sent in chunks is forwarded as one known size.
	setInferenceBody(r, raw)
	return raw, true
}

// requestedModel is the model a /v1 call asks for: the X-Model-Name header, else the body's "model", else the primary
// model. It answers 400 and reports false when none of them names one. inBody is the body's own "model" when it was
// read, so the cloud rewrite can skip a body that already names the provider's id.
func (h *ProxyHandlers) requestedModel(w http.ResponseWriter, r *http.Request, raw []byte) (model, inBody string, ok bool) {
	model = r.Header.Get("X-Model-Name")
	if model == "" {
		inBody = bodyModel(raw)
		model = inBody
	}
	if model != "" {
		return model, inBody, true
	}
	primary, _ := h.runtime.SelectModels()
	if primary == "" {
		http.Error(w, "missing model name and no default configured", http.StatusBadRequest)
		return "", "", false
	}
	return primary, inBody, true
}

func (h *ProxyHandlers) EnsureModelProxyHandler(w http.ResponseWriter, r *http.Request) {
	raw, ok := bufferInferenceBody(w, r)
	if !ok {
		return
	}
	model, inBody, ok := h.requestedModel(w, r, raw)
	if !ok {
		return
	}

	// An external caller never evicts the local model: a request that would
	// switch away from the model a run is using waits within its budget, or is
	// told to retry. Approval here is what sanctions the switch below.
	release, proceed := h.admitInbound(w, r, model)
	if !proceed {
		return
	}
	if release != nil {
		defer release()
	}

	mi, err := h.runtime.EnsureModel(r.Context(), model)
	if h.writeEnsureModelError(w, model, err) {
		return
	}

	h.runtime.RecordActivity(model)

	target := mi.URL
	isCloud := true
	if target == "" {
		target = network.FormatURL(mi.Host, mi.Port)
		isCloud = false
	}

	rp := reverseProxyFactory(target)

	// If we have custom headers (e.g. for cloud providers), we need to inject them.
	rp = shapeOutgoing(rp, outgoing{instance: mi, cloud: isCloud, raw: raw, inBody: inBody})

	// An outside program's call goes straight to the model server or the provider, never through the client the service's own calls use, so it is counted
	// here: the model, whether it is local, and whether the answer was an error. The tokens are not read: the answer is streamed through untouched.
	status := &statusWriter{ResponseWriter: w, code: http.StatusOK}
	if h.counter != nil {
		// Deferred, so a stream the proxy aborts half way (it panics to drop the connection) is still counted.
		defer func() {
			h.counter.Record(modelstats.Call{Model: cmp.Or(mi.Name, model), Local: !isCloud, Failed: status.code >= http.StatusBadRequest})
		}()
	}
	rp.ServeHTTP(status, r)
}

// outgoing is what shapeOutgoing needs to prepare an outside caller's request for its model: the model it reached, whether that is a cloud
// provider, and the body as it was read once (raw), with the model it named (inBody, "" when not read).
type outgoing struct {
	instance llm.ModelInstance
	cloud    bool
	raw      []byte
	inBody   string
}

// shapeOutgoing wraps the reverse proxy so the request it forwards is the one the model expects: a cloud provider's full endpoint path, its
// own model id in the body, its headers, and the per-conversation session header it asks for.
func shapeOutgoing(inner http.Handler, o outgoing) http.Handler {
	mi := o.instance
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := o.raw
		// For cloud providers, the mi.URL now contains the FULL endpoint (e.g. .../v1/chat/completions).
		// We must override the incoming path (/v1/chat/completions) with the target's path.
		if o.cloud {
			// For cloud providers, the target already contains the full path (e.g., /v1/chat/completions).
			// We MUST clear the request path so the ReverseProxy doesn't double it.
			r.URL.Path = ""
			r.URL.RawPath = ""
			if rewritten, ok := withModel(o.raw, o.inBody, mi.ModelID); ok {
				body = rewritten
				setInferenceBody(r, body)
			}
		}

		for k, vv := range mi.Headers {
			for _, v := range vv {
				r.Header.Set(k, v)
			}
		}
		if o.raw != nil {
			setSessionHeader(r, mi.SessionHeader, body)
		}
		inner.ServeHTTP(w, r)
	})
}

// statusWriter remembers the status code of the answer and passes everything else through, flushes included: a streamed answer depends on them.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer for deadlines and flushing.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// writeEnsureModelError maps an EnsureModel failure onto the wire and reports
// whether a response was written. A still-loading model and a busy local slot
// each have their own retry answer, both on the X-LLM-Status channel the client
// already understands; anything else is a server error.
func (h *ProxyHandlers) writeEnsureModelError(w http.ResponseWriter, model string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, models.ErrModelStarting):
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "1")
		w.Header().Set(models.InboundStatusHeader, models.ModelStatusStarting)
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(fmt.Sprintf(`{"status":%q}`, models.ModelStatusStarting)))
	case errors.Is(err, llm.ErrLocalModelBusy):
		// A run admitted between the gate's approval and this call owns the
		// model now: report busy rather than a 500, and never evict it. Same
		// 429 + Retry-After answer as the gate's own refusal.
		writeInboundStatus(w, inboundAnswer{
			httpStatus: http.StatusTooManyRequests, llmStatus: models.ModelStatusBusy,
			model: model, message: busyMessage(model, h.activeLocalModel()),
		})
	default:
		http.Error(w, "model error: "+err.Error(), http.StatusInternalServerError)
	}
	return true
}

func NewReverseProxy(target string) *httputil.ReverseProxy {
	u, _ := url.Parse(target)

	proxy := httputil.NewSingleHostReverseProxy(u)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		// An empty incoming path means "the target is the whole endpoint" (a cloud provider's
		// full URL). The stock director would join it as target + "/", which providers reject.
		useTargetPath := req.URL.Path == ""
		originalDirector(req)
		if useTargetPath {
			req.URL.Path = u.Path
			req.URL.RawPath = u.RawPath
		}
		req.Host = u.Host
	}

	return proxy
}
