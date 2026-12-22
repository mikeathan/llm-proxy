package modelhub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"llm-proxy/internal/platform/units"
)

// TokenStore keeps the owner's access token (the encrypted secrets store). Token is empty when there is none.
type TokenStore interface {
	Token() string
	SetToken(token string) error
	ClearToken() error
}

// AccountStatus is the connected Hugging Face account as a screen shows it. The token itself is never shown again.
type AccountStatus struct {
	Connected bool   `json:"connected"`
	Name      string `json:"name,omitempty"`
	// Refused: the hub does not accept the saved token any more.
	Refused bool `json:"refused,omitempty"`
}

const (
	whoAmIPath = "/api/whoami-v2"
	// accountFresh is how long the hub's answer about the account is used before it is asked again.
	accountFresh  = 10 * time.Minute
	maxAccountMiB = 1
)

// accessToken is the shape of a user access token. It goes into a request header, so nothing but plain characters may pass.
var accessToken = regexp.MustCompile(`^hf_[A-Za-z0-9_-]{8,200}$`)

// Account connects the owner's Hugging Face account, for models that are shared only with people who accepted their terms.
type Account struct {
	open  Opener
	base  string
	store TokenStore
	now   func() time.Time

	mu       sync.Mutex
	last     AccountStatus
	lastFor  string
	lastTime time.Time
}

func NewAccount(open Opener, store TokenStore) *Account {
	return &Account{open: open, base: hubBase, store: store, now: time.Now}
}

// Status says who is connected. A hub that cannot be reached leaves the name out: the token may still be good.
func (a *Account) Status(ctx context.Context) AccountStatus {
	token := a.store.Token()
	if token == "" {
		return AccountStatus{}
	}
	a.mu.Lock()
	last, fresh := a.last, a.lastFor == token && a.now().Sub(a.lastTime) < accountFresh
	a.mu.Unlock()
	if fresh {
		return last
	}
	name, err := a.whoAmI(ctx, token)
	switch {
	case errors.Is(err, ErrToken):
		return a.remember(token, AccountStatus{Connected: true, Refused: true})
	case err != nil:
		return AccountStatus{Connected: true}
	}
	return a.remember(token, AccountStatus{Connected: true, Name: name})
}

// Connect tries a token and keeps it when the hub accepts it.
func (a *Account) Connect(ctx context.Context, token string) (AccountStatus, error) {
	token = strings.TrimSpace(token)
	if !accessToken.MatchString(token) {
		return AccountStatus{}, ErrTokenShape
	}
	name, err := a.whoAmI(ctx, token)
	if err != nil {
		return AccountStatus{}, err
	}
	if err := a.store.SetToken(token); err != nil {
		return AccountStatus{}, fmt.Errorf("save the access token: %w", err)
	}
	return a.remember(token, AccountStatus{Connected: true, Name: name}), nil
}

// Disconnect deletes the token here. It stays valid on Hugging Face until the owner deletes it there.
func (a *Account) Disconnect() error {
	if err := a.store.ClearToken(); err != nil {
		return fmt.Errorf("delete the access token: %w", err)
	}
	a.remember("", AccountStatus{})
	return nil
}

func (a *Account) remember(token string, s AccountStatus) AccountStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.last, a.lastFor, a.lastTime = s, token, a.now()
	return s
}

func (a *Account) whoAmI(ctx context.Context, token string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := a.open.OpenAs(ctx, a.base+whoAmIPath, token)
	var status *StatusError
	switch {
	case errors.As(err, &status) && (status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden):
		return "", ErrToken
	case errors.Is(err, ErrBlocked):
		return "", err
	case errors.As(err, &status) && status.Code == http.StatusTooManyRequests:
		return "", ErrSlowDown
	case err != nil:
		return "", ErrUnreachable
	}
	defer resp.Body.Close()
	var who struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, units.MiB(maxAccountMiB))).Decode(&who); err != nil {
		return "", fmt.Errorf("%w (the answer could not be read: %w)", ErrUnreachable, err)
	}
	return who.Name, nil
}
