package app

import (
	"os"
	"path/filepath"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// grantRulesFor are the places no granted folder may reach (ADR-0094): the home folder itself, and the service's own settings, secrets,
// keys, database, profiles, run recordings, logs and per-workspace metadata. The data root as a whole is not listed: a workspace folder may sit inside it, so
// the files are named one by one and a folder that holds any of them is refused all the same.
func grantRulesFor(r storage.Resolver, blocked []string) tools.GrantRules {
	home, _ := os.UserHomeDir()
	root := r.RootDir()
	protected := []string{r.MetadataRoot(), filepath.Join(root, "profiles"), filepath.Join(root, "runs"), filepath.Join(root, "logs")}
	for _, name := range []string{
		models.SettingsFilename, models.RegistryFilename, models.SecretsFilename, models.SystemConfigFilename,
		models.MasterKeyFilename, models.MasterKeyHashFilename, "orchestrator.db", "orchestrator.db-wal", "orchestrator.db-shm",
	} {
		protected = append(protected, filepath.Join(root, name))
	}
	return tools.GrantRules{Home: home, Protected: protected, BlockedNames: blocked}
}
