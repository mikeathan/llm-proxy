package models

import "time"

// MonitorMemory is what the watch over the Network module's own parts keeps between two starts of the service, by part. Without it
// every restart would give a silent part its full limit again, and a service that restarts more often than the limit would never
// notice.
type MonitorMemory struct {
	// At is about when the service last ran (at most an hour old), so days with the service off are not counted against a part.
	At    time.Time                    `json:"at,omitzero"`
	Parts map[string]MonitorPartMemory `json:"parts,omitempty"`
}

// MonitorPartMemory is one part: the last moment it was known to work (or was first seen switched on), whether it is stopped, and
// whether the operator has been told.
type MonitorPartMemory struct {
	Good    time.Time `json:"good"`
	Stopped bool      `json:"stopped,omitempty"`
	Told    bool      `json:"told,omitempty"`
}
