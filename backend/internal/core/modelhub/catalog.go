package modelhub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

// Sort is the order of search results.
type Sort string

const (
	SortDownloads Sort = "downloads"
	SortTrending  Sort = "trending"
	SortUpdated   Sort = "updated"
)

// hubSort is the hub's own word for each order.
var hubSort = map[Sort]string{SortDownloads: "downloads", SortTrending: "trendingScore", SortUpdated: "lastModified"}

// Valid reports whether s is one of the orders.
func (s Sort) Valid() bool { return hubSort[s] != "" }

const (
	hubBase        = "https://huggingface.co"
	requestTimeout = 20 * time.Second
	defaultResults = 24
	maxResults     = 96
	maxQueryLen    = 200
	maxAnswerMiB   = 16
	// A repository's file list comes in pages of up to a thousand entries; no model repository comes near this many.
	maxTreePages = 10
	treeFile     = "file"
	licenseTag   = "license:"
)

// Repo is one model repository, as a list shows it.
type Repo struct {
	ID        string    `json:"id"`
	Downloads int64     `json:"downloads"`
	Likes     int64     `json:"likes"`
	UpdatedAt time.Time `json:"updated_at"`
	// Gated: the publisher asks people to accept terms first. RepoDetails.Access says whether the connected account has.
	Gated         bool   `json:"gated,omitempty"`
	Parameters    int64  `json:"parameters,omitempty"`
	Architecture  string `json:"architecture,omitempty"`
	ContextLength int64  `json:"context_length,omitempty"`
	// Task is what the publisher says the model does ("text-generation", "text-to-image"); often empty.
	Task    string `json:"task,omitempty"`
	License string `json:"license,omitempty"`
	URL     string `json:"url"`
}

// RepoDetails is one repository with what can be downloaded from it.
type RepoDetails struct {
	Repo
	Revision string   `json:"revision"`
	Access   Access   `json:"access"`
	Choices  []Choice `json:"choices"`
}

// Access is whether the model's files can be fetched from here.
type Access string

const (
	AccessOpen   Access = "open"
	AccessSignIn Access = "sign_in" // no account is connected
	AccessTerms  Access = "terms"   // the account has not accepted the terms, or is not approved yet
	AccessToken  Access = "token"   // the access token is not accepted any more
)

// accessErrors is why a download of a model without access is refused.
var accessErrors = map[Access]error{AccessSignIn: ErrSignIn, AccessTerms: ErrGated, AccessToken: ErrToken}

// Catalog reads the hub.
type Catalog struct {
	open Opener
	base string
}

func NewCatalog(open Opener) *Catalog { return &Catalog{open: open, base: hubBase} }

// wireRepo is the hub's answer. The chat template it also sends (often 10 KB a model) is not read.
type wireRepo struct {
	ID           string          `json:"id"`
	SHA          string          `json:"sha"`
	Downloads    int64           `json:"downloads"`
	Likes        int64           `json:"likes"`
	LastModified time.Time       `json:"lastModified"`
	Gated        json.RawMessage `json:"gated"` // false, "auto" or "manual"
	PipelineTag  string          `json:"pipeline_tag"`
	Tags         []string        `json:"tags"`
	GGUF         struct {
		Total         int64  `json:"total"` // the parameter count, not bytes
		Architecture  string `json:"architecture"`
		ContextLength int64  `json:"context_length"`
	} `json:"gguf"`
}

func (w wireRepo) repo() Repo {
	gated := string(w.Gated)
	r := Repo{
		ID: w.ID, Downloads: w.Downloads, Likes: w.Likes, UpdatedAt: w.LastModified, Task: w.PipelineTag,
		Gated:      gated != "" && gated != "false" && gated != "null",
		Parameters: w.GGUF.Total, Architecture: w.GGUF.Architecture, ContextLength: w.GGUF.ContextLength,
		URL: hubBase + "/" + w.ID,
	}
	for _, t := range w.Tags {
		if name, ok := strings.CutPrefix(t, licenseTag); ok {
			r.License = name
			break
		}
	}
	return r
}

var repoFields = []string{"gguf", "downloads", "likes", "gated", "lastModified", "pipeline_tag", "tags"}

func expand(fields ...string) url.Values { return url.Values{"expand[]": fields} }

// Query is what to look for. The zero value lists the whole hub, the most downloaded first.
type Query struct {
	// Words are a name or a pasted link to a model.
	Words string
	Sort  Sort
	Limit int
	// Open leaves out the models whose publisher asks for an account and accepted terms.
	Open bool
}

// Search lists GGUF repositories. No words lists the whole hub in the order asked for; a pasted link finds the model it points at.
func (c *Catalog) Search(ctx context.Context, ask Query) ([]Repo, error) {
	sort, limit := ask.Sort, ask.Limit
	if !sort.Valid() {
		sort = SortDownloads
	}
	if limit <= 0 {
		limit = defaultResults
	}
	query := strings.TrimSpace(ask.Words)
	if len(query) > maxQueryLen {
		query = strings.ToValidUTF8(query[:maxQueryLen], "")
	}
	if id, ok := repoFromLink(query); ok {
		query = id.String()
	}
	q := expand(repoFields...)
	q.Set("filter", "gguf")
	q.Set("sort", hubSort[sort])
	q.Set("limit", strconv.Itoa(min(limit, maxResults)))
	if query != "" {
		q.Set("search", query)
	}
	if ask.Open {
		q.Set("gated", "false")
	}
	var wire []wireRepo
	if _, err := c.get(ctx, c.base+"/api/models?"+q.Encode(), &wire); err != nil {
		return nil, err
	}
	out := make([]Repo, 0, len(wire))
	for _, w := range wire {
		if _, err := ParseRepoID(w.ID); err == nil {
			out = append(out, w.repo())
		}
	}
	return out, nil
}

var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Details reads one repository and the files it offers, judged against this computer's memory.
func (c *Catalog) Details(ctx context.Context, id RepoID, mem Memory) (RepoDetails, error) {
	var wire wireRepo
	if _, err := c.get(ctx, c.base+"/api/models/"+id.String()+"?"+expand(append([]string{"sha"}, repoFields...)...).Encode(), &wire); err != nil {
		return RepoDetails{}, err
	}
	if !commitID.MatchString(wire.SHA) {
		return RepoDetails{}, ErrUnreachable
	}
	files, err := c.files(ctx, id, wire.SHA)
	if err != nil {
		return RepoDetails{}, err
	}
	repo := wire.repo()
	repo.ID, repo.URL = id.String(), hubBase+"/"+id.String()
	access := AccessOpen
	if repo.Gated {
		if access, err = c.access(ctx, id); err != nil {
			return RepoDetails{}, err
		}
	}
	return RepoDetails{Repo: repo, Revision: wire.SHA, Access: access, Choices: buildChoices(files, repo.Parameters, mem)}, nil
}

// access asks the hub whether the connected account may fetch the files of a model that has terms.
func (c *Catalog) access(ctx context.Context, id RepoID) (Access, error) {
	if !c.open.SignedIn() {
		return AccessSignIn, nil
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := c.open.Open(ctx, c.base+"/api/models/"+id.String()+"/auth-check")
	if err == nil {
		return AccessOpen, resp.Body.Close()
	}
	switch err = c.plainError(err); {
	case errors.Is(err, ErrGated):
		return AccessTerms, nil
	case errors.Is(err, ErrToken):
		return AccessToken, nil
	}
	return "", err
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// files lists the GGUF files of one commit. A file without a SHA-256 is left out: a download could not be checked.
func (c *Catalog) files(ctx context.Context, id RepoID, revision string) ([]models.ModelDownloadFile, error) {
	next := c.base + "/api/models/" + id.String() + "/tree/" + revision + "?recursive=true"
	var out []models.ModelDownloadFile
	for range maxTreePages {
		var page []struct {
			Type string `json:"type"`
			Path string `json:"path"`
			Size int64  `json:"size"`
			LFS  struct {
				OID string `json:"oid"`
			} `json:"lfs"`
		}
		header, err := c.get(ctx, next, &page)
		if err != nil {
			return nil, err
		}
		for _, f := range page {
			if f.Type == treeFile && f.Size > 0 && isGGUF(f.Path) && safeFilePath(f.Path) && sha256Hex.MatchString(f.LFS.OID) {
				out = append(out, models.ModelDownloadFile{Path: f.Path, SizeBytes: f.Size, SHA256: f.LFS.OID})
			}
		}
		if next = nextPage(header.Get("Link"), c.base); next == "" {
			return out, nil
		}
	}
	return out, nil
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// nextPage is the address of the next page when the answer names one on the same host.
func nextPage(link, base string) string {
	m := nextLink.FindStringSubmatch(link)
	if m == nil || !strings.HasPrefix(m[1], base+"/") {
		return ""
	}
	return m[1]
}

// fileURL is where a file of one commit is fetched from. Each fetch starts here: the address it leads to is signed and expires.
func (c *Catalog) fileURL(repo, revision, file string) string {
	parts := strings.Split(file, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return c.base + "/" + repo + "/resolve/" + revision + "/" + strings.Join(parts, "/")
}

func (c *Catalog) get(ctx context.Context, address string, into any) (http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := c.open.Open(ctx, address)
	if err != nil {
		return nil, c.plainError(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, units.MiB(maxAnswerMiB))).Decode(into); err != nil {
		return nil, fmt.Errorf("%w (the answer could not be read: %w)", ErrUnreachable, err)
	}
	return resp.Header, nil
}

// plainError turns a failed request into the error an owner can act on.
func (c *Catalog) plainError(err error) error {
	var status *StatusError
	switch {
	case errors.Is(err, ErrBlocked), errors.Is(err, context.Canceled):
		return err
	case !errors.As(err, &status):
		return ErrUnreachable
	case status.Code == http.StatusTooManyRequests:
		return ErrSlowDown
	case status.Code == http.StatusUnauthorized && c.open.SignedIn():
		return ErrToken // public models are answered whatever the token is, so only the token can be wrong here
	case status.Code == http.StatusUnauthorized, status.Code == http.StatusNotFound:
		return ErrNotFound // without a token the hub answers 401 for a repository that does not exist
	case status.Code == http.StatusForbidden:
		return ErrGated
	}
	return fmt.Errorf("%w (%w)", ErrUnreachable, err)
}
