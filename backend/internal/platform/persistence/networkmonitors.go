package persistence

import "llm-proxy/models"

// networkMonitorsFileName is what the watch over the Network module's own parts remembers between restarts, in the application's
// data folder: it is about this computer, not a workspace.
const networkMonitorsFileName = "network-monitors.json"

// NetworkMonitorStore keeps that memory in one file.
type NetworkMonitorStore struct {
	file rootFile[models.MonitorMemory]
}

// NewNetworkMonitorStore keeps the memory in dir. Nothing is read or created until Read or Write.
func NewNetworkMonitorStore(dir string) *NetworkMonitorStore {
	return &NetworkMonitorStore{file: newRootFile[models.MonitorMemory](dir, networkMonitorsFileName, "network monitor state")}
}

// Read returns the memory; a missing file is an empty one.
func (s *NetworkMonitorStore) Read() (models.MonitorMemory, error) { return s.file.read() }

// Write replaces the memory atomically.
func (s *NetworkMonitorStore) Write(m models.MonitorMemory) error { return s.file.write(m) }

// Delete removes the memory (a factory reset clears it).
func (s *NetworkMonitorStore) Delete() error { return s.file.remove() }
