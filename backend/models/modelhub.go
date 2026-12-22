package models

import "time"

// ModelDownloadState is where one model download stands.
type ModelDownloadState string

const (
	// ModelDownloadQueued waits for the download before it.
	ModelDownloadQueued ModelDownloadState = "queued"
	// ModelDownloadRunning is fetching bytes.
	ModelDownloadRunning ModelDownloadState = "running"
	// ModelDownloadChecking reads back what a stopped download already holds, before it goes on.
	ModelDownloadChecking ModelDownloadState = "checking"
	// ModelDownloadStopped was paused by the owner or cut short by a restart; what it holds is kept.
	ModelDownloadStopped ModelDownloadState = "stopped"
	// ModelDownloadFailed ended with a problem the owner can read; what it holds is kept unless it was damaged.
	ModelDownloadFailed ModelDownloadState = "failed"
	// ModelDownloadDone has every file in the model folder, each checked against the publisher's checksum.
	ModelDownloadDone ModelDownloadState = "done"
)

// Valid reports whether s is one of the states.
func (s ModelDownloadState) Valid() bool {
	switch s {
	case ModelDownloadQueued, ModelDownloadRunning, ModelDownloadChecking, ModelDownloadStopped, ModelDownloadFailed, ModelDownloadDone:
		return true
	}
	return false
}

// Unfinished reports whether the download is waiting for, or using, the one worker.
func (s ModelDownloadState) Unfinished() bool {
	return s == ModelDownloadQueued || s == ModelDownloadRunning || s == ModelDownloadChecking
}

// ModelDownload is one model file (or one model split over several files) being fetched from the model hub, as it is kept between restarts.
type ModelDownload struct {
	ID string `json:"id"`
	// Repo is "owner/name" on the hub and Revision the exact commit the files are taken from, so a download that is resumed later
	// continues the same files.
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	// Label is the publisher's own name for this choice (often the quantization); it is shown, never used as the model's metadata.
	Label string `json:"label"`
	// Dir is the model folder the download was started for.
	Dir     string              `json:"dir"`
	Files   []ModelDownloadFile `json:"files"`
	Helper  bool                `json:"helper,omitempty"`
	State   ModelDownloadState  `json:"state"`
	Reason  string              `json:"reason,omitempty"`
	AddedAt time.Time           `json:"added_at"`
}

// ModelDownloadFile is one file of a download: its path in the repository, its size and its SHA-256.
type ModelDownloadFile struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}
