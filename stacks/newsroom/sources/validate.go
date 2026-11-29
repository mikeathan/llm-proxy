package sources

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// The checks the owner's input goes through before a source is saved. Each kind names what it expects in words the form can show.

var hashtagRe = regexp.MustCompile(`^[\p{L}\p{N}_]{1,100}$`)

// MaxQueryRunes bounds a Hacker News search.
const MaxQueryRunes = 200

// CheckChannel says whether name is a Telegram channel name.
func CheckChannel(name string) error {
	if !channelRe.MatchString(name) {
		return errors.New("a Telegram channel name is 4 to 32 letters, digits or underscores, starting with a letter, such as aipost")
	}
	return nil
}

// TagName reduces what an owner types to a bare tag: "#golang" gives "golang".
func TagName(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "#") }

// CheckTag says whether tag is a Mastodon tag (no #, no spaces).
func CheckTag(tag string) error {
	if !hashtagRe.MatchString(tag) {
		return errors.New("a Mastodon tag is letters, digits or underscores with no spaces and no #, such as golang")
	}
	return nil
}

var accountRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,59}$`)

// CheckAccount says whether user is a Mastodon user name as it is written in an address: letters, digits, underscores, dots and dashes, with no server.
func CheckAccount(user string) error {
	if !accountRe.MatchString(user) {
		return errors.New("a Mastodon account is a user name such as Mastodon (or Mastodon@mastodon.social), with no spaces")
	}
	return nil
}

// InstanceName reduces what an owner types to a bare host: "https://Mastodon.social/" gives "mastodon.social".
func InstanceName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

// CheckInstance says whether host is a plain Mastodon server name.
func CheckInstance(host string) error {
	if !instanceRe.MatchString(host) {
		return errors.New("a Mastodon server is a host name such as mastodon.social")
	}
	return nil
}

// CheckQuery says whether q is a usable Hacker News search.
func CheckQuery(q string) error {
	q = strings.TrimSpace(q)
	if q == "" || len([]rune(q)) > MaxQueryRunes {
		return errors.New("a Hacker News search is 1 to 200 characters of words, such as rust async")
	}
	return nil
}

// CheckNewsQuery says whether q is a usable news search: words, or Google operators such as site:reuters.com and when:1d.
func CheckNewsQuery(q string) error {
	q = strings.TrimSpace(q)
	if q == "" || len([]rune(q)) > MaxQueryRunes {
		return errors.New("a news search is 1 to 200 characters of words, such as inflation or site:reuters.com")
	}
	return nil
}

// MaxXWordsRunes bounds the words of an X search so that the whole query (the site and the time window are added) stays inside MaxQueryRunes.
const MaxXWordsRunes = MaxQueryRunes - len(xSite) - len(xWindow) - 2

// CheckXWords says whether words are a usable X search. The source adds the site and the time window itself, so words that carry one of those operators
// are refused: a second one would change what is read.
func CheckXWords(words string) error {
	words = strings.TrimSpace(words)
	lower := strings.ToLower(words)
	if words == "" || len([]rune(words)) > MaxXWordsRunes || strings.Contains(lower, "site:") || strings.Contains(lower, "when:") {
		return fmt.Errorf("an X search is 1 to %d characters of words, such as \"claude code\"; leave out site: and when:, they are added for you", MaxXWordsRunes)
	}
	return nil
}

var localeRe = regexp.MustCompile(`^[a-z]{2}-[A-Z]{2}$`)

// CheckLocale says whether s is a language and country such as en-GB, which picks the edition of Google News a search reads.
func CheckLocale(s string) error {
	if !localeRe.MatchString(s) {
		return errors.New("the region is a language and a country such as en-GB or en-US")
	}
	return nil
}

// CheckAddress says whether addr is an https address with a host, for a feed or a page.
func CheckAddress(addr string) error {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return errors.New("the address must be a full https:// address, such as https://example.com/feed")
	}
	return nil
}
