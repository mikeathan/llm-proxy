package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/paths"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// GrantsMovedFile is the one-time notice of the move from the two old folder lists to the one list (ADR-0094). It sits in the data root
// until the owner saves the grants screen, which has shown it.
const GrantsMovedFile = "grants-moved.json"

// GrantsMoved says what the move did: the entries each workspace now holds, and the ones it dropped and why.
type GrantsMoved struct {
	Moved   []GrantsMovedEntry `json:"moved"`
	Dropped []GrantsMovedEntry `json:"dropped"`
}

// GrantsMovedEntry is one folder: the workspace it went to ("" for a global entry with no workspace to go to), its mode, and the reason when dropped.
type GrantsMovedEntry struct {
	Workspace string           `json:"workspace"`
	Path      string           `json:"path"`
	Mode      models.GrantMode `json:"mode,omitempty"`
	Reason    string           `json:"reason,omitempty"`
}

// legacy is what a settings or workspace document held in the two old lists: allowedpaths (file tools) and allowedexternalpaths (terminal).
type legacy struct {
	paths    []string
	readOnly bool
	found    bool
}

// MigrateGrants moves the old lists into the one `grantedfolders` list, once, before the stores read anything (boot calls it). A workspace's
// own entries become its grants; the global entries are copied into every workspace, because grants belong to a workspace. Mode is `read`
// where the file tools were read-only and `write` otherwise. An entry that is excluded now (the root, the home folder, the service's own
// data) is dropped and named; an entry whose folder is missing is kept, so an unmounted drive is not lost. It is idempotent: the old keys are
// gone after the first run, and an entry already in a list is not added twice.
func MigrateGrants(p paths.Paths) error {
	rules := grantRulesFor(storage.NewPathResolver(p.DataDir, "", p.MetadataDir()), nil)
	notice := GrantsMoved{Moved: []GrantsMovedEntry{}, Dropped: []GrantsMovedEntry{}}
	err := migrateGrants(p.ConfigFile(), p.MetadataDir(), rules, &notice)
	if len(notice.Moved)+len(notice.Dropped) == 0 {
		return err
	}
	logging.Warn("granted folders: the two old folder lists were moved into one list per workspace", "moved", len(notice.Moved), "dropped", len(notice.Dropped))
	data, jerr := json.MarshalIndent(notice, "", "  ")
	if jerr != nil {
		return errors.Join(err, jerr)
	}
	return errors.Join(err, storage.WriteAtomic(filepath.Join(p.DataDir, GrantsMovedFile), "grants-moved-*.tmp", data, storage.ClassConfig))
}

func migrateGrants(settingsPath, metaDir string, rules tools.GrantRules, notice *GrantsMoved) error {
	global, settings, err := readLegacy(settingsPath)
	if err != nil {
		return err
	}
	workspaces, err := migrateWorkspaces(metaDir, global, rules, notice)
	if err != nil {
		return err // the old keys stay, so the next start tries again
	}
	if !global.found {
		return nil
	}
	if workspaces == 0 {
		for _, path := range global.paths {
			notice.Dropped = append(notice.Dropped, GrantsMovedEntry{Path: path, Reason: "there was no workspace to give it to"})
		}
	}
	removeLegacy(settings)
	return writeYAML(settingsPath, settings, storage.ClassConfig)
}

// migrateWorkspaces gives every workspace its own old entries and the global ones, and says how many workspaces there are.
func migrateWorkspaces(metaDir string, global legacy, rules tools.GrantRules, notice *GrantsMoved) (int, error) {
	entries, _ := os.ReadDir(metaDir)
	workspaces := 0
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cfgPath := filepath.Join(metaDir, e.Name(), models.ConfigFilename)
		own, doc, err := readLegacy(cfgPath)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if doc == nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
			continue // no config, or an empty one: nothing to move and nothing to write
		}
		workspaces++
		if !own.found && len(global.paths) == 0 {
			continue
		}
		ro := own.readOnly || global.readOnly
		if err := writeGrants(cfgPath, doc, append(slices.Clone(own.paths), global.paths...), ro, e.Name(), rules, notice); err != nil {
			errs = append(errs, err)
		}
	}
	return workspaces, errors.Join(errs...)
}

// readLegacy parses a yaml document and reads its old lists. A missing file is not an error (nil document).
func readLegacy(path string) (legacy, *yaml.Node, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return legacy{}, nil, nil
	}
	if err != nil {
		return legacy{}, nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return legacy{}, nil, fmt.Errorf("granted folders: %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return legacy{}, &doc, nil
	}
	return legacyOf(doc.Content[0]), &doc, nil
}

// legacyOf reads the two old lists and the read-only flag from a document's root mapping.
func legacyOf(root *yaml.Node) legacy {
	g := mapGet(root, "guardrails")
	fs, term := mapGet(g, "filesystem"), mapGet(g, "terminal")
	var l legacy
	for _, list := range []*yaml.Node{mapGet(fs, "allowedpaths"), mapGet(term, "allowedexternalpaths")} {
		if list == nil {
			continue
		}
		l.found = true
		for _, n := range list.Content {
			if n.Value != "" && !slices.Contains(l.paths, n.Value) {
				l.paths = append(l.paths, n.Value)
			}
		}
	}
	if ro := mapGet(fs, "readonly"); ro != nil {
		l.readOnly = ro.Value == "true"
	}
	return l
}

func mapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func mapDelete(m *yaml.Node, key string) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = slices.Delete(m.Content, i, i+2)
			return
		}
	}
}

// mapEnsure returns the mapping under key, creating it when absent.
func mapEnsure(m *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	if n := mapGet(m, key); n != nil {
		return n
	}
	n := &yaml.Node{Kind: kind}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, n)
	return n
}

func removeLegacy(doc *yaml.Node) {
	if len(doc.Content) == 0 {
		return
	}
	g := mapGet(doc.Content[0], "guardrails")
	mapDelete(mapGet(g, "filesystem"), "allowedpaths")
	mapDelete(mapGet(g, "terminal"), "allowedexternalpaths")
}

// writeGrants puts the entries into the document's own granted_folders (keeping the ones already there), removes the old keys and saves.
// The list sits at the top of the workspace config, never in its guardrail layer: a workspace with no layer must keep using the global policy.
func writeGrants(path string, doc *yaml.Node, entries []string, readOnly bool, workspace string, rules tools.GrantRules, notice *GrantsMoved) error {
	root := doc.Content[0]
	list := mapEnsure(root, "granted_folders", yaml.SequenceNode)
	mode := models.GrantWrite
	if readOnly {
		mode = models.GrantRead
	}
	have := map[string]bool{}
	for _, item := range list.Content {
		if p := mapGet(item, "path"); p != nil {
			have[p.Value] = true
		}
	}
	for _, p := range entries {
		switch {
		case have[p]:
		case !filepath.IsAbs(p):
			notice.Dropped = append(notice.Dropped, GrantsMovedEntry{Workspace: workspace, Path: p, Reason: "it is not an absolute path"})
		case rules.Excluded(p):
			notice.Dropped = append(notice.Dropped, GrantsMovedEntry{Workspace: workspace, Path: p, Reason: "it is the system root, the home folder, or holds the service's own data or keys"})
		default:
			have[p] = true
			var item yaml.Node
			if err := item.Encode(models.FolderGrant{Path: p, Mode: mode}); err != nil {
				return err
			}
			list.Content = append(list.Content, &item)
			notice.Moved = append(notice.Moved, GrantsMovedEntry{Workspace: workspace, Path: p, Mode: mode})
		}
	}
	if len(list.Content) == 0 {
		mapDelete(root, "granted_folders")
	}
	removeLegacy(doc)
	return writeYAML(path, doc, storage.ClassUserContent)
}

func writeYAML(path string, doc *yaml.Node, class storage.FileClass) error {
	data, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return storage.WriteAtomic(path, filepath.Base(path)+".*.tmp", data, class)
}
