package app

import (
	"context"
	"testing"

	"llm-proxy/internal/platform/datausage"
)

// Every name the data layout documents under the data folder is described by a core kind, so the page never shows it as unknown. A new store
// under the folder appears as its own row until it is added here (datausage.Measure).
func TestCoreStoreKinds_DescribeEveryDocumentedName(t *testing.T) {
	documented := []string{"settings.yml", "registry.json", "secrets.json", "master.key", "master.key.hash", "orchestrator.db", "orchestrator.db-wal",
		"vulnindex.json", "model-downloads.json", "model-tunes.json", "lab", "dashboard.json", "topics.json", "netaudit-web-templates", ".setup-paths", "decoys.json", "identities.json", "devices.json", "profiles", "meta", "runs", "logs", "templates", "auth.json",
		attentionFile, followUpsFile, "router-history.json", "network-history.json", "ubuntu-security.json", "destination-owners.bin", "destination-places.bin"}
	for _, name := range documented {
		found := false
		for _, k := range coreStoreKinds {
			for _, n := range k.Names {
				if n == name || (len(n) > 0 && n[len(n)-1] == '*' && len(name) >= len(n)-1 && name[:len(n)-1] == n[:len(n)-1]) {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("%s is not described by any core kind", name)
		}
	}
}

// Every hosted stack's files are named as the stack's own kind, whichever stack it is: a stack missing from the loop shows its database as a bare
// file name with no owner (the Reminders stack was).
func TestStackStoreKinds_NameEveryHostedStacksFiles(t *testing.T) {
	s := &AppServices{netaudit: &netauditServices{Reminders: &stackHost{stack: remindersStack()}}}
	kinds, _ := s.stackStoreKinds(context.Background())
	for _, k := range kinds {
		if k.Owner == "reminders" && len(k.Names) == 1 && k.Names[0] == "reminders.db" {
			return
		}
	}
	t.Fatalf("no kind names reminders.db for the Reminders stack: %+v", kinds)
}

// A stack's file is shown by the title the stack gives it, not its file name.
func TestStackStoreKinds_UseTheStacksTitle(t *testing.T) {
	s := &AppServices{netaudit: &netauditServices{Reminders: &stackHost{stack: remindersStack()}}}
	kinds, _ := s.stackStoreKinds(context.Background())
	for _, k := range kinds {
		if k.Names[0] == "reminders.db" && k.Title != "reminders.db" && k.Title != "" {
			return
		}
	}
	t.Fatalf("reminders.db has no title of its own: %+v", kinds)
}

// The workspaces folder is one row, the people's, never also a file nobody described; its size is still in the total.
func TestWithoutWorkspaces(t *testing.T) {
	rows := []datausage.Row{{ID: "settings"}, {ID: "other:workspaces", Bytes: 5}}
	kept, inside := withoutWorkspaces(rows, "/data", "/data/workspaces")
	if !inside || len(kept) != 1 || kept[0].ID != "settings" {
		t.Errorf("a workspaces folder in the data folder leaves the rows: %+v %v", kept, inside)
	}
	if kept, inside := withoutWorkspaces(rows, "/data", "/elsewhere/workspaces"); inside || len(kept) != 2 {
		t.Errorf("a workspaces folder elsewhere changes nothing: %+v %v", kept, inside)
	}
	if kept, inside := withoutWorkspaces(rows, "/data", ""); inside || len(kept) != 2 {
		t.Errorf("no workspaces folder changes nothing: %+v %v", kept, inside)
	}
}

func TestLevelWord(t *testing.T) {
	if levelWord(0) != datausage.LevelOK || levelWord(1) != datausage.LevelLow || levelWord(2) != datausage.LevelCritical {
		t.Error("levels")
	}
}
