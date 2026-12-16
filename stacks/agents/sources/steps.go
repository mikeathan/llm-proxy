package sources

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"llm-proxy-stacks/agents/certpin"
	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/pick"
)

// Sign-in steps (ADR-0149): a cloud service that signs in the way its phone app does (an email and password, then one or more token trades) is
// described as data, never as code for one vendor. The owner writes the steps, or a preset fills them in; either way the owner sees each one,
// the hosts each secret is sent to, and a step-by-step test. The steps only sign in: they never change anything at the service, and the model
// never sees or drafts them.
const (
	// MaxSteps bounds the requests of one sign-in.
	MaxSteps        = 4
	maxSecrets      = 4
	maxPlainValues  = 8
	maxPairs        = 8
	maxStepResults  = 4
	maxStepErrors   = 4
	maxSend         = 4
	maxLimited      = 4
	maxPairValue    = 512
	maxPlainValue   = 128
	maxOwnerPhrase  = 200
	maxErrorEquals  = 64
	maxStepURLBytes = 1024

	// BodyForm and BodyJSON are how a step sends its fields: a form, or a JSON object of strings. A step with no fields sends no body.
	BodyForm = "form"
	BodyJSON = "json"
	// FromHeader and FromClaim say where a result is: an answer's header, or a claim of a JWT an earlier result holds. Empty is the answer's body.
	FromHeader = "header"
	FromClaim  = "claim"
)

// Pair is a name and a value: a form or JSON field, or a header. The value may hold places: {secret:name}, {value:name} and {step:name}.
type Pair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// StepResult is a value a step keeps from its answer, under a name later steps and the reads use. Path is a pick path into the body, a header's
// name, or for a claim the result that holds the JWT and the claim's path (access_token.username). Plain says the value is no secret: a read may
// put it in its path or body ({auth:name}) and a test shows it.
type StepResult struct {
	Name  string `json:"name"`
	From  string `json:"from,omitempty"`
	Path  string `json:"path"`
	Plain bool   `json:"plain,omitempty"`
}

// StepError is an answer the owner gave words to: when the body's value at Path equals Equals, the sign-in fails with Says, such as "finish
// setting up your account in the app". Any other failure is a fixed phrase.
type StepError struct {
	Path   string `json:"path"`
	Equals string `json:"equals"`
	Says   string `json:"says"`
}

// PlainValue is a value of the sign-in that is no secret (an app's public key, a region), shown and changed in the form. With Choices the form
// offers only those.
type PlainValue struct {
	Name    string   `json:"name"`
	Value   string   `json:"value"`
	Choices []string `json:"choices,omitempty"`
}

// SignInStep is one request of a sign-in.
type SignInStep struct {
	Name    string       `json:"name"`
	Method  string       `json:"method"`
	URL     string       `json:"url"`
	Body    string       `json:"body,omitempty"`
	Fields  []Pair       `json:"fields,omitempty"`
	Headers []Pair       `json:"headers,omitempty"`
	Results []StepResult `json:"results"`
	Errors  []StepError  `json:"errors,omitempty"`
}

// SignIn is a source's sign-in steps: the names of the owner's secrets (their values are sealed together as one JSON object in Auth.Sealed),
// the plain values, the steps in order, the headers every read sends, and the statuses the service uses to say "slow down" besides 429.
type SignIn struct {
	Secrets []string     `json:"secrets"`
	Values  []PlainValue `json:"values,omitempty"`
	Steps   []SignInStep `json:"steps"`
	Send    []Pair       `json:"send"`
	Limited []int        `json:"limited,omitempty"`
}

var (
	// stepPlace is any place a step's address, fields and headers, or the headers a read sends, may hold.
	stepPlace = regexp.MustCompile(`\{(secret|value|step):([^{}]*)\}`)
	// signInName is the name of a secret, a plain value or a result.
	signInName  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	fieldName   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	headerName  = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	stepMethods = []string{http.MethodGet, http.MethodPost}
)

// clone is a deep copy, so an edit of one source's steps never changes another's.
func (si *SignIn) clone() *SignIn {
	if si == nil {
		return nil
	}
	out := *si
	out.Secrets = slices.Clone(si.Secrets)
	out.Limited = slices.Clone(si.Limited)
	out.Send = slices.Clone(si.Send)
	out.Values = make([]PlainValue, len(si.Values))
	for i, v := range si.Values {
		v.Choices = slices.Clone(v.Choices)
		out.Values[i] = v
	}
	out.Steps = make([]SignInStep, len(si.Steps))
	for i, st := range si.Steps {
		st.Fields, st.Headers = slices.Clone(st.Fields), slices.Clone(st.Headers)
		st.Results, st.Errors = slices.Clone(st.Results), slices.Clone(st.Errors)
		out.Steps[i] = st
	}
	return &out
}

// valueMap is the plain values by name.
func (si *SignIn) valueMap() map[string]string {
	out := make(map[string]string, len(si.Values))
	for _, v := range si.Values {
		out[v.Name] = v.Value
	}
	return out
}

// plainResults are the names of the results a read may fill its path or body with.
func (si *SignIn) plainResults() map[string]bool {
	out := map[string]bool{}
	if si == nil {
		return out
	}
	for _, st := range si.Steps {
		for _, res := range st.Results {
			if res.Plain {
				out[res.Name] = true
			}
		}
	}
	return out
}

// validateSignIn checks the sign-in steps of a source that has them, and the places a read fills from them: {auth:name} needs a plain result.
func (s Source) validateSignIn(_ *url.URL) error {
	steps := s.Auth.Kind == mcpclient.AuthSteps
	switch {
	case steps && s.SignIn == nil:
		return invalid("a source that signs in with steps needs its steps")
	case !steps && s.SignIn != nil:
		return invalid("sign-in steps go with the %q sign-in", mcpclient.AuthSteps)
	}
	if steps {
		if err := s.SignIn.validate(); err != nil {
			return err
		}
	}
	plain := s.SignIn.plainResults()
	for _, r := range s.Reads {
		for _, name := range authNames(r) {
			if !steps {
				return invalid("the read %q has {auth:%s}: a sign-in value belongs to a source that signs in with steps", r.Name, cutText(name, 20))
			}
			if !plain[name] {
				return invalid("the read %q has {auth:%s}: it must name a plain result of the sign-in steps", r.Name, cutText(name, 20))
			}
		}
	}
	return nil
}

// scope is what the places of one step may name: the secrets, the plain values and the results of the steps before it.
type scope struct {
	secrets, values, results map[string]bool
}

func (si *SignIn) validate() error {
	sc := scope{secrets: map[string]bool{}, values: map[string]bool{}, results: map[string]bool{}}
	if err := si.validateNames(sc); err != nil {
		return err
	}
	if len(si.Steps) == 0 || len(si.Steps) > MaxSteps {
		return invalid("a sign-in has 1 to %d steps", MaxSteps)
	}
	seen := map[string]bool{}
	for _, st := range si.Steps {
		if seen[st.Name] {
			return invalid("two sign-in steps are called %q", st.Name)
		}
		seen[st.Name] = true
		if err := st.validate(sc, si.valueMap()); err != nil {
			return invalid("the sign-in step %q: %s", st.Name, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		}
	}
	return si.validateSend(sc)
}

// validateNames checks the secrets' and the plain values' names, and records them in sc.
func (si *SignIn) validateNames(sc scope) error {
	if len(si.Secrets) == 0 || len(si.Secrets) > maxSecrets {
		return invalid("a sign-in names 1 to %d secrets, such as email and password", maxSecrets)
	}
	for _, name := range si.Secrets {
		if !signInName.MatchString(name) || sc.secrets[name] {
			return invalid("a secret's name is lower-case letters, digits and _, and each is named once")
		}
		sc.secrets[name] = true
	}
	if len(si.Values) > maxPlainValues {
		return invalid("a sign-in has at most %d plain values", maxPlainValues)
	}
	for _, v := range si.Values {
		if !signInName.MatchString(v.Name) || sc.values[v.Name] || sc.secrets[v.Name] {
			return invalid("a plain value's name is lower-case letters, digits and _, and each is named once")
		}
		if err := v.validate(); err != nil {
			return err
		}
		sc.values[v.Name] = true
	}
	return nil
}

func (v PlainValue) validate() error {
	if !safeValue.MatchString(v.Value) || len(v.Value) > maxPlainValue {
		return invalid("the value %q holds letters, digits and . _ ~ - only, at most %d of them", v.Name, maxPlainValue)
	}
	if len(v.Choices) > 0 && !slices.Contains(v.Choices, v.Value) {
		return invalid("the value %q must be one of its choices", v.Name)
	}
	for _, c := range v.Choices {
		if !safeValue.MatchString(c) {
			return invalid("the choices of %q hold letters, digits and . _ ~ - only", v.Name)
		}
	}
	return nil
}

func (st SignInStep) validate(sc scope, values map[string]string) error {
	if !namePattern.MatchString(st.Name) {
		return invalid("a step's name is lower-case letters, digits and hyphens")
	}
	if !slices.Contains(stepMethods, st.Method) {
		return invalid("a step's method is GET or POST")
	}
	if err := st.validateBody(); err != nil {
		return err
	}
	if _, err := st.address(values, sc); err != nil {
		return err
	}
	if err := validatePairs(st.Fields, fieldName, sc); err != nil {
		return err
	}
	if err := validatePairs(st.Headers, headerName, sc); err != nil {
		return err
	}
	if err := validateErrors(st.Errors); err != nil {
		return err
	}
	return validateResults(st.Results, sc)
}

func (st SignInStep) validateBody() error {
	switch {
	case st.Body != "" && st.Body != BodyForm && st.Body != BodyJSON:
		return invalid("a step sends its fields as %q or %q", BodyForm, BodyJSON)
	case st.Method == http.MethodGet && (st.Body != "" || len(st.Fields) > 0):
		return invalid("a GET step sends no body: make it a POST")
	case len(st.Fields) > 0 && st.Body == "":
		return invalid("a step with fields says how it sends them, %q or %q", BodyForm, BodyJSON)
	}
	return nil
}

// address is the step's address with its plain values filled in. It holds no secret and no result, so no log line or error that prints it
// prints one, and it is https unless the host is on the local network.
func (st SignInStep) address(values map[string]string, sc scope) (*url.URL, error) {
	if len(st.URL) > maxStepURLBytes {
		return nil, invalid("a step's address is at most %d characters", maxStepURLBytes)
	}
	for _, m := range stepPlace.FindAllStringSubmatch(st.URL, -1) {
		if m[1] != "value" || !sc.values[m[2]] {
			return nil, invalid("a step's address may hold only the plain values ({value:name}): secrets and results go in its fields or headers")
		}
	}
	u, err := url.Parse(fillPlaces(st.URL, map[string]string{}, values, nil))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, invalid("a step's address is an https URL with a host")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !certpin.IsLANHost(u.Hostname())) {
		return nil, invalid("a step's address is https: a secret is only sent in the clear to a host on the local network")
	}
	return u, nil
}

func validatePairs(pairs []Pair, names *regexp.Regexp, sc scope) error {
	if len(pairs) > maxPairs {
		return invalid("a step has at most %d fields and %d headers", maxPairs, maxPairs)
	}
	for _, p := range pairs {
		if !names.MatchString(p.Name) {
			return invalid("the name %q is letters, digits and - (and . _ for a field)", cutText(p.Name, 20))
		}
		if err := validatePairValue(p, sc, true); err != nil {
			return err
		}
	}
	return nil
}

// validatePairValue checks a value's length, its characters and that each place names something in scope. withSecrets is false for the headers a
// read sends: a secret goes only to the hosts of the steps.
func validatePairValue(p Pair, sc scope, withSecrets bool) error {
	if utf8.RuneCountInString(p.Value) > maxPairValue || !printable(p.Value) {
		return invalid("the value of %q is at most %d characters on one line", cutText(p.Name, 20), maxPairValue)
	}
	for _, m := range stepPlace.FindAllStringSubmatch(p.Value, -1) {
		known := map[string]bool{"secret": withSecrets && sc.secrets[m[2]], "value": sc.values[m[2]], "step": sc.results[m[2]]}[m[1]]
		if !known {
			return invalid("{%s:%s} names no secret, plain value or earlier result", m[1], cutText(m[2], 20))
		}
	}
	return nil
}

// printable is text with no control character, so it fits on one header line.
func printable(s string) bool {
	return !strings.ContainsFunc(s, func(c rune) bool { return c < ' ' || c == 0x7f })
}

func validateErrors(errs []StepError) error {
	if len(errs) > maxStepErrors {
		return invalid("a step names at most %d answers", maxStepErrors)
	}
	for _, e := range errs {
		if _, err := pick.Parse(e.Path); err != nil {
			return invalid("an answer's path is not one: %s", err)
		}
		if e.Equals == "" || len(e.Equals) > maxErrorEquals || !printable(e.Equals) {
			return invalid("an answer names the value it equals, at most %d characters", maxErrorEquals)
		}
		if e.Says == "" || utf8.RuneCountInString(e.Says) > maxOwnerPhrase || !printable(e.Says) {
			return invalid("an answer says what to do in at most %d characters", maxOwnerPhrase)
		}
	}
	return nil
}

// validateResults checks a step's results and adds them to sc: a claim reads a result named before it, in this step or an earlier one.
func validateResults(results []StepResult, sc scope) error {
	if len(results) == 0 || len(results) > maxStepResults {
		return invalid("a step keeps 1 to %d results", maxStepResults)
	}
	for _, res := range results {
		if !signInName.MatchString(res.Name) || sc.results[res.Name] {
			return invalid("a result's name is lower-case letters, digits and _, and each is named once in the sign-in")
		}
		if err := res.validatePath(sc); err != nil {
			return err
		}
		sc.results[res.Name] = true
	}
	return nil
}

func (res StepResult) validatePath(sc scope) error {
	switch res.From {
	case "":
		if _, err := pick.Parse(res.Path); err != nil {
			return invalid("the result %q: %s", res.Name, err)
		}
	case FromHeader:
		if !headerName.MatchString(res.Path) {
			return invalid("the result %q names a header", res.Name)
		}
	case FromClaim:
		holder, claim, ok := strings.Cut(res.Path, ".")
		if !ok || !sc.results[holder] {
			return invalid("the result %q is a claim of an earlier result, such as access_token.username", res.Name)
		}
		if _, err := pick.Parse(claim); err != nil {
			return invalid("the result %q: %s", res.Name, err)
		}
	default:
		return invalid("a result is in the body, a %q or a %q", FromHeader, FromClaim)
	}
	return nil
}

func (si *SignIn) validateSend(sc scope) error {
	if len(si.Send) == 0 || len(si.Send) > maxSend {
		return invalid("a sign-in sends 1 to %d headers with every read, such as Authorization: Bearer {step:access_token}", maxSend)
	}
	for _, p := range si.Send {
		if !headerName.MatchString(p.Name) {
			return invalid("the header %q is letters, digits and -", cutText(p.Name, 20))
		}
		if err := validatePairValue(p, sc, false); err != nil {
			return err
		}
	}
	if len(si.Limited) > maxLimited {
		return invalid("a sign-in names at most %d statuses that mean slow down", maxLimited)
	}
	for _, code := range si.Limited {
		if code < 100 || code > 599 {
			return invalid("a status that means slow down is from 100 to 599")
		}
	}
	return nil
}

// fillPlaces is text with its places filled: secrets, plain values and results. A place whose name is not given is left as it is; validation
// refuses one before any request.
func fillPlaces(text string, secrets, values, results map[string]string) string {
	return stepPlace.ReplaceAllStringFunc(text, func(m string) string {
		g := stepPlace.FindStringSubmatch(m)
		from := map[string]map[string]string{"secret": secrets, "value": values, "step": results}[g[1]]
		if v, ok := from[g[2]]; ok {
			return v
		}
		return m
	})
}

// SecretHosts are the hosts each secret is sent to, sorted: what the form tells the owner next to each secret.
func (si *SignIn) SecretHosts() map[string][]string {
	out := map[string][]string{}
	if si == nil {
		return out
	}
	values := si.valueMap()
	for _, st := range si.Steps {
		u, err := url.Parse(fillPlaces(st.URL, nil, values, nil))
		if err != nil {
			continue
		}
		for _, p := range slices.Concat(st.Fields, st.Headers) {
			for _, m := range stepPlace.FindAllStringSubmatch(p.Value, -1) {
				if m[1] == "secret" && !slices.Contains(out[m[2]], u.Host) {
					out[m[2]] = append(out[m[2]], u.Host)
				}
			}
		}
	}
	for _, hosts := range out {
		sort.Strings(hosts)
	}
	return out
}

// SecretsMoved reports whether the new steps send a secret to a host the old ones did not: the owner then types the secrets again, so a saved
// password is never sent somewhere it was not given for.
func SecretsMoved(old, next *SignIn) bool {
	before, after := old.SecretHosts(), next.SecretHosts()
	for name, hosts := range after {
		for _, h := range hosts {
			if !slices.Contains(before[name], h) {
				return true
			}
		}
	}
	return old == nil && next != nil
}
