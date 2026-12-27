package lab

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"slices"
)

// The picture of a version (ADR-0206): taken in the owner's browser out of the closed frame, small, for the list. Its page was written by a model, so what is
// sent is read as points and written anew here: nothing but a picture is kept.

const (
	// MaxPictureBytes is the most that is read of a picture that is sent; the page sends some 20 KB.
	MaxPictureBytes = 256 << 10
	maxPictureSide  = 640
	// maxShownSide is the most of a picture that goes to the model with a change.
	maxShownSide   = 1280
	pictureQuality = 82
)

// cleanPicture is a JPEG no larger than side, written anew from its points.
func cleanPicture(sent []byte, side int) ([]byte, error) {
	if len(sent) > MaxPictureBytes {
		return nil, ErrPicture
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(sent))
	if err != nil || size.Width < 1 || size.Height < 1 || size.Width > side || size.Height > side {
		return nil, ErrPicture
	}
	points, err := jpeg.Decode(bytes.NewReader(sent))
	if err != nil {
		return nil, ErrPicture
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, points, &jpeg.Options{Quality: pictureQuality}); err != nil {
		return nil, fmt.Errorf("write a picture: %w", err)
	}
	return out.Bytes(), nil
}

// SavePicture keeps the picture of a finished version, in place of the one there was. The experiment does not move in the list for it.
func (s *Service) SavePicture(id string, version int, sent []byte) error {
	picture, err := cleanPicture(sent, maxPictureSide)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return ErrNotFound
	}
	i := slices.IndexFunc(e.Versions, func(v Version) bool { return v.N == version && v.State == StateReady })
	if i < 0 {
		return ErrVersion
	}
	if err := s.cfg.Store.SavePicture(id, version, picture); err != nil {
		return err
	}
	if e.Versions[i].Picture {
		return nil
	}
	next := clone(e)
	next.Versions[i].Picture = true
	if err := s.cfg.Store.Save(next); err != nil {
		return err
	}
	s.all[id] = &next
	return nil
}

// Picture is the picture of a version, a JPEG.
func (s *Service) Picture(id string, version int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return nil, ErrNotFound
	}
	if v, _ := versionOf(e, version); !v.Picture {
		return nil, ErrVersion
	}
	return s.cfg.Store.Picture(id, version)
}
