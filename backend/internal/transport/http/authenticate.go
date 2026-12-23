package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"llm-proxy/internal/platform/auth"
	"llm-proxy/internal/platform/logging"
)

// SessionCookie carries the signed-in browser's session id.
const SessionCookie = "llmproxy_session"

const (
	authAPIPrefix = "/admin/api/auth/"
	inferencePath = "/v1/"
)

// Authenticator is what the middleware needs of the sign-in. *auth.Service satisfies it.
type Authenticator interface {
	State() (auth.State, error)
	Session(id string) (auth.Session, bool)
	SessionAlive(id string) bool
	Elevated(auth.Session) bool
	Token(plain string) (auth.Token, bool)
	InferenceRequired() bool
}

// PrincipalKind says how a request proved who it is.
type PrincipalKind int

const (
	PrincipalSession PrincipalKind = iota + 1
	PrincipalToken
)

// Principal is who made an authenticated request.
type Principal struct {
	Kind      PrincipalKind
	SessionID string     // the cookie's value, for a session
	Token     auth.Token // for a script token
}

type principalKey struct{}
type stepUpKey struct{}

// StepUpGranted reports whether the request may do something that needs the passphrase again: the session entered it
// recently. A token never does. A handler that must decide from the request's own content (a
// settings save is only dangerous when it changes a program to run) asks this and calls RefuseStepUp. Without the
// middleware (a unit test calling a handler directly) there is nothing to ask of, so it is granted.
func StepUpGranted(ctx context.Context) bool {
	v, present := ctx.Value(stepUpKey{}).(bool)
	return !present || v
}

// WithStepUp returns ctx marked with whether the passphrase was recently entered, as the middleware does for every
// authenticated request. A test that must see a handler refuse a request without the passphrase uses it too.
func WithStepUp(ctx context.Context, granted bool) context.Context {
	return context.WithValue(ctx, stepUpKey{}, granted)
}

// RefuseStepUp answers a request that needed the passphrase and did not have it: a session is told to confirm it (the UI
// asks and repeats the request), a script token is told it cannot.
func RefuseStepUp(w http.ResponseWriter, r *http.Request) {
	if p, ok := PrincipalFrom(r.Context()); ok && p.Kind == PrincipalToken {
		WriteJSONError(w, http.StatusForbidden, tokenStepUpMessage)
		return
	}
	WriteJSONError(w, http.StatusForbidden, reauthRequired)
}

const (
	// SetupRequired is the error the admin API answers (401) while no passphrase exists; the UI goes to the setup page.
	SetupRequired      = "setup_required"
	reauthRequired     = "reauth_required"
	tokenStepUpMessage = "this action needs the passphrase; do it in the interface"
)

// PrincipalFrom returns who made the request, when it was authenticated (it is absent for a context the middleware did not authenticate).
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// StepUpRoute is a write that needs the passphrase again, shortly before.
type StepUpRoute struct{ Method, Path string }

// stepUpExact are the destructive writes, matched exactly.
var stepUpExact = []StepUpRoute{
	{http.MethodPost, "/admin/api/system/wipeout"},
	{http.MethodPost, "/admin/api/system/factory-reset"},
	{http.MethodPost, "/admin/api/system/clear-runtime-data"},
	{http.MethodPost, "/admin/api/system/backup"},  // a copy of every conversation, memory and setting leaves the computer
	{http.MethodPost, "/admin/api/system/restore"}, // replaces the data at the next start
	{http.MethodPut, "/admin/api/host"},            // the sandbox and terminal switches
	{http.MethodPost, "/admin/api/auth/tokens"},
	{http.MethodPut, "/admin/api/auth/session-length"},               // a longer session weakens sign-in
	{http.MethodPost, "/admin/api/auth/exposure/trust-proxy"},        // decides whose word about "this connection is https" is believed: the owner, freshly confirmed
	{http.MethodPost, "/admin/api/auth/exposure/allowed-hosts"},      // opens the admin pages to one more name: the owner, freshly confirmed
	{http.MethodPost, "/admin/api/netaudit/deep"},                    // an intrusive scan of one device (Constitution II.3): the operator, freshly confirmed
	{http.MethodPost, "/admin/api/netaudit/devices/gateway/confirm"}, // silences the alarm for a spoofed router: the operator, freshly confirmed
	{http.MethodPost, "/admin/api/netaudit/wifi/confirm"},            // decides which access points count as the operator's own: what every later look-alike is judged against
	{http.MethodDelete, "/admin/api/netaudit/wifi/networks"},         // stops watching a network name and forgets its confirmed access points: the same silencing
	{http.MethodPut, "/admin/api/netaudit/known-bad/key"},            // stores the operator's abuse.ch address, which holds their key
	{http.MethodDelete, "/admin/api/netaudit/known-bad/key"},         // removes it
	{http.MethodPut, "/admin/api/netaudit/footprint"},                // names the operator's domains and addresses, and switches which outside services are told them
	{http.MethodPut, "/admin/api/netaudit/footprint/key"},            // stores the operator's breach-service key
	{http.MethodDelete, "/admin/api/netaudit/footprint/key"},         // removes it
	{http.MethodPut, "/admin/api/modelhub/account"},                  // stores the operator's Hugging Face access token
	{http.MethodDelete, "/admin/api/modelhub/account"},               // removes it
	{http.MethodPut, "/admin/api/grants"},                            // gives the assistant a folder, or lets it change one (ADR-0094): only the owner, freshly confirmed; narrowing is a separate route that needs none
	{http.MethodPut, "/admin/api/netaudit/decoys"},                   // opens or closes listening sockets on this computer
	{http.MethodDelete, "/admin/api/netaudit/decoys/touches"},        // erases the record of who probed the decoys: intrusion evidence, the same silencing
	{http.MethodPut, "/admin/api/netaudit/router-log"},               // opens or closes the listening socket for the router's log (Constitution I.8)
	{http.MethodPut, "/admin/api/netaudit/outside-lookup"},           // sends the network's public address to an outside service, and sets which one
	{http.MethodPut, "/admin/api/netaudit/follow-up-scan"},           // scans each new device on arrival: scan traffic during the day
	{http.MethodPut, "/admin/api/netaudit/nearby"},                   // sends two multicast questions and reads the answers from every device (Constitution I.9)
	{http.MethodDelete, "/admin/api/netaudit/vulndata"},              // removes what every audit compares with: the same silencing as a hand-made import
	{http.MethodDelete, "/admin/api/netaudit/ubuntu-data"},           // removes what every audit compares the installed packages with: the same silencing as deleting the vulnerability data
	{http.MethodPost, "/admin/api/netaudit/vulndata/import"},         // replaces what every audit compares with: a hand-made file could silence every known-flaw finding
	{http.MethodPost, "/admin/api/lockdown"},                         // signs out every other session and may revoke every token
	{http.MethodDelete, "/admin/api/lockdown"},                       // lifting it reopens the terminal, the network and the automations
	{http.MethodPost, "/admin/api/helper/scan_udp"},                  // runs a UDP scan of one device with a raw-packet capability the service does not hold (Constitution I.11); one route per catalogue action, held to HelperRoutes by a test
	{http.MethodPost, "/admin/api/helper/os_detect"},                 // the same for OS detection
	{http.MethodPost, "/admin/api/helper/capture_window"},            // listens on the link for up to 60 seconds with a raw-packet capability and keeps the first 64 bytes of broadcast frames (Constitution I.11)
	{http.MethodPost, "/admin/api/helper/capture_host"},              // listens on the link for up to 60 seconds with a raw-packet capability and keeps the headers of this computer's own traffic and its DNS messages (Constitution I.13)
	{http.MethodPost, "/admin/api/helper/radio_probe"},               // reads which wireless adapters this computer has and what each can do; sends nothing (Constitution I.16)
	{http.MethodPost, "/admin/api/helper/radio_listen"},              // puts one USB Wi-Fi adapter in monitor mode for up to 30 seconds with CAP_NET_ADMIN and keeps the headers of the frames it hears (Constitution I.16)
	{http.MethodPost, "/admin/api/helper/sessions"},                  // approves a list of requests the core may then serve without a step-up each time, for up to 12 hours (Constitution I.17)
	// Makes this computer ask an outside service (iptoasn.com) for a table of address owners (Constitution I.2, I.13).
	{http.MethodPost, "/admin/api/netaudit/destination-data/download"},
	// Makes this computer ask an outside service (db-ip.com) for a table of cities, about 86 MB (Constitution I.2, I.13).
	{http.MethodPost, "/admin/api/netaudit/destination-places/download"},
	// Sends probes with a limited time to live towards one internet address, so the routers on the way answer (Constitution I.14).
	{http.MethodPost, "/admin/api/netaudit/route-trace"},
	// The router's SSH connection (Constitution I.15): where it connects, the key it signs in with, the router key it trusts, and the read itself.
	{http.MethodPut, "/admin/api/netaudit/router-connections"},
	{http.MethodPut, "/admin/api/netaudit/router-connections/key"},
	{http.MethodDelete, "/admin/api/netaudit/router-connections/key"},
	{http.MethodPost, "/admin/api/netaudit/router-connections/fingerprint"},
	{http.MethodPost, "/admin/api/netaudit/router-connections/pin"},
	{http.MethodPost, "/admin/api/netaudit/router-connections/read"},
}

// stepUpPrefixes are groups where every write needs it: stored secrets. The Agents stack declares its MCP server writes as step-up routes in its manifest.
var stepUpPrefixes = []string{"/admin/api/secrets/"}

// StepUpRoutes lists the exact step-up routes, so a test can check that each is a real route.
func StepUpRoutes() []StepUpRoute { return append([]StepUpRoute(nil), stepUpExact...) }

// StepUpPrefixes lists the groups whose writes need it.
func StepUpPrefixes() []string { return append([]string(nil), stepUpPrefixes...) }

func hasRoute(routes []StepUpRoute, method, path string) bool {
	return slices.Contains(routes, StepUpRoute{Method: method, Path: path})
}

func needsStepUp(method, path string, extra []StepUpRoute) bool {
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		return false
	}
	if hasRoute(stepUpExact, method, path) || hasRoute(extra, method, path) {
		return true
	}
	for _, p := range stepUpPrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// publicAPI are the only /admin/api routes that need no credential: they are how someone signs in.
func publicAPI(method, path string) bool {
	switch path {
	case authAPIPrefix + "status":
		return method == http.MethodGet
	case authAPIPrefix + "login", authAPIPrefix + "setup", authAPIPrefix + "logout":
		return method == http.MethodPost
	}
	return false
}

// Authenticate makes the admin API and the model proxy answer only to someone signed in. Sign-in is compulsory: until a
// passphrase is set the admin API answers only the sign-in routes (everything else is 401 setup_required). /v1 is a separate
// matter and stays open until the first inference key is made. The UI shell and the webhooks are not touched: the shell holds no data, and a
// webhook carries its own secret. A store that cannot be read refuses; it never reads as "open".
func Authenticate(next http.Handler, a Authenticator) http.Handler {
	return AuthenticateWith(next, a, nil)
}

// AuthenticateWith is Authenticate with more step-up routes than the core's own table: the writes a stack declares with AccessStepUp
// (StackStepUpRoutes). They are checked exactly as the table's are.
func AuthenticateWith(next http.Handler, a Authenticator, stepUp []StepUpRoute) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, inferencePath):
			authenticateInference(w, r, next, a)
		case strings.HasPrefix(r.URL.Path, "/admin/api/"):
			authenticateAdmin(w, r, next, a, stepUp)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func authenticateInference(w http.ResponseWriter, r *http.Request, next http.Handler, a Authenticator) {
	if !a.InferenceRequired() {
		next.ServeHTTP(w, r)
		return
	}
	if _, ok := a.Token(bearerToken(r)); !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSONError(w, http.StatusUnauthorized, "a model key is required")
		return
	}
	next.ServeHTTP(w, r)
}

func authenticateAdmin(w http.ResponseWriter, r *http.Request, next http.Handler, a Authenticator, stepUp []StepUpRoute) {
	if publicAPI(r.Method, r.URL.Path) {
		next.ServeHTTP(w, r)
		return
	}
	state, err := a.State()
	if err != nil {
		logging.Error("sign-in state could not be read; refusing the request", "error", err)
		WriteJSONError(w, http.StatusServiceUnavailable, "sign-in could not be checked")
		return
	}
	if !state.SetUp {
		// Sign-in is compulsory: nothing can be signed in yet, so nothing but the sign-in routes is answered. The body says
		// why, so the page sends the person to the setup page instead of a login that could not succeed.
		WriteJSONError(w, http.StatusUnauthorized, SetupRequired)
		return
	}
	p, sess, ok := principalOf(r, a)
	if !ok {
		WriteJSONError(w, http.StatusUnauthorized, "sign in required")
		return
	}
	if needsStepUp(r.Method, r.URL.Path, stepUp) && !stepUpAllowed(w, p, sess, a) {
		return
	}
	ctx := context.WithValue(r.Context(), principalKey{}, p)
	ctx = WithStepUp(ctx, p.Kind == PrincipalSession && a.Elevated(sess))
	ctx = context.WithValue(ctx, stillAuthorizedKey{}, func() bool { return credentialStillValid(r, p, a) })
	next.ServeHTTP(w, r.WithContext(ctx))
}

type stillAuthorizedKey struct{}

// StillAuthorized says whether the credential a request was let in with still works. A long-lived response (the live
// event stream) asks it at intervals and ends when it is false: a session signed out or revoked, a revoked token, or a
// sign-in store that cannot be read, because the request was checked once, when it began. It is true for a context the
// middleware did not authenticate (the API is open before a passphrase exists).
func StillAuthorized(ctx context.Context) bool {
	if check, ok := ctx.Value(stillAuthorizedKey{}).(func() bool); ok {
		return check()
	}
	return true
}

// credentialStillValid re-checks p without counting the check as a use of the session. Turning sign-in off with
// `llm-proxy auth reset` leaves a stream open: nothing is required any more.
func credentialStillValid(r *http.Request, p Principal, a Authenticator) bool {
	state, err := a.State()
	if err != nil {
		return false
	}
	if !state.SetUp {
		return false // the passphrase was removed (`auth reset`): nobody is signed in any more
	}
	if p.Kind == PrincipalSession {
		return a.SessionAlive(p.SessionID)
	}
	tok, ok := a.Token(bearerToken(r))
	return ok && tok.Scope == auth.ScopeAdmin
}

// stepUpAllowed answers a step-up route: a token cannot confirm a passphrase, and a session must have done so recently.
func stepUpAllowed(w http.ResponseWriter, p Principal, sess auth.Session, a Authenticator) bool {
	if p.Kind == PrincipalToken {
		WriteJSONError(w, http.StatusForbidden, tokenStepUpMessage)
		return false
	}
	if !a.Elevated(sess) {
		WriteJSONError(w, http.StatusForbidden, reauthRequired)
		return false
	}
	return true
}

// principalOf finds who the request is: a session cookie first, else an admin token.
func principalOf(r *http.Request, a Authenticator) (Principal, auth.Session, bool) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if sess, ok := a.Session(c.Value); ok {
			return Principal{Kind: PrincipalSession, SessionID: c.Value}, sess, true
		}
	}
	if tok, ok := a.Token(bearerToken(r)); ok && tok.Scope == auth.ScopeAdmin {
		return Principal{Kind: PrincipalToken, Token: tok}, auth.Session{}, true
	}
	return Principal{}, auth.Session{}, false
}

func bearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
