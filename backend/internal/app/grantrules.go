package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// grantRulesFor are the places no granted folder may reach (ADR-0094): the home folder itself, and the service's own settings, secrets,
// keys, database, profiles, run recordings, logs and per-workspace metadata. The data root as a whole is not listed: a workspace folder may sit inside it, so
// the files are named one by one and a folder that holds any of them is refused all the same.
// machineHomes are the home folders of the service's own user and of every person account on this computer (passwd, UID 1000 and up). The
// service on a server runs as its own user, so os.UserHomeDir alone would protect the wrong home and leave the owner's keys grantable.
func machineHomes() []string {
	var homes []string
	if h, err := os.UserHomeDir(); err == nil {
		homes = append(homes, h)
	}
	if data, err := os.ReadFile("/etc/passwd"); err == nil {
		homes = append(homes, passwdHomes(string(data))...)
	}
	return homes
}

// passwdHomes lists the absolute home folders of person accounts in passwd text: UID 1000 to 59999 (system accounts and "nobody" are out).
func passwdHomes(data string) []string {
	var out []string
	for _, line := range strings.Split(data, "\n") {
		f := strings.Split(line, ":")
		if len(f) < 6 {
			continue
		}
		uid, err := strconv.Atoi(f[2])
		if err != nil || uid < 1000 || uid >= 60000 || !filepath.IsAbs(f[5]) {
			continue
		}
		out = append(out, f[5])
	}
	return out
}

func grantRulesFor(r storage.Resolver, blocked []string) tools.GrantRules {
	homes := machineHomes()
	root := r.RootDir()
	protected := []string{r.MetadataRoot(), filepath.Join(root, "profiles"), filepath.Join(root, "runs"), filepath.Join(root, "logs")}
	for _, name := range []string{
		models.SettingsFilename, models.RegistryFilename, models.SecretsFilename, models.SystemConfigFilename,
		models.MasterKeyFilename, models.MasterKeyHashFilename, "orchestrator.db", "orchestrator.db-wal", "orchestrator.db-shm",
	} {
		protected = append(protected, filepath.Join(root, name))
	}
	return tools.GrantRules{Homes: homes, Protected: protected, BlockedNames: blocked}
}
