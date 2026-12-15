package panels

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// 1×1 pictures, the first bytes of each type's file.
var (
	pngBytes  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")
	jpegBytes = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")
	webpBytes = []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	svgBytes  = []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)
)

func imageView(t *testing.T, value string) PieceView {
	t.Helper()
	body := `{"snapshot":"` + value + `"}`
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"source__pihole": {Text: body}}}
	p := Panel{ID: "cam", Title: "Cam", Every: 60, Pieces: []Piece{{Kind: KindImage, Title: "Door", Tool: "source__pihole", Path: "snapshot"}}}
	return Resolve(context.Background(), p, f, time.Now()).Pieces[0]
}

func TestImagePiece_ShownAsADataAddressWhateverItWasCalled(t *testing.T) {
	for _, tc := range []struct {
		name, value, mime string
	}{
		{"raw base64 png", base64.StdEncoding.EncodeToString(pngBytes), "image/png"},
		{"data address, jpeg", "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpegBytes), "image/jpeg"},
		{"declared png but really webp: the bytes decide", "data:image/png;base64," + base64.StdEncoding.EncodeToString(webpBytes), "image/webp"},
	} {
		got := imageView(t, tc.value)
		if got.Problem != "" || !strings.HasPrefix(got.Image, "data:"+tc.mime+";base64,") {
			t.Errorf("%s: problem %q, image %.40q", tc.name, got.Problem, got.Image)
		}
	}
}

func TestImagePiece_RefusesWhatIsNotARasterPicture(t *testing.T) {
	huge := base64.StdEncoding.EncodeToString(append(append([]byte{}, pngBytes...), make([]byte, MaxImageBytes)...))
	for _, tc := range []struct{ name, value, want string }{
		{"svg can run script", "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svgBytes), "not a picture"},
		{"text", "hello", "not a picture"},
		{"a web address is never fetched", "http://169.254.169.254/latest", "not a picture"},
		{"too big", huge, "too big"},
	} {
		got := imageView(t, tc.value)
		if got.Image != "" || !strings.Contains(got.Problem, tc.want) {
			t.Errorf("%s: problem %q, image set %v", tc.name, got.Problem, got.Image != "")
		}
	}
}

func TestImagePiece_ADescribedPieceNeverCarriesThePicture(t *testing.T) {
	got := imageView(t, base64.StdEncoding.EncodeToString(pngBytes))
	described := got.Described()
	if strings.Contains(described.Image, "data:image") || strings.Contains(described.Image, base64.StdEncoding.EncodeToString(pngBytes)) || !strings.Contains(described.Image, "image/png") {
		t.Errorf("described image = %q", described.Image)
	}
	if got.Image == "" || got.Described().Title != got.Title {
		t.Error("the page's own piece is left as it was")
	}
	n := PieceView{Kind: KindNumber, Title: "x"}
	if n.Described().Image != "" {
		t.Error("a piece with no picture is unchanged")
	}
}
