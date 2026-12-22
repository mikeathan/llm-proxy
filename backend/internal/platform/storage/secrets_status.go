package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/paths"
	"llm-proxy/models"
)

// setAsideStamp names a set-aside file by the moment it was made; the fraction keeps two in one second apart.
const setAsideStamp = "20060102-150405.000"

// toolGroup is the group SetSecret files a tool's own secret under; its entries are named category:provider.
const toolGroup = "tools"

// Status says whether the saved keys can be read, where the master key comes from and what is stored. It never holds a
// value, not even a masked one.
func (b *SecretStore) Status() models.SecretsStatus {
	data, err := b.view()
	st := models.SecretsStatus{State: models.SecretsOK, KeySource: models.MasterKeyFromFile, Stored: storedNames(data.ProviderKeys)}
	if os.Getenv(paths.EnvMasterKey) != "" {
		st.KeySource = models.MasterKeyFromEnvironment
	}
	switch {
	case err != nil:
		st.State = models.SecretsUnreadable
	case data.Version > models.SecretVersionCurrent:
		st.State = models.SecretsNewer
	}
	st.SetAside = setAsideFiles(filepath.Dir(b.store.Path()))
	return st
}

func storedNames(groups map[string][]models.SecretEntry) []models.StoredSecret {
	out := []models.StoredSecret{}
	for group, entries := range groups {
		if group == toolGroup {
			for _, e := range entries {
				out = append(out, models.StoredSecret{Name: e.ID, Count: 1})
			}
			continue
		}
		if len(entries) > 0 {
			out = append(out, models.StoredSecret{Name: group, Provider: true, Count: len(entries)})
		}
	}
	slices.SortFunc(out, func(a, c models.StoredSecret) int { return strings.Compare(a.Name, c.Name) })
	return out
}

// StartAgain makes an empty store in place of one that cannot be read or changed, and returns the name of the file the
// old one was copied to. The copy comes first and must succeed: with the right master key it is still readable. A store
// that works is refused, so a stale page can never empty it.
func (b *SecretStore) StartAgain() (string, error) {
	var kept string
	err := b.store.Update(func(edata *models.EncryptedSecretData) error {
		if _, err := b.open(*edata); err == nil && edata.Version <= models.SecretVersionCurrent {
			return models.ErrSecretsReadable
		}
		name, err := setAside(b.store.Path())
		if err != nil {
			return fmt.Errorf("the old keys could not be copied aside, so nothing was changed: %w", err)
		}
		kept = name
		return b.seal(edata, map[string][]models.SecretEntry{})
	})
	if err != nil {
		return "", err
	}
	logging.Warn("the unreadable keys were set aside and an empty store was started", "file", kept)
	return kept, nil
}

// setAside copies the file beside itself under a new name, readable by the service only, and returns that name.
func setAside(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	name := models.SecretsSetAsidePrefix + "-" + time.Now().UTC().Format(setAsideStamp)
	dest := filepath.Join(filepath.Dir(path), name)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s already exists", name)
	}
	return name, WriteAtomic(dest, name+".*.tmp", data, ClassSecret)
}

func setAsideFiles(dir string) []string {
	found, _ := filepath.Glob(filepath.Join(dir, models.SecretsSetAsidePrefix+"-*")) // the pattern is a constant
	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, filepath.Base(f))
	}
	return out
}

// removeSetAside deletes the set-aside files: after a factory reset the keys in them must be gone too.
func removeSetAside(dir string) error {
	var errs []error
	for _, name := range setAsideFiles(dir) {
		errs = append(errs, os.Remove(filepath.Join(dir, name)))
	}
	return errors.Join(errs...)
}
