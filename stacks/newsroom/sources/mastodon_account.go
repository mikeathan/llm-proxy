package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"llm-proxy-stacks/sdk"
)

// MastodonAccount reads the public posts of one account on one server. It needs no login: the server's own account look-up gives the account's numeric
// id, and the id's post list is read next (two guarded GETs per check). Replies and boosts are asked to be left out, so every item is a post the account
// wrote itself (a boost has no text of its own).
type MastodonAccount struct {
	Label    string
	Instance string
	User     string
	Fetcher  stacksdk.Fetch
}

// Name implements Source.
func (m MastodonAccount) Name() string { return m.Label }

// accountIDRe is what an account id from the server must look like before it goes into the next address: digits only, so nothing the server sends can add a
// path segment or a query to the second request.
var accountIDRe = regexp.MustCompile(`^[0-9]{1,30}$`)

// Fetch implements Source.
func (m MastodonAccount) Fetch(ctx context.Context) ([]Item, error) {
	if !instanceRe.MatchString(m.Instance) {
		return nil, fmt.Errorf("%s: the instance must be a host name such as mastodon.social", m.Label)
	}
	if err := CheckAccount(m.User); err != nil {
		return nil, fmt.Errorf("%s: %w", m.Label, err)
	}
	body, err := get(ctx, m.Fetcher, m.Label, "https://"+m.Instance+"/api/v1/accounts/lookup?acct="+url.QueryEscape(m.User), "application/json")
	if err != nil {
		return nil, err
	}
	var acct struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &acct); err != nil || !accountIDRe.MatchString(acct.ID) {
		return nil, fmt.Errorf("%s: %w", m.Label, ErrShape)
	}
	body, err = get(ctx, m.Fetcher, m.Label, "https://"+m.Instance+"/api/v1/accounts/"+acct.ID+"/statuses?limit=30&exclude_replies=true&exclude_reblogs=true", "application/json")
	if err != nil {
		return nil, err
	}
	items, err := ParseMastodon(m.Label, body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", m.Label, err)
	}
	return items, nil
}

// AccountRef reduces what an owner pastes to a bare user name and server: "@user", "user@host", "@user@host", "https://host/@user" and
// "https://host/users/user" all work. A server inside the pasted value wins over the Server field, since the owner typed it as part of the account.
func AccountRef(target, instance string) (user, host string) {
	host = InstanceName(instance)
	t := strings.TrimSpace(target)
	if _, rest, ok := strings.Cut(t, "://"); ok {
		h, path, _ := strings.Cut(rest, "/")
		if h = InstanceName(h); h != "" {
			host = h
		}
		path, _, _ = strings.Cut(path, "?")
		path, _, _ = strings.Cut(path, "#")
		parts := strings.Split(path, "/")
		if parts[0] == "users" && len(parts) > 1 {
			return parts[1], host
		}
		return strings.TrimPrefix(parts[0], "@"), host
	}
	user, h, ok := strings.Cut(strings.TrimPrefix(t, "@"), "@")
	if h = InstanceName(h); ok && h != "" {
		host = h
	}
	return user, host
}
