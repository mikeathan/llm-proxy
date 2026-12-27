package lab

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"strings"
	"testing"
)

func jpegOf(t *testing.T, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewGray(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestPicture_IsKeptWithItsVersionAsPointsAlone(t *testing.T) {
	store := newStore()
	b := bench(t, store)
	e := b.made(t, "a globe")
	if PictureOf(e) != 0 {
		t.Error("it has a picture before one was taken")
	}
	if _, err := b.Picture(e.ID, 1); !errors.Is(err, ErrVersion) {
		t.Errorf("a picture that is not there: %v", err)
	}
	const words = "<script>more than a picture</script>"
	if err := b.SavePicture(e.ID, 1, append(jpegOf(t, 320, 200), words...)); err != nil {
		t.Fatal(err)
	}
	got, err := b.Picture(e.ID, 1)
	if size, e := jpeg.DecodeConfig(bytes.NewReader(got)); err != nil || e != nil || size.Width != 320 || bytes.Contains(got, []byte(words)) {
		t.Errorf("%d bytes, %v, %v", len(got), err, e)
	}
	after, _, _ := b.Get(e.ID)
	if PictureOf(after) != 1 || !after.UpdatedAt.Equal(e.UpdatedAt) || !store.saved[e.ID].Versions[0].Picture {
		t.Errorf("after = %+v", after)
	}
}

func TestPicture_WhatIsNoneIsRefused(t *testing.T) {
	b := bench(t, newStore())
	e := b.made(t, "a globe")
	for name, c := range map[string]struct {
		id   string
		n    int
		sent []byte
		want error
	}{
		"no picture":              {e.ID, 1, []byte("<svg>"), ErrPicture},
		"cut short":               {e.ID, 1, jpegOf(t, 320, 200)[:300], ErrPicture},
		"too wide":                {e.ID, 1, jpegOf(t, maxPictureSide+1, 10), ErrPicture},
		"too long":                {e.ID, 1, append(jpegOf(t, 10, 10), make([]byte, MaxPictureBytes)...), ErrPicture},
		"of no version":           {e.ID, 2, jpegOf(t, 10, 10), ErrVersion},
		"of no experiment at all": {"nowhere", 1, jpegOf(t, 10, 10), ErrNotFound},
	} {
		if err := b.SavePicture(c.id, c.n, c.sent); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// The owner may show the model what they see; the picture goes with that one request, is kept nowhere, and is left out when it is tried again (ADR-0206).
func TestChange_MayComeWithAPicture(t *testing.T) {
	var seen [][]byte
	store := newStore()
	b := bench(t, store)
	b.look = func(picture []byte) { seen = append(seen, picture) }
	e := b.made(t, "a globe")
	if _, err := b.Change(e.ID, 1, "larger", []byte("<svg>")); !errors.Is(err, ErrPicture) {
		t.Errorf("what is no picture: %v", err)
	}
	if _, err := b.Change(e.ID, 1, "larger", jpegOf(t, 1024, 600)); err != nil {
		t.Fatal(err)
	}
	b.answers <- "CANNOT: no"
	after := b.settled(t, e.ID)
	if v := last(&after); !v.Seen || v.State != StateFailed || len(seen) != 2 || seen[0] != nil || seen[1] == nil {
		t.Fatalf("version = %+v, pictures sent %d", v, len(seen))
	}
	if !strings.Contains(b.asked[1], "The picture is what the owner sees") || strings.Contains(b.asked[0], "The picture is") {
		t.Errorf("asked %q", b.asked)
	}
	if _, err := b.Retry(e.ID); err != nil {
		t.Fatal(err)
	}
	b.says("<p>two</p>")
	after = b.settled(t, e.ID)
	if v := last(&after); v.Seen || seen[2] != nil || strings.Contains(b.asked[2], "The picture is") || len(store.pictures) != 0 {
		t.Errorf("version = %+v", v)
	}
}
