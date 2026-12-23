// Package modelhub finds GGUF models on Hugging Face and downloads them into the owner's model folder.
//
// Nothing here runs by itself: a search, a look at a repository and a download each start from the owner's press. Every request goes
// through the guarded network client the caller supplies (Opener), asks only the one fixed host, and accepts bytes only from that host
// and its own download servers. The browser names a repository and a file; the size, the checksum and the address always come from the
// hub itself.
package modelhub

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
	"unicode"
)

var (
	// ErrBadRepo means the text is not a repository name of the form owner/name.
	ErrBadRepo = errors.New("a model is named owner/name, such as unsloth/Qwen3-8B-GGUF")
	// ErrNotFound means the hub does not show the repository: it does not exist, or it is private.
	ErrNotFound = errors.New("Hugging Face has no such model, or it is private")
	// ErrSignIn means the publisher shares the model only with people who have an account, and none is connected.
	ErrSignIn = errors.New("this model is shared only with signed-in people; connect your Hugging Face account first")
	// ErrGated means the connected account may not have the model yet: its terms are not accepted, or the publisher has not approved.
	ErrGated = errors.New("your Hugging Face account has no access to this model yet; accept its terms on the model's page, then try again")
	// ErrToken means the hub does not accept the access token.
	ErrToken = errors.New("Hugging Face does not accept the access token; it may have been deleted or have expired")
	// ErrTokenShape means the text is not an access token.
	ErrTokenShape = errors.New("that does not look like an access token; it starts with hf_ and has no spaces")
	// ErrNoChoice means the repository does not hold the file that was asked for.
	ErrNoChoice = errors.New("that file is no longer in the model's repository; open the model again")
	// ErrSlowDown means the hub is limiting this computer's requests.
	ErrSlowDown = errors.New("Hugging Face is limiting requests from this network; try again in a few minutes")
	// ErrUnreachable means the hub did not give a usable answer.
	ErrUnreachable = errors.New("Hugging Face could not be reached; check this computer's internet connection and try again")
	// ErrBlocked means the owner's own network settings do not allow the request.
	ErrBlocked = errors.New("the network guardrails do not allow this computer to reach Hugging Face (Settings, Guardrails)")
)

// StatusError is an answer from the hub that is not a success.
type StatusError struct{ Code int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("Hugging Face answered with status %d", e.Code)
}

// Opener makes guarded GETs. A refusal by the owner's network settings is an error that is ErrBlocked, an unsuccessful answer is a
// *StatusError; the caller closes the body.
type Opener interface {
	Open(ctx context.Context, url string) (*http.Response, error)
	// OpenFrom asks for the bytes from offset to the end: a 206 that starts there, or a 200 with the whole file.
	OpenFrom(ctx context.Context, url string, offset int64) (*http.Response, error)
	// OpenAs is Open with this access token in place of the saved one, to try a token before it is kept.
	OpenAs(ctx context.Context, url, token string) (*http.Response, error)
	// SignedIn reports whether the requests carry the owner's access token.
	SignedIn() bool
}

// RepoID names a repository on the hub. The zero value names none; ParseRepoID makes a valid one.
type RepoID struct{ owner, name string }

// A name starts with a letter, a digit or an underscore, so it can never be "." or ".." or an option on a command line.
var repoPart = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,95}$`)

// ParseRepoID reads "owner/name".
func ParseRepoID(s string) (RepoID, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok || !repoPart.MatchString(owner) || !repoPart.MatchString(name) {
		return RepoID{}, ErrBadRepo
	}
	return RepoID{owner: owner, name: name}, nil
}

func (r RepoID) String() string { return r.owner + "/" + r.name }

// linkHosts are what a pasted link to a model starts with.
var linkHosts = []string{"huggingface.co/", "hf.co/"}

// repoFromLink reads the repository out of a pasted link, such as https://huggingface.co/owner/name/tree/main or hf.co/owner/name:Q4_K_M.
func repoFromLink(text string) (RepoID, bool) {
	rest := strings.TrimSpace(text)
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "https://"), "http://")
	rest = strings.TrimPrefix(rest, "www.")
	for _, host := range linkHosts {
		after, ok := strings.CutPrefix(rest, host)
		if !ok {
			continue
		}
		after, _, _ = strings.Cut(after, "?")
		after, _, _ = strings.Cut(after, "#")
		parts := strings.SplitN(after, "/", 3)
		if len(parts) < 2 {
			return RepoID{}, false
		}
		name, _, _ := strings.Cut(parts[1], ":")
		id, err := ParseRepoID(parts[0] + "/" + name)
		return id, err == nil
	}
	return RepoID{}, false
}

const (
	ggufExt        = ".gguf"
	maxFilePathLen = 400
)

// safeFilePath reports whether a path the hub listed may be used as a path below the model folder: relative, plain names only, no hidden
// file and nothing that means another folder.
func safeFilePath(p string) bool {
	if p == "" || len(p) > maxFilePathLen || path.Clean(p) != p || path.IsAbs(p) {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		if strings.HasPrefix(part, ".") || strings.ContainsAny(part, `\:`) || strings.ContainsFunc(part, func(r rune) bool { return !unicode.IsPrint(r) }) {
			return false
		}
	}
	return true
}

func isGGUF(p string) bool { return strings.EqualFold(path.Ext(p), ggufExt) }
