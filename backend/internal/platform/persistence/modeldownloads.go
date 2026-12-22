package persistence

import "llm-proxy/models"

// modelDownloadsFileName holds the list of model downloads, one file in the application's data folder.
const modelDownloadsFileName = "model-downloads.json"

// ModelDownloadStore keeps the list of model downloads in one file, so a download cut short by a restart can be resumed.
type ModelDownloadStore struct {
	file rootFile[[]models.ModelDownload]
}

func NewModelDownloadStore(dir string) *ModelDownloadStore {
	return &ModelDownloadStore{file: newRootFile[[]models.ModelDownload](dir, modelDownloadsFileName, "list of model downloads")}
}

// Read returns the list. A missing file is an empty list; an undecodable one is quarantined and reported as an error.
func (s *ModelDownloadStore) Read() ([]models.ModelDownload, error) { return s.file.read() }

// Write replaces the list atomically.
func (s *ModelDownloadStore) Write(list []models.ModelDownload) error { return s.file.write(list) }

// Delete removes the file and any copy set aside as corrupt.
func (s *ModelDownloadStore) Delete() error { return s.file.remove() }
