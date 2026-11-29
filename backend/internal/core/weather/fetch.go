package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Request is one outbound GET. Secret holds the query parameters that carry a credential (WeatherAPI takes its key only in the address): the Opener
// adds them to the address itself, and every error and log line that could hold the address has them removed, so a key never reaches a message.
type Request struct {
	URL    string
	Header map[string]string
	Secret url.Values
}

// Opener makes a guarded request (CONSTITUTION I.2: the app hands in NetworkTools; this package never builds a client). It returns only a 200 answer,
// and a *StatusError for any other status, so a provider can tell a refused key from a broken service.
type Opener interface {
	Open(ctx context.Context, req Request) (*http.Response, error)
}

// StatusError is an answer that was not a 200.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

// fetchJSON reads one bounded JSON answer into into. A refused key is ErrCredential; every other failure is ErrUnavailable. The words name the status,
// never the body or the address.
func fetchJSON(ctx context.Context, o Opener, req Request, into any) error {
	if o == nil {
		return fmt.Errorf("%w: no network client", ErrUnavailable)
	}
	resp, err := o.Open(ctx, req)
	if err != nil {
		return failure(err, req)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("%w: %s", ErrUnavailable, scrub(err.Error(), req))
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("%w: the answer was too large", ErrUnavailable)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%w: the answer could not be read", ErrUnavailable)
	}
	return nil
}

// failure turns an Open error into this package's two kinds.
func failure(err error, req Request) error {
	var se *StatusError
	if errors.As(err, &se) {
		switch se.Code {
		case http.StatusUnauthorized, http.StatusForbidden:
			return fmt.Errorf("%w (HTTP %d): it may be wrong, switched off or over its quota", ErrCredential, se.Code)
		case http.StatusTooManyRequests:
			return fmt.Errorf("%w: the service is limiting requests (HTTP 429)", ErrUnavailable)
		}
		return fmt.Errorf("%w: the service answered HTTP %d", ErrUnavailable, se.Code)
	}
	return fmt.Errorf("%w: %s", ErrUnavailable, scrub(err.Error(), req))
}

// scrub removes every secret from text that may quote the request: the query values in Secret and any header other than Accept, as typed and as
// percent-encoded.
func scrub(text string, req Request) string {
	var secrets []string
	for _, vs := range req.Secret {
		secrets = append(secrets, vs...)
	}
	for name, v := range req.Header {
		if !strings.EqualFold(name, "Accept") {
			secrets = append(secrets, v)
		}
	}
	for _, v := range secrets {
		if v == "" {
			continue
		}
		text = strings.ReplaceAll(text, v, "***")
		text = strings.ReplaceAll(text, url.QueryEscape(v), "***")
	}
	return text
}
