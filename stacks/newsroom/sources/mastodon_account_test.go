package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const (
	accountLookupURL   = "https://mastodon.social/api/v1/accounts/lookup?acct=Mastodon"
	accountStatusesURL = "https://mastodon.social/api/v1/accounts/13179/statuses?limit=30&exclude_replies=true&exclude_reblogs=true"
)

func accountFetch(t *testing.T) *fakeFetch {
	return &fakeFetch{bodies: map[string][]byte{
		accountLookupURL:   fixture(t, "mastodon-account.json"),
		accountStatusesURL: fixture(t, "mastodon-account-statuses.json"),
	}}
}

func TestMastodonAccount_ReadsTheAccountsOwnPostsInTwoRequests(t *testing.T) {
	f := accountFetch(t)
	items, err := MastodonAccount{Label: "masto", Instance: "mastodon.social", User: "Mastodon", Fetcher: f}.Fetch(context.Background())
	if err != nil || len(items) != 3 {
		t.Fatalf("items = %d, err = %v", len(items), err)
	}
	for _, it := range items {
		if it.Title == "" || it.Text == "" || strings.ContainsAny(it.Text, "<>") || !strings.HasPrefix(it.Link, "https://mastodon.social/@Mastodon/") || it.At.IsZero() || it.Source != "masto" {
			t.Errorf("bad post: %+v", it)
		}
	}
	// Replies and boosts are asked to be left out: a boost has no text of its own, so it would be an empty title.
	if len(f.calls) != 2 || f.calls[0] != accountLookupURL || f.calls[1] != accountStatusesURL {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestMastodonAccount_TheIdFromTheServerIsOnlyUsedWhenItIsDigits(t *testing.T) {
	for _, id := range []string{"../x", "1?y=1", "1/2", "", "12a", "1 2", strings.Repeat("9", 40)} {
		f := &fakeFetch{bodies: map[string][]byte{accountLookupURL: []byte(`{"id":"` + id + `","username":"Mastodon"}`)}}
		_, err := MastodonAccount{Label: "m", Instance: "mastodon.social", User: "Mastodon", Fetcher: f}.Fetch(context.Background())
		if !errors.Is(err, ErrShape) || len(f.calls) != 1 {
			t.Errorf("id %q: err = %v, calls = %v; want ErrShape and no second request", id, err, f.calls)
		}
	}
	f := &fakeFetch{bodies: map[string][]byte{accountLookupURL: []byte(`{"error":"nope"}`)}}
	if _, err := (MastodonAccount{Label: "m", Instance: "mastodon.social", User: "Mastodon", Fetcher: f}).Fetch(context.Background()); !errors.Is(err, ErrShape) {
		t.Errorf("an answer with no id is ErrShape, got %v", err)
	}
}

func TestMastodonAccount_RefusesAnUnsafeNameOrServerBeforeAnyRequest(t *testing.T) {
	for _, c := range [][2]string{{"mastodon.social", ""}, {"mastodon.social", "a b"}, {"mastodon.social", "a&b=1"}, {"mastodon.social", "../x"}, {"evil.com/x", "u"}, {"", "u"}, {"a.com:80", "u"}} {
		f := &fakeFetch{}
		if _, err := (MastodonAccount{Label: "m", Instance: c[0], User: c[1], Fetcher: f}).Fetch(context.Background()); err == nil || len(f.calls) != 0 {
			t.Errorf("%v: err = %v, calls = %v; want a refusal before any request", c, err, f.calls)
		}
	}
}

func TestMastodonAccount_AFailureIsNeverNothingNew(t *testing.T) {
	if _, err := (MastodonAccount{Label: "m", Instance: "mastodon.social", User: "Mastodon", Fetcher: &fakeFetch{err: errors.New("401")}}).Fetch(context.Background()); err == nil {
		t.Error("a refused read must fail")
	}
	f := accountFetch(t)
	f.bodies[accountStatusesURL] = []byte(`{"error":"login needed"}`)
	if _, err := (MastodonAccount{Label: "m", Instance: "mastodon.social", User: "Mastodon", Fetcher: f}).Fetch(context.Background()); !errors.Is(err, ErrShape) {
		t.Errorf("a posts answer that is not a list is ErrShape, got %v", err)
	}
}

func TestAccountRef_ReducesWhatAnOwnerPastes(t *testing.T) {
	cases := []struct{ target, instance, user, host string }{
		{"Mastodon", "mastodon.social", "Mastodon", "mastodon.social"},
		{"  @Mastodon ", "Mastodon.Social", "Mastodon", "mastodon.social"},
		{"@Mastodon@mastodon.social", "", "Mastodon", "mastodon.social"},
		{"Mastodon@fosstodon.org", "mastodon.social", "Mastodon", "fosstodon.org"},
		{"https://mastodon.social/@Mastodon", "", "Mastodon", "mastodon.social"},
		{"https://fosstodon.org/@fosstodon/117?x=1", "mastodon.social", "fosstodon", "fosstodon.org"},
		{"https://mastodon.social/users/Mastodon", "", "Mastodon", "mastodon.social"},
		{"", "mastodon.social", "", "mastodon.social"},
	}
	for _, c := range cases {
		if u, h := AccountRef(c.target, c.instance); u != c.user || h != c.host {
			t.Errorf("AccountRef(%q, %q) = %q, %q; want %q, %q", c.target, c.instance, u, h, c.user, c.host)
		}
	}
}

func TestMastodonAccountSpec_CanonicalValidateAndBuild(t *testing.T) {
	s := Spec{Kind: KindMastodonUser, Target: "@Mastodon@Mastodon.social"}.Canonical()
	if s.Target != "Mastodon" || s.Instance != "mastodon.social" || s.Validate() != nil {
		t.Errorf("spec = %+v, %v", s, s.Validate())
	}
	for _, bad := range []Spec{
		{Kind: KindMastodonUser, Target: "Mastodon"},
		{Kind: KindMastodonUser, Target: "a b", Instance: "mastodon.social"},
		{Kind: KindMastodonUser, Target: "../x", Instance: "mastodon.social"},
		{Kind: KindMastodonUser, Target: "u", Instance: "a.com:80"},
	} {
		if err := bad.Canonical().Validate(); err == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
	if _, ok := Build(s, &fakeFetch{}).(MastodonAccount); !ok {
		t.Error("Build must give the account reader")
	}
	if got := s.Name(); got != "mastodonuser Mastodon" {
		t.Errorf("name = %q", got)
	}
}

func TestLookup_MastodonAccountPreviewsThePosts(t *testing.T) {
	p := Lookup(context.Background(), accountFetch(t), "mastodonuser", "@Mastodon@mastodon.social", "")
	if !p.Found || p.Target != "Mastodon" || p.Instance != "mastodon.social" || len(p.Sample) != 3 || !strings.Contains(p.Title, "@Mastodon@mastodon.social") {
		t.Fatalf("preview = %+v", p)
	}
	f := &fakeFetch{}
	for _, c := range [][2]string{{"a b", "mastodon.social"}, {"Mastodon", ""}, {"Mastodon", "a.com:80"}} {
		if p := Lookup(context.Background(), f, "mastodonuser", c[0], c[1]); p.Found || p.Problem == "" {
			t.Errorf("%v: want a problem, got %+v", c, p)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("a bad value makes no request: %v", f.calls)
	}
}

func TestLookup_MastodonAccountThatIsNotThereSaysSo(t *testing.T) {
	f := accountFetch(t)
	delete(f.bodies, accountLookupURL)
	p := Lookup(context.Background(), f, "mastodonuser", "Mastodon", "mastodon.social")
	if p.Found || p.Problem == "" || strings.Contains(p.Problem, "fixture") {
		t.Errorf("preview = %+v", p)
	}
}
