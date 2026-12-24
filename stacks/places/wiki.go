package places

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"llm-proxy-stacks/sdk"
)

// Article is the beginning of a place's Wikipedia article.
type Article struct {
	Text string `json:"text"`
	Page string `json:"page"`
}

// Photo is a picture from Wikimedia Commons with the credit its licence asks for.
type Photo struct {
	// ID is the picture on this service, made anew with each answer.
	ID      string `json:"id,omitempty"`
	Credit  string `json:"credit"`
	License string `json:"license"`
	Page    string `json:"page"`
	// Source is where this service gets it; the page never loads it itself.
	Source string `json:"source"`
}

const (
	wikidataAPI   = "https://www.wikidata.org/w/api.php"
	commonsAPI    = "https://commons.wikimedia.org/w/api.php"
	commonsPage   = "https://commons.wikimedia.org/wiki/File:"
	maxWikiBytes  = 256 << 10
	maxPhotoBytes = 3 << 20
	maxAboutLen   = 1200
	maxCreditLen  = 120
	photoWidth    = "640"
	maxPhotos     = 60
)

var (
	wikidataItem = regexp.MustCompile(`^Q[1-9][0-9]{0,11}$`)
	wikiLanguage = regexp.MustCompile(`^[a-z]{2,3}(-[a-z]{2,8})?$`)
	markup       = regexp.MustCompile(`<[^>]*>`)
	// photoHosts are the only servers a picture is fetched from, whatever an answer says.
	photoHosts = []string{"thumb.wikimedia.org", "upload.wikimedia.org"}
	photoTypes = []string{"image/jpeg", "image/png", pictureType}
)

// ask gets a JSON answer.
func (s *Stack) ask(ctx context.Context, at string, out any) error {
	resp, err := s.h.Fetch.Get(ctx, stacksdk.FetchRequest{URL: at, Accept: "application/json", MaxBytes: maxWikiBytes})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return stacksdk.Errorf(stacksdk.CodeInternal, "the encyclopedia gave an answer that could not be read")
	}
	return nil
}

// readAbout reads the English article where there is one, else the one the place names itself. nil means there is none.
func (s *Stack) readAbout(ctx context.Context, item, article string) (*Article, error) {
	lang, title, _ := strings.Cut(article, ":")
	if lang != "en" && wikidataItem.MatchString(item) {
		english, err := s.englishTitle(ctx, item)
		if err != nil {
			return nil, err
		}
		if english != "" {
			lang, title = "en", english
		}
	}
	if title == "" || !wikiLanguage.MatchString(lang) {
		return nil, nil
	}
	var page struct {
		Type    string `json:"type"`
		Extract string `json:"extract"`
	}
	host, name := "https://"+lang+".wikipedia.org", url.PathEscape(strings.ReplaceAll(title, " ", "_"))
	if err := s.ask(ctx, host+"/api/rest_v1/page/summary/"+name, &page); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(oneLine(page.Extract, maxAboutLen))
	if text == "" || page.Type == "disambiguation" {
		return nil, nil
	}
	return &Article{Text: text, Page: host + "/wiki/" + name}, nil
}

func (s *Stack) englishTitle(ctx context.Context, item string) (string, error) {
	var answer struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	q := url.Values{"action": {"wbgetentities"}, "ids": {item}, "props": {"sitelinks"}, "sitefilter": {"enwiki"}, "format": {"json"}}
	if err := s.ask(ctx, wikidataAPI+"?"+q.Encode(), &answer); err != nil {
		return "", err
	}
	return answer.Entities[item].Sitelinks["enwiki"].Title, nil
}

// readPhoto finds the picture Wikidata names for a place, with its author and licence. nil means there is none, or none that says how it may be used.
func (s *Stack) readPhoto(ctx context.Context, item string) (*Photo, error) {
	if !wikidataItem.MatchString(item) {
		return nil, nil
	}
	var claims struct {
		Claims map[string][]struct {
			Mainsnak struct {
				Datavalue struct {
					Value json.RawMessage `json:"value"`
				} `json:"datavalue"`
			} `json:"mainsnak"`
		} `json:"claims"`
	}
	q := url.Values{"action": {"wbgetclaims"}, "entity": {item}, "property": {"P18"}, "format": {"json"}}
	if err := s.ask(ctx, wikidataAPI+"?"+q.Encode(), &claims); err != nil {
		return nil, err
	}
	var file string
	if list := claims.Claims["P18"]; len(list) == 0 || json.Unmarshal(list[0].Mainsnak.Datavalue.Value, &file) != nil || file == "" {
		return nil, nil
	}
	return s.creditedPhoto(ctx, file)
}

func (s *Stack) creditedPhoto(ctx context.Context, file string) (*Photo, error) {
	type said struct {
		Value string `json:"value"`
	}
	var answer struct {
		Query struct {
			Pages []struct {
				Imageinfo []struct {
					Thumb string `json:"thumburl"`
					Meta  struct {
						Artist  said `json:"Artist"`
						License said `json:"LicenseShortName"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	q := url.Values{"action": {"query"}, "titles": {"File:" + file}, "prop": {"imageinfo"}, "iiprop": {"url|extmetadata"}, "iiurlwidth": {photoWidth},
		"iiextmetadatafilter": {"Artist|LicenseShortName"}, "format": {"json"}, "formatversion": {"2"}}
	if err := s.ask(ctx, commonsAPI+"?"+q.Encode(), &answer); err != nil {
		return nil, err
	}
	if len(answer.Query.Pages) == 0 || len(answer.Query.Pages[0].Imageinfo) == 0 {
		return nil, nil
	}
	info := answer.Query.Pages[0].Imageinfo[0]
	license := plainText(info.Meta.License.Value)
	if license == "" || !isPhotoSource(info.Thumb) {
		return nil, nil
	}
	return &Photo{Credit: firstOf(plainText(info.Meta.Artist.Value), "Wikimedia Commons"), License: license, Page: commonsPage + url.PathEscape(strings.ReplaceAll(file, " ", "_")), Source: info.Thumb}, nil
}

// plainText takes the markup out of a credit.
func plainText(s string) string {
	return oneLine(html.UnescapeString(markup.ReplaceAllString(s, " ")), maxCreditLen)
}

func isPhotoSource(at string) bool {
	u, err := url.Parse(at)
	return err == nil && u.Scheme == "https" && u.User == nil && slices.Contains(photoHosts, u.Host)
}

// offerPhoto makes a picture available on this service under a name that says nothing about the place.
func (s *Stack) offerPhoto(source string) string {
	sum := sha256.Sum256([]byte(source))
	id := hex.EncodeToString(sum[:12])
	s.photos.put(id, source)
	return id
}

// photo gets an offered picture. Only what is really a picture is passed on.
func (s *Stack) photo(ctx context.Context, id string) (stacksdk.Response, error) {
	source, ok := s.photos.get(id)
	if !ok || !isPhotoSource(source) {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeNotFound, "this picture is no longer offered; open the place again")
	}
	key := "photo:" + id
	var body []byte
	fresh := false
	if s.shelf != nil {
		body, _ = s.shelf.detail(ctx, key)
	}
	if body == nil {
		resp, err := s.h.Fetch.Get(ctx, stacksdk.FetchRequest{URL: source, Accept: "image/*", MaxBytes: maxPhotoBytes})
		if err != nil || resp.Truncated {
			return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInternal, "the picture could not be read")
		}
		body = resp.Body
		fresh = true
	}
	kind := http.DetectContentType(body)
	if !slices.Contains(photoTypes, kind) {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInternal, "the picture could not be read")
	}
	if fresh && s.shelf != nil {
		_ = s.shelf.putDetail(ctx, key, body) // fetched again next time when the disk refuses it
	}
	return stacksdk.Response{Status: http.StatusOK, ContentType: kind, Body: body}, nil
}
