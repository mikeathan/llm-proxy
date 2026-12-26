package persistence

import (
	"reflect"
	"testing"
	"time"

	"llm-proxy/models"
)

func TestSSHLoginStore_NoneYetThenRoundTripThenDelete(t *testing.T) {
	s := NewSSHLoginStore(t.TempDir())
	if got, err := s.Read(); err != nil || len(got) != 0 {
		t.Fatalf("no file is no answers: %v, %v", got, err)
	}
	at := time.Date(2026, 12, 26, 2, 0, 0, 0, time.UTC)
	want := []models.SSHLogin{{Device: "10.0.0.5", Port: 22, State: models.SSHLoginKeysOnly, CheckedAt: at, AttemptedAt: at, Nightly: true}}
	if err := s.Write(want); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Read(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Read(); len(got) != 0 {
		t.Errorf("deleted answers are gone: %+v", got)
	}
}
