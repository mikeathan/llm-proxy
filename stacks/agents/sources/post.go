package sources

import (
	"encoding/json"
	"net/http"
	"strings"
)

// MethodPost is the one method besides GET that a read may use (ADR-0115).
const MethodPost = http.MethodPost

// maxBodyText bounds a POST read's saved body.
const maxBodyText = 4096

// validateMethod checks a read's method and body: GET (empty) with no body, or POST with a JSON body that holds no key. A read that follows another
// stays a GET, because only its path takes values from the first read.
func validateMethod(r Read) error {
	switch r.Method {
	case "", http.MethodGet:
		if r.Body != "" {
			return invalid("a body goes with a POST read: set the method to POST, or take the body out")
		}
		return nil
	case MethodPost:
	default:
		return invalid("a read's method is GET or POST")
	}
	if r.From != "" {
		return invalid("a read that follows another is a GET: its path takes the first read's values, its body is fixed")
	}
	if r.Body == "" || len(r.Body) > maxBodyText {
		return invalid("a POST read needs a body of at most %d characters, such as {\"query\":\"{ series { title } }\"}", maxBodyText)
	}
	var v any
	if json.Unmarshal([]byte(r.Body), &v) != nil {
		return invalid("a POST read's body must be JSON")
	}
	if name := secretKey(v, 0); name != "" {
		return invalid("a read's body must not hold a key (%q): it is saved in the clear; put the key in the sign-in setting", name)
	}
	return nil
}

// secretKey is the first object key of a decoded JSON value, to a small depth, that looks like a key or a password, or "".
func secretKey(v any, depth int) string {
	if depth > 4 {
		return ""
	}
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			for _, secret := range secretQueryNames {
				if strings.EqualFold(k, secret) {
					return k
				}
			}
			if name := secretKey(e, depth+1); name != "" {
				return name
			}
		}
	case []any:
		for _, e := range x {
			if name := secretKey(e, depth+1); name != "" {
				return name
			}
		}
	}
	return ""
}

// shot is what one request carries besides its address and sign-in: the method and the fixed body of a POST read. The zero value is a GET.
type shot struct {
	method string
	body   []byte
}

// shotOf is the request a read makes.
func shotOf(r Read) shot {
	if r.Method == MethodPost {
		return shot{method: MethodPost, body: []byte(r.Body)}
	}
	return shot{}
}

// repeatable says a request may be sent again after a blip: a GET only.
func (s shot) repeatable() bool { return s.method == "" }
