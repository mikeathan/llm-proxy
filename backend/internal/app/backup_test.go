package app

import (
	"path/filepath"
	"testing"

	"llm-proxy/internal/platform/backup"
	"llm-proxy/models"
)

// TestBackupPolicy: a backup never carries keys, sign-in or the server's markers, skips what the service makes again,
// and keeps what a person made and set, the stacks' files included.
func TestBackupPolicy(t *testing.T) {
	root := t.TempDir()
	p := backupPolicy(root, filepath.Join(root, "workspaces"))
	for _, name := range []string{
		models.SecretsFilename, models.MasterKeyFilename, models.MasterKeyHashFilename, authFileName, serverMarkerFile, "lockdown.json",
		"runs", "logs", "vulnindex.json", "model-downloads.json", "templates", "workspaces", backup.PendingDir, backup.PreviousDir, "orchestrator.db-wal", "places-map.db", "places-map.db-wal",
	} {
		if p.Includes(name) {
			t.Errorf("a backup includes %q", name)
		}
	}
	for _, name := range []string{
		models.SettingsFilename, models.RegistryFilename, "orchestrator.db", "meta", "profiles", "dashboard.json", "devices.json",
		"model-tunes.json", "lab", "reminders.db", "newsroom.json", "places.json",
	} {
		if !p.Includes(name) {
			t.Errorf("a backup leaves out %q", name)
		}
	}
	if outside := backupPolicy(root, "/elsewhere/workspaces"); !outside.Includes("workspaces") {
		t.Error("a folder named workspaces is left out even though the workspaces live elsewhere")
	}
}
