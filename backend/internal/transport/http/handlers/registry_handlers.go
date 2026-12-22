package handlers

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"llm-proxy/internal/core/llm/metadata"
	"llm-proxy/internal/core/modelhub"
	"llm-proxy/models"
)

// discoverModelFiles lists the GGUF files under modelDir that are not yet registered in current.
func discoverModelFiles(ctx context.Context, modelDir string, current []models.ModelConfig) []adminAvailableModel {
	return withoutRegistered(scanModelFiles(ctx, modelDir), current)
}

// withoutRegistered drops the files that are already a registered model: by path, or by name for a model whose path is not known. A name
// alone says too little otherwise: two quantizations of one model carry the same name, and the second would never be offered.
func withoutRegistered(files []adminAvailableModel, current []models.ModelConfig) []adminAvailableModel {
	seenNames := make(map[string]struct{}, len(current))
	seenPaths := make(map[string]struct{}, len(current))
	for _, m := range current {
		if m.Path != "" {
			seenPaths[m.Path] = struct{}{}
		} else {
			seenNames[m.Name] = struct{}{}
		}
	}
	var out []adminAvailableModel
	for _, f := range files {
		_, byPath := seenPaths[f.ResolvedPath]
		_, byName := seenNames[f.Name]
		if !byPath && !byName {
			out = append(out, f)
		}
	}
	return out
}

// scanModelFiles finds every GGUF file under modelDir, in any subfolder, extracting metadata via native GGUF header parsing
// (fast, header-only). A model split over several files is one entry, its first file, with the size of all of them: llama.cpp is started
// on the first and finds the others itself.
func scanModelFiles(ctx context.Context, modelDir string) []adminAvailableModel {
	if modelDir == "" {
		return nil
	}

	if info, err := os.Stat(modelDir); err != nil || !info.IsDir() {
		return nil
	}

	scanner := metadata.NewGGUFScanner()
	var found []adminAvailableModel
	_ = filepath.WalkDir(modelDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || strings.ToLower(filepath.Ext(d.Name())) != ggufExt {
			return nil
		}
		if _, first, split := modelhub.SplitPart(d.Name()); split && !first && hasFirstPart(path) {
			return nil
		}
		found = append(found, describeModelFile(ctx, scanner, path))
		return nil
	})

	sort.Slice(found, func(i, j int) bool {
		return found[i].Name < found[j].Name
	})

	return found
}

const ggufExt = ".gguf"

// describeModelFile reads what a GGUF file says about itself. A file that cannot be read keeps its file name as its name.
func describeModelFile(ctx context.Context, scanner *metadata.GGUFScanner, path string) adminAvailableModel {
	filename := filepath.Base(path)
	meta, err := scanner.Scan(ctx, path)
	if err != nil {
		meta.Name = strings.TrimSuffix(filename, filepath.Ext(filename))
	}
	var size int64
	for _, p := range partsOf(path) {
		if info, err := os.Stat(p); err == nil {
			size += info.Size()
		}
	}
	return adminAvailableModel{Name: meta.Name, Filename: filename, ResolvedPath: path, SizeBytes: size, Metadata: meta}
}

// partsOf is the file itself, or every file of a split model beside it.
func partsOf(path string) []string {
	base, _, split := modelhub.SplitPart(filepath.Base(path))
	if !split {
		return []string{path}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return []string{path}
	}
	var parts []string
	for _, e := range entries {
		if other, _, ok := modelhub.SplitPart(e.Name()); ok && other == base {
			parts = append(parts, filepath.Join(filepath.Dir(path), e.Name()))
		}
	}
	return parts
}

// hasFirstPart reports whether the first file of the split model path belongs to is there; without it the others are listed as they are.
func hasFirstPart(path string) bool {
	return slices.ContainsFunc(partsOf(path), func(p string) bool {
		_, first, _ := modelhub.SplitPart(filepath.Base(p))
		return first
	})
}

func nextAvailablePort(modelsList []models.ModelConfig, activePort int) int {
	if activePort != 0 {
		return activePort
	}
	port := 8081
	for _, m := range modelsList {
		if m.Port >= port {
			port = m.Port + 1
		}
	}
	return port
}
