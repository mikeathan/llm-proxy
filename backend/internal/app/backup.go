package app

import (
	"context"
	"io"
	"path/filepath"
	"slices"

	"llm-proxy/internal/buildinfo"
	"llm-proxy/internal/platform/backup"
	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

// Backup and restore of the data folder (plan cross-cutting/service-review-backlog, phase 8). A backup holds what a
// person made and set; it leaves out the keys and the sign-in (a backup is a file that travels, and the keys are useless
// without the master key it must never carry), the server's own markers, and what the service makes again by itself:
// logs, run history, downloaded tables and files no version reads.

// backupSkippedKinds are the data kinds (coreStoreKinds) a backup leaves out whole. The list of model downloads is
// one: its files are not in the backup, and restoring it would start fetching them again.
var backupSkippedKinds = []string{"runs", "logs", "downloads", "model-downloads", "legacy", "grants-moved"}

// backupSkippedFiles are the single files it leaves out: keys, sign-in, and markers of this running server.
var backupSkippedFiles = []string{
	models.SecretsFilename, models.SecretsSetAsidePrefix + "*", models.MasterKeyFilename, models.MasterKeyHashFilename,
	authFileName, serverMarkerFile, "lockdown.json",
	placesMapFile + "*", // the map kept on this computer: up to gigabytes, and all of it can be fetched again
}

// restoreLimits bound an upload: the compressed body, what it unpacks to, and its number of entries.
var (
	maxRestoreUpload = units.GiB(2)
	restoreLimits    = backup.Limits{MaxFileBytes: units.GiB(4), MaxTotalBytes: units.GiB(8), MaxEntries: 200_000}
)

// backupPolicy is the data folder and what a backup of it leaves out. A workspaces folder inside the data folder is
// left out too: it holds the people's own files, which can be large, and the page says to copy it separately.
func backupPolicy(root, workspaces string) backup.Policy {
	out := slices.Clone(backupSkippedFiles)
	for _, k := range coreStoreKinds {
		if slices.Contains(backupSkippedKinds, k.ID) {
			out = append(out, k.Names...)
		}
	}
	if workspaces != "" && filepath.Clean(filepath.Dir(workspaces)) == filepath.Clean(root) {
		out = append(out, filepath.Base(workspaces))
	}
	return backup.Policy{Root: root, Exclude: out}
}

func (s *AppServices) backupPolicy() backup.Policy {
	return backupPolicy(s.AppCtx.RootDir(), s.AppCtx.WorkspacesDir())
}

// writeBackup streams a backup of the data folder; version names the program that made it.
func (s *AppServices) writeBackup(version string) func(ctx context.Context, w io.Writer) error {
	return func(ctx context.Context, w io.Writer) error { return backup.Write(ctx, w, s.backupPolicy(), version) }
}

// stageRestore unpacks and checks an upload; the next start puts it in place.
func (s *AppServices) stageRestore(ctx context.Context, r io.Reader) (backup.Summary, error) {
	return backup.Stage(ctx, r, s.backupPolicy(), restoreLimits)
}

func (s *AppServices) pendingRestore() (backup.Summary, bool) {
	return backup.Pending(s.AppCtx.RootDir())
}

func (s *AppServices) cancelRestore() error { return backup.CancelPending(s.AppCtx.RootDir()) }

// buildVersion names the running program in a backup's manifest; a build without its identity says so.
func buildVersion(info *buildinfo.Info) string {
	if info == nil {
		return unknownVersion
	}
	return info.Version
}

const unknownVersion = "unknown"
