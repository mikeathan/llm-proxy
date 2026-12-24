package persistence

import (
	"testing"
	"time"

	"llm-proxy/models"
)

// A measurement read back after a restart must still belong to the same file, or everything would be measured again.
func TestModelTuneStore_TheSubjectSurvivesTheFile(t *testing.T) {
	s := NewModelTuneStore(t.TempDir())
	subject := models.TuneSubject{Path: "/m.gguf", SizeBytes: 7, ModTime: time.Now(), Computer: "c", Build: "b"}
	in := models.ModelTunes{
		Tunes:        []models.ModelTune{{Model: "qwen", State: models.ModelTuneWaiting, Subject: subject}},
		Measurements: []models.TuneMeasurement{{Model: "qwen", Subject: subject, Args: []string{}, Points: []models.TunePoint{{Seconds: 2}}}},
	}
	if err := s.Write(in); err != nil {
		t.Fatal(err)
	}
	got, err := s.Read()
	if err != nil || len(got.Tunes) != 1 || !got.Tunes[0].Subject.Equal(subject) || !got.Measurements[0].Subject.Equal(subject) || got.Measurements[0].Seconds() != 2 {
		t.Fatalf("read back %+v, %v", got, err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Read(); err != nil || len(got.Tunes) != 0 {
		t.Fatalf("after Delete %+v, %v", got, err)
	}
}
