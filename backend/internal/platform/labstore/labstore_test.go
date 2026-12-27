package labstore

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"llm-proxy/models"
)

const (
	id    = "0123456789abcdef01234567"
	other = "fedcba9876543210fedcba98"
)

func experiment(id string) models.LabExperiment {
	at := time.Unix(1000, 0).UTC()
	return models.LabExperiment{ID: id, Title: "a globe", Pinned: true, CreatedAt: at, UpdatedAt: at, Versions: []models.LabVersion{
		{N: 1, Request: "a globe", State: models.LabReady, At: at}, {N: 2, From: 1, Fix: &models.LabFault{Name: "TypeError", Line: 3}, State: models.LabFailed, At: at, Sentence: "no"}}}
}

func TestStore_WhatIsSavedIsReadBack(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	if got, err := s.Load(); err != nil || len(got) != 0 {
		t.Fatalf("with no folder: %v, %v", got, err)
	}
	want := experiment(id)
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCode(id, 1, "<p>x</p>"); err != nil {
		t.Fatal(err)
	}
	got, err := New(root).Load()
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("%+v, %v", got, err)
	}
	if code, err := s.Code(id, 1); err != nil || code != "<p>x</p>" {
		t.Errorf("%q, %v", code, err)
	}
	if _, err := s.Code(id, 2); err == nil {
		t.Error("a page that is not there was read")
	}
	if err := s.SavePicture(id, 1, []byte("jpg")); err != nil {
		t.Fatal(err)
	}
	if data, err := s.Picture(id, 1); err != nil || string(data) != "jpg" {
		t.Errorf("%q, %v", data, err)
	}
	if err := s.DeleteCode(id, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Picture(id, 1); err == nil {
		t.Error("the picture of a version that was deleted is still there")
	}
	if err := s.DeleteCode(id, 2); err != nil {
		t.Errorf("a page that is not there: %v", err)
	}
	if err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(root, DirName)); len(left) != 0 {
		t.Errorf("%d entries are left", len(left))
	}
}

func TestStore_OneThatCannotBeReadHidesNoOther(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	if err := s.Save(experiment(id)); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{other: "{", "notes": "{}"} {
		dir := filepath.Join(root, DirName, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, recordFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Load()
	if err == nil || len(got) != 1 || got[0].ID != id {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, DirName, other, recordFile)); err != nil {
		t.Errorf("the unreadable one was touched: %v", err)
	}
}

func TestStore_AnIdNeverLeavesTheFolder(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	keep := filepath.Join(root, "settings.yml")
	if err := os.WriteFile(keep, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "..", "../..", ".", "a/b", id + "/..", "0123456789ABCDEF01234567"} {
		e := experiment(bad)
		if s.Save(e) == nil || s.SaveCode(bad, 1, "x") == nil || s.Delete(bad) == nil || s.DeleteCode(bad, 1) == nil {
			t.Errorf("%q was taken", bad)
		}
		if _, err := s.Code(bad, 1); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error(err)
	}
}
