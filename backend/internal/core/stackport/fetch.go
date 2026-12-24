// Package stackport holds the core's implementations of the SDK ports that wrap a core service. A stack calls the port with plain data
// and never sees the service behind it. Only the composition root imports this package.
package stackport

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/tools"
)

// Fixed sentences a stack is told: never the guard's own wording, which can name a host or an address.
const (
	msgOff      = "network or internet access is switched off"
	msgDenied   = "the guard refused this address"
	msgTimeout  = "the request ran out of time"
	msgInvalid  = "the address is not an http or https URL"
	msgFailed   = "the request failed"
	msgNot200   = "the server did not answer with HTTP 200"
	maxBodyCeil = 1 << 20
)

// fetchTimeout bounds one GET from the first byte sent to the last byte read. The guarded client limits only the dial and the TLS
// handshake, so without this a server that sends its headers and then trickles the body would hold the stack's caller (one loop
// for every module) for as long as it liked. A variable so a test can shorten it.
var fetchTimeout = 30 * time.Second

// Opener makes the guarded GET: *tools.NetworkTools.
type Opener interface {
	OpenAccepting(ctx context.Context, target, accept string) (*http.Response, error)
}

// MarkedOpener is an Opener that can also send the marks of an earlier answer: *tools.NetworkTools. An Opener that is not one gets the whole file each time.
type MarkedOpener interface {
	OpenWith(ctx context.Context, target, accept string, headers map[string]string) (*http.Response, error)
}

// maxMark is the longest ETag or date handed to a stack or sent for one: a mark is a few dozen characters, not a place to keep text.
const maxMark = 256

// Fetch is the SDK's Fetch port over the guarded GET. It reads the body once, as the callers did before the port existed.
type Fetch struct {
	Opener Opener
	// Ceiling is the most of a body a stack may be given, for one that reads files known to be larger; zero is 1 MiB.
	Ceiling int
}

// Get makes one guarded GET and returns at most the smaller of the request's MaxBytes and the ceiling (1 MiB unless the core raised it).
func (f Fetch) Get(ctx context.Context, req stacksdk.FetchRequest) (stacksdk.FetchResponse, error) {
	if u, err := url.Parse(req.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return stacksdk.FetchResponse{}, stacksdk.Errorf(stacksdk.CodeInvalid, msgInvalid)
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	resp, asked, err := f.open(ctx, req)
	if err != nil {
		var status *tools.StatusError
		if asked && errors.As(err, &status) && status.Code == http.StatusNotModified {
			return stacksdk.FetchResponse{NotModified: true, ETag: req.IfNoneMatch, LastModified: req.IfModifiedSince}, nil
		}
		return stacksdk.FetchResponse{}, refusal(ctx, err)
	}
	defer resp.Body.Close()
	got, err := f.read(resp, req.MaxBytes)
	if err != nil {
		return stacksdk.FetchResponse{}, refusal(ctx, err)
	}
	return got, nil
}

// read takes the body once, up to the smaller of what was asked for and the ceiling. A body cut short carries no marks: it is not the whole file.
func (f Fetch) read(resp *http.Response, most int) (stacksdk.FetchResponse, error) {
	limit := cmp.Or(f.Ceiling, maxBodyCeil)
	if most > 0 && most < limit {
		limit = most
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return stacksdk.FetchResponse{}, err
	}
	if len(body) > limit {
		return stacksdk.FetchResponse{Body: body[:limit], Truncated: true}, nil
	}
	return stacksdk.FetchResponse{Body: body, ETag: mark(resp.Header.Get("ETag")), LastModified: mark(resp.Header.Get("Last-Modified"))}, nil
}

// open makes the GET, with the request's marks when it has some and the opener can send them; asked says whether it did.
func (f Fetch) open(ctx context.Context, req stacksdk.FetchRequest) (resp *http.Response, asked bool, err error) {
	headers := map[string]string{}
	if m := mark(req.IfNoneMatch); m != "" {
		headers["If-None-Match"] = m
	}
	if m := mark(req.IfModifiedSince); m != "" {
		headers["If-Modified-Since"] = m
	}
	if marked, ok := f.Opener.(MarkedOpener); ok && len(headers) > 0 {
		resp, err = marked.OpenWith(ctx, req.URL, req.Accept, headers)
		return resp, true, err
	}
	resp, err = f.Opener.OpenAccepting(ctx, req.URL, req.Accept)
	return resp, false, err
}

func mark(s string) string {
	if len(s) > maxMark {
		return ""
	}
	return s
}

// refusal turns the guard's and the transport's failures into the SDK's codes, with a fixed sentence.
func refusal(ctx context.Context, err error) error {
	var status *tools.StatusError
	switch {
	case errors.Is(err, tools.ErrNetworkDisabled), errors.Is(err, tools.ErrInternetBlocked):
		return stacksdk.Errorf(stacksdk.CodeUnavailable, msgOff)
	case errors.Is(err, tools.ErrGuardRefused):
		return stacksdk.Errorf(stacksdk.CodeDenied, msgDenied)
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return stacksdk.Errorf(stacksdk.CodeTimeout, msgTimeout)
	case errors.As(err, &status):
		return stacksdk.Errorf(stacksdk.CodeInternal, msgNot200)
	}
	return stacksdk.Errorf(stacksdk.CodeInternal, msgFailed)
}

// QuietOpener makes the guarded GET and names only the server in a log line: *tools.NetworkTools.
type QuietOpener interface {
	OpenUnlogged(ctx context.Context, target, accept string) (*http.Response, error)
}

// Quiet is an Opener for a stack whose addresses say something about the owner: a map tile's says where they are looking.
type Quiet struct{ QuietOpener }

// OpenAccepting is the same guarded GET without the address in the log.
func (q Quiet) OpenAccepting(ctx context.Context, target, accept string) (*http.Response, error) {
	return q.OpenUnlogged(ctx, target, accept)
}
