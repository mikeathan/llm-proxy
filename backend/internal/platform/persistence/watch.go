package persistence

// A "watch" trigger remembers what it last saw as a fingerprint (a hash, never the page), in the workspace's metadata folder beside the seen ledgers, outside
// the agent's jail: a run cannot edit what the trigger compares against.
const (
	watchDirName = "watch"
	watchLabel   = "watch baseline"
)

type watchBaseline struct {
	Hash string `json:"hash"`
}

func (m *WorkspaceManager) watchPath(workspaceID, automation string) string {
	return m.automationFilePath(workspaceID, watchDirName, automation, ".json")
}

// ReadWatchHash returns the fingerprint a watch trigger last stored; "" when there is none yet (the first look only stores one).
func (m *WorkspaceManager) ReadWatchHash(workspaceID, automation string) (string, error) {
	b, err := readJSONFile[watchBaseline](m.watchPath(workspaceID, automation), watchLabel)
	return b.Hash, err
}

// WriteWatchHash replaces the stored fingerprint atomically.
func (m *WorkspaceManager) WriteWatchHash(workspaceID, automation, hash string) error {
	return writeJSONFile(m.watchPath(workspaceID, automation), "watch-*.json.tmp", watchLabel, watchBaseline{Hash: hash})
}
