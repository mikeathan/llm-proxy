package sources

import (
	"strings"
	"testing"

	"llm-proxy-stacks/agents/mcpclient"
)

func authBearer(sealed string) mcpclient.Auth {
	return mcpclient.Auth{Kind: mcpclient.AuthBearer, Sealed: "sealed:" + sealed}
}

func texts(f []Finding) string {
	var parts []string
	for _, x := range f {
		parts = append(parts, x.Level+": "+x.Text)
	}
	return strings.Join(parts, "\n")
}

func TestReview_PlainHTTPOnTheInternetWarnsAndMentionsTheKey(t *testing.T) {
	got := Review(Source{Name: "a", URL: "http://api.example.com", Enabled: true, Auth: authBearer("x"), Reads: []Read{{Name: "r", Path: "/v1/items"}}})
	if len(got) != 1 || got[0].Level != LevelWarn || !strings.Contains(got[0].Text, "sign-in value included") {
		t.Errorf("findings: %s", texts(got))
	}
}

func TestReview_LANHostsAreNotTheInternet(t *testing.T) {
	for _, u := range []string{"http://192.168.1.5:8096", "http://pi.local", "http://nas", "http://127.0.0.1:9000"} {
		if got := Review(Source{Name: "a", URL: u, Reads: []Read{{Name: "r", Path: "/x"}}}); len(got) != 0 {
			t.Errorf("%s: %s", u, texts(got))
		}
	}
	got := Review(Source{Name: "a", URL: "http://192.168.1.5", Auth: authBearer("x"), Reads: []Read{{Name: "r", Path: "/x"}}})
	if len(got) != 1 || got[0].Level != LevelNote || !strings.Contains(got[0].Text, "your own network") {
		t.Errorf("a key over plain http at home is a note: %s", texts(got))
	}
}

func TestReview_HTTPSWithAKeyIsOneNoteNamingTheHost(t *testing.T) {
	got := Review(Source{Name: "a", URL: "https://api.example.com", Auth: authBearer("x"), Reads: []Read{{Name: "r", Path: "/x"}}})
	if len(got) != 1 || !strings.Contains(got[0].Text, "api.example.com") || got[0].Level != LevelNote {
		t.Errorf("findings: %s", texts(got))
	}
	if got := Review(Source{Name: "a", URL: "https://api.example.com", Reads: []Read{{Name: "r", Path: "/x"}}}); len(got) != 0 {
		t.Errorf("https with no key says nothing: %s", texts(got))
	}
}

func TestReview_ARedAlertOnActionWordsAndTokenShapedValues(t *testing.T) {
	got := Review(Source{Name: "a", URL: "https://api.example.com", Reads: []Read{
		{Name: "bye", Path: "/api/device/restart"},
		{Name: "tok", Path: "/api/x?id=ab12cd34ef56ab12cd34ef56ab12"},
		{Name: "ok", Path: "/api/stats?limit=10"},
	}})
	all := texts(got)
	if len(got) != 2 || !strings.Contains(all, "restart") || !strings.Contains(all, "looks like a key") || strings.Contains(all, "stats") {
		t.Errorf("findings: %s", all)
	}
}

func TestReviewDescription_CountsChangingOperationsAndNamesAnotherServer(t *testing.T) {
	raw := `{"openapi":"3.0.0","servers":[{"url":"https://elsewhere.example.org/v1"}],"paths":{"/a":{"get":{"summary":"a"},"post":{}},"/b":{"delete":{},"put":{}}}}`
	base, _ := validateBase("https://api.example.com")
	d, err := ParseSpec([]byte(raw), base)
	if err != nil {
		t.Fatal(err)
	}
	if d.Changing != 3 || d.OtherServer != "elsewhere.example.org" || len(d.Findings) != 2 {
		t.Fatalf("description: %+v", d)
	}
	if !strings.Contains(texts(d.Findings), "never to a server a description names") {
		t.Errorf("findings: %s", texts(d.Findings))
	}
}
