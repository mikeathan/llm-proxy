// Package labstore keeps the Lab's experiments on disk (ADR-0188): one folder each under the data folder, outside every workspace, so that no agent can read
// or change one. experiment.json holds everything but the code, and each finished version's page is a file beside it, so that a list reads no page.
package labstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

const (
	// DirName is the folder's name in the data folder.
	DirName    = "lab"
	recordFile = "experiment.json"
	tmpPattern = "tmp-*"
)

// idPattern is an id the Lab makes. An id becomes a folder's name, so any other is refused here too.
var idPattern = regexp.MustCompile(`^[0-9a-f]{24}$`)

var errID = errors.New("that is no experiment's id")

// Store keeps them on disk; it is what core/lab asks for.
type Store struct{ dir string }

// New is the store in a data folder. Nothing is made before the first experiment.
func New(root string) *Store { return &Store{dir: filepath.Join(root, DirName)} }

func (s *Store) folder(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", errID
	}
	return filepath.Join(s.dir, id), nil
}

func (s *Store) page(id string, version int) (string, error) {
	dir, err := s.folder(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fmt.Sprintf("v%d.html", version)), nil
}

// Load reads every experiment. A folder that is not one of the Lab's is left alone and not reported; an experiment that cannot be read stays on disk as it
// is and is named in the error.
func (s *Store) Load() ([]models.LabExperiment, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the experiments: %w", err)
	}
	var out []models.LabExperiment
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() || !idPattern.MatchString(entry.Name()) {
			continue
		}
		e, err := s.read(entry.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("experiment %s: %w", entry.Name(), err))
			continue
		}
		out = append(out, e)
	}
	return out, errors.Join(errs...)
}

func (s *Store) read(id string) (models.LabExperiment, error) {
	var e models.LabExperiment
	data, err := os.ReadFile(filepath.Join(s.dir, id, recordFile))
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return e, err
	}
	if e.ID != id || len(e.Versions) == 0 {
		return e, errors.New("it is not an experiment")
	}
	return e, nil
}

// Save writes an experiment without its code, replacing the file whole.
func (s *Store) Save(e models.LabExperiment) error {
	dir, err := s.folder(e.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return fmt.Errorf("encode an experiment: %w", err)
	}
	if err := storage.WriteAtomic(filepath.Join(dir, recordFile), tmpPattern, data, storage.ClassUserContent); err != nil {
		return fmt.Errorf("save an experiment: %w", err)
	}
	return nil
}

// Code reads the page of a version.
func (s *Store) Code(id string, version int) (string, error) {
	path, err := s.page(id, version)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read an experiment's page: %w", err)
	}
	return string(data), nil
}

// SaveCode writes the page of a version.
func (s *Store) SaveCode(id string, version int, code string) error {
	path, err := s.page(id, version)
	if err != nil {
		return err
	}
	if err := storage.WriteAtomic(path, tmpPattern, []byte(code), storage.ClassUserContent); err != nil {
		return fmt.Errorf("save an experiment's page: %w", err)
	}
	return nil
}

// DeleteCode removes the page of a version; one that never had any is no error.
func (s *Store) DeleteCode(id string, version int) error {
	path, err := s.page(id, version)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete an experiment's page: %w", err)
	}
	return nil
}

// Delete removes an experiment and all its pages.
func (s *Store) Delete(id string) error {
	dir, err := s.folder(id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("delete an experiment: %w", err)
	}
	return nil
}
