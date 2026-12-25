package app

import (
	"cmp"
	"context"
	"path/filepath"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/platform/backup"
	"llm-proxy/internal/platform/datausage"
	"llm-proxy/internal/platform/hostwatch"
	"llm-proxy/internal/platform/labstore"
	"llm-proxy/internal/platform/sizewatch"
	"llm-proxy/models"
)

// The data management page (plan cross-cutting/data-management-page.md, D1 and D2): every top-level entry of the data folder as one row of
// its kind, the stacks' files with what each stack says of them, the workspace folders as a size only, and the volume's free space. The report
// only reads; deleting stays where it was (the Clean words point there), except that the Newsroom file's two clear buttons call the Newsroom's own routes.

// coreStoreKinds names the core's own stores under the data folder, by what they are for. Anything else under the folder is listed under its
// own name (datausage.Measure), so a new store cannot hide.
var coreStoreKinds = []datausage.Kind{
	{ID: "settings", Title: "Settings, keys and sign-in", Owner: "core", Clean: "A factory reset puts the settings, the registry, the secrets and the key back to their defaults (Settings → Safety → Limits & reset).",
		Names: []string{"settings.yml", "registry.json", "secrets.json", models.SecretsSetAsidePrefix + "*", "master.key", "master.key.hash", "auth.json", "server.json", "lockdown.json"}},
	{ID: "model-stats", Title: "Model use counts", Owner: "core", Names: []string{"model-stats.json"}},
	{ID: "model-downloads", Title: "List of model downloads", Owner: "core", Names: []string{"model-downloads.json"},
		Clean: "Clear finished, or cancel a download, on Models → Find models. The models themselves are in your model folder, not here."},
	{ID: "model-tunes", Title: "Model tunes and their measurements", Owner: "core", Names: []string{"model-tunes.json"},
		Clean: "A factory reset removes them (Settings → Safety → Limits & reset)."},
	{ID: "lab", Title: "Your experiments", Owner: "core", Names: []string{labstore.DirName},
		Clean: "Delete one, or all of them, on the dashboard's Lab board. Clear runtime data leaves them; a factory reset removes them."},
	{ID: "database", Title: "Memory and ledger database", Owner: "core", Names: []string{"orchestrator.db*"}},
	{ID: "meta", Title: "Conversations and workspace state", Owner: "core", Names: []string{"meta"},
		Clean: "Delete a conversation from its menu; Clear runtime data removes every conversation (Settings → Safety → Limits & reset)."},
	{ID: "runs", Title: "Run history and recordings", Owner: "core", Names: []string{"runs"},
		Clean: "Delete a run on Activity or a recording on Recordings; Clear runtime data removes them all (Settings → Safety → Limits & reset)."},
	{ID: "logs", Title: "Logs", Owner: "core", Names: []string{"logs"}, Clean: "Clear runtime data (Settings → Safety → Limits & reset)."},
	{ID: "profiles", Title: "Your prompt profiles", Owner: "core", Names: []string{"profiles"}},
	{ID: "downloads", Title: "Downloaded data tables", Owner: "core", Clean: "Most can be removed on Network → Settings → Data.",
		Names: []string{"vulnindex.json", "ubuntu-security.json", "destination-owners.bin", "destination-places.bin", "known-bad-names.json"}},
	{ID: "network", Title: "Network module records", Owner: "core", Clean: "A factory reset removes the device list, the fingerprints and the decoy record (Settings → Safety → Limits & reset).",
		Names: []string{"devices.json", "device-*", "identities.json", "decoys.json", "nearby.json", "phone-home.json", "router-history.json",
			"hostwatch.json", "footprint-results.json", "testssl.json", "network-*"}},
	{ID: "dashboard", Title: "Dashboard boards", Owner: "core", Names: []string{"dashboard.json"}},
	{ID: "attention", Title: "Messages held for the digest", Owner: "core", Names: []string{attentionFile}},
	{ID: "follow-ups", Title: "The assistant's notes to itself", Owner: "core", Names: []string{followUpsFile}},
	{ID: "grants-moved", Title: "Notice of the folder-list move", Owner: "core", Names: []string{GrantsMovedFile},
		Clean: "Shown on a workspace's Settings until you save its folders; it can be deleted."},
	{ID: "restore", Title: "Restore from a backup", Owner: "core", Names: []string{backup.PendingDir, backup.PreviousDir},
		Clean: "An upload waits here for the restart that puts it in place; after that, this holds what the last restore replaced until the next one. It can be deleted once the restored data looks right."},
	// Left behind by older versions and read by nothing now: the playbook folder, the Newsroom's first topics file (replaced by watches.json),
	// the web-check templates (the nuclei checks were removed, v0.51.0) and the setup script's old saved choices (setup.sh keeps them outside this folder).
	{ID: "legacy", Title: "Old files no version reads now; they can be deleted", Owner: "core", Names: []string{"templates", "topics.json", "netaudit-web-templates", ".setup-paths"}},
}

// storageSizes measures folders at most once a minute.
var storageSizes = sizewatch.NewCache(0)

// StorageReport is the data management page's report.
func (s *AppServices) StorageReport(ctx context.Context) (datausage.Report, error) {
	root := s.AppCtx.RootDir()
	now := time.Now()
	kinds, uses := s.stackStoreKinds(ctx)
	rows, err := datausage.Measure(root, append(kinds, coreStoreKinds...), storageSizes.Bytes, now)
	if err != nil {
		return datausage.Report{}, err
	}
	withStackUse(rows, uses)
	ws := s.AppCtx.WorkspacesDir()
	rows, inside := withoutWorkspaces(rows, root, ws)
	r := datausage.Report{Root: root, Rows: rows, Total: datausage.Total(rows), Level: datausage.LevelUnknown}
	if ws != "" {
		r.Workspaces = &datausage.Row{ID: "workspaces", Title: "Workspaces", Owner: "people", Entries: []string{ws}, Bytes: storageSizes.Bytes(ws, now), Described: true}
		if inside {
			r.Total += r.Workspaces.Bytes // the folder sits in the data folder, so it is part of what the folder holds
		}
	}
	if free, size, err := hostwatch.VolumeSpace(root); err == nil {
		r.Free, r.Size, r.Level = free, size, levelWord(hostwatch.DiskLevel(free, size))
	}
	return r, nil
}

// withoutWorkspaces takes the workspaces folder out of the rows when it sits directly in the data folder: it is shown once, as the people's row, not
// again as a file nobody described. inside says it was there, so the total still counts it.
func withoutWorkspaces(rows []datausage.Row, root, ws string) ([]datausage.Row, bool) {
	if ws == "" || filepath.Clean(filepath.Dir(ws)) != filepath.Clean(root) {
		return rows, false
	}
	name := filepath.Base(ws)
	kept := make([]datausage.Row, 0, len(rows))
	for _, r := range rows {
		if r.ID != "other:"+name {
			kept = append(kept, r)
		}
	}
	return kept, len(kept) != len(rows)
}

func levelWord(l int) string {
	switch l {
	case hostwatch.DiskCritical:
		return datausage.LevelCritical
	case hostwatch.DiskLow:
		return datausage.LevelLow
	}
	return datausage.LevelOK
}

// stackStoreKinds names each hosted stack's files (Manifest.Storage) as a kind of its own, titled as the stack words it (Manifest.StorageTitles), and collects what the stacks that report their
// storage say of each file (stacksdk.StorageReporter), keyed by file name. A stack that cannot answer still has its files named.
func (s *AppServices) stackStoreKinds(ctx context.Context) ([]datausage.Kind, map[string]stacksdk.StorageUse) {
	var kinds []datausage.Kind
	uses := map[string]stacksdk.StorageUse{}
	if s.netaudit == nil {
		return nil, uses
	}
	for _, h := range s.netaudit.hosts() {
		m := h.stack.Manifest()
		for _, f := range m.Storage {
			kinds = append(kinds, datausage.Kind{ID: "stack:" + m.ID + ":" + f, Title: cmp.Or(m.StorageTitles[f], f), Owner: m.ID, Names: []string{f}})
		}
		rep, ok := h.stack.(stacksdk.StorageReporter)
		if !ok {
			continue
		}
		list, err := rep.StorageUse(ctx)
		if err != nil {
			continue
		}
		for _, u := range list {
			uses[u.File] = u
		}
	}
	return kinds, uses
}

// withStackUse adds a stack's own words about a file (its cap, records, oldest record and how long it keeps one) to the file's row.
func withStackUse(rows []datausage.Row, uses map[string]stacksdk.StorageUse) {
	for i := range rows {
		if len(rows[i].Entries) != 1 {
			continue
		}
		if u, ok := uses[rows[i].Entries[0]]; ok {
			rows[i].CapBytes, rows[i].Records, rows[i].Oldest, rows[i].KeepFor = u.CapBytes, u.Rows, u.Oldest, u.KeepFor
		}
	}
}
