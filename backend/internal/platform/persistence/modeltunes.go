package persistence

import "llm-proxy/models"

// modelTunesFileName holds the tunes of local models and their measurements, one file in the application's data folder.
const modelTunesFileName = "model-tunes.json"

// ModelTuneStore keeps them in one file, so a tune goes on after a restart and nothing is measured twice.
type ModelTuneStore struct {
	file rootFile[models.ModelTunes]
}

func NewModelTuneStore(dir string) *ModelTuneStore {
	return &ModelTuneStore{file: newRootFile[models.ModelTunes](dir, modelTunesFileName, "model tunes")}
}

// Read returns them. A missing file is none; an undecodable one is quarantined and reported as an error.
func (s *ModelTuneStore) Read() (models.ModelTunes, error) { return s.file.read() }

// Write replaces the file atomically.
func (s *ModelTuneStore) Write(tunes models.ModelTunes) error { return s.file.write(tunes) }

// Delete removes the file and any copy set aside as corrupt.
func (s *ModelTuneStore) Delete() error { return s.file.remove() }
