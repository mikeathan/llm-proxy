package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"llm-proxy/internal/platform/paths"
	"llm-proxy/internal/platform/secretcrypto"
	"llm-proxy/models"
)

// storeWithForeignSecrets is a store whose file was sealed with another master key.
func storeWithForeignSecrets(t *testing.T) (*SecretStore, string) {
	t.Helper()
	ss, enc, dir := newTestSecretStore(t)
	plaintext, err := json.Marshal(map[string][]models.SecretEntry{"openai": {{ID: "old", Key: "sk-old"}}})
	if err != nil {
		t.Fatal(err)
	}
	cipher, nonce, err := secretcrypto.EncryptAES([]byte("a_different_32_byte_key_for_test"), plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeExclusiveSecrets(t, dir, cipher, nonce); err != nil {
		t.Fatal(err)
	}
	if err := enc.Load(); err != nil {
		t.Fatal(err)
	}
	return ss, filepath.Join(dir, models.SecretsFilename)
}

// writes are the ways a stored key changes; each must leave a file it cannot read alone.
var writes = map[string]func(*SecretStore) error{
	"set provider keys": func(s *SecretStore) error {
		return s.SetProviderKeys("openai", []models.APIKeyItem{{ID: "k1", Name: "a", Key: "sk-new"}})
	},
	"delete provider key":      func(s *SecretStore) error { return s.DeleteProviderKey("openai", "old") },
	"delete all provider keys": func(s *SecretStore) error { return s.DeleteAllProviderKeys("openai") },
	"set tool secret":          func(s *SecretStore) error { return s.SetSecret("search", "brave", "BSA-new") },
	"delete tool secret":       func(s *SecretStore) error { return s.DeleteSecret("search", "brave") },
}

func TestSecretStore_UnreadableFileIsNeverOverwritten(t *testing.T) {
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			ss, file := storeWithForeignSecrets(t)
			before := mustRead(t, file)
			if err := write(ss); !errors.Is(err, models.ErrSecretsUnreadable) {
				t.Fatalf("err = %v, want ErrSecretsUnreadable", err)
			}
			if after := mustRead(t, file); after != before {
				t.Error("the file was changed")
			}
			if st := ss.Status(); st.State != models.SecretsUnreadable {
				t.Errorf("state = %q", st.State)
			}
		})
	}
}

func TestSecretStore_NewerFileIsReadButNotChanged(t *testing.T) {
	ss, enc, _ := newTestSecretStore(t)
	if err := ss.SetSecret("search", "brave", "BSA-1"); err != nil {
		t.Fatal(err)
	}
	if err := enc.Update(func(d *models.EncryptedSecretData) error { d.Version = models.SecretVersionCurrent + 1; return nil }); err != nil {
		t.Fatal(err)
	}
	if got := ss.GetSecret("search", "brave"); got != "BSA-1" {
		t.Errorf("read %q", got)
	}
	if err := ss.SetSecret("search", "brave", "BSA-2"); !errors.Is(err, models.ErrSecretsNewer) {
		t.Errorf("err = %v, want ErrSecretsNewer", err)
	}
	if st := ss.Status(); st.State != models.SecretsNewer {
		t.Errorf("state = %q", st.State)
	}
}

// Each of these once made the store look empty (or, for the nonce, stopped the program).
func TestSecretStore_DamagedContentIsUnreadable(t *testing.T) {
	sealed, nonce, err := secretcrypto.EncryptAES(testMasterKey, []byte(`"not a list of keys sk-secret"`))
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]models.EncryptedSecretData{
		"short nonce":     {Version: 1, Ciphertext: sealed, Nonce: "AAAA"},
		"no nonce":        {Version: 1, Ciphertext: sealed},
		"no ciphertext":   {Version: 1, Nonce: nonce},
		"not base64":      {Version: 1, Ciphertext: "%%%", Nonce: nonce},
		"not a key list":  {Version: 1, Ciphertext: sealed, Nonce: nonce},
		"wrong tag bytes": {Version: 1, Ciphertext: "AAAA" + sealed[4:], Nonce: nonce},
	} {
		t.Run(name, func(t *testing.T) {
			ss, enc, _ := newTestSecretStore(t)
			if err := enc.Update(func(e *models.EncryptedSecretData) error { *e = d; return nil }); err != nil {
				t.Fatal(err)
			}
			err := ss.SetSecret("search", "brave", "BSA-1")
			if !errors.Is(err, models.ErrSecretsUnreadable) {
				t.Fatalf("err = %v", err)
			}
			if strings.Contains(err.Error(), "sk-secret") {
				t.Errorf("the error repeats the content: %v", err)
			}
		})
	}
}

func TestSecretStore_StartAgainKeepsTheOldFile(t *testing.T) {
	ss, file := storeWithForeignSecrets(t)
	before := mustRead(t, file)

	name, err := ss.StartAgain()
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(filepath.Dir(file), name)
	if got := mustRead(t, kept); got != before {
		t.Error("the kept file is not the old one")
	}
	if fi, err := os.Stat(kept); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("kept file mode: %v %v", fi, err)
	}
	st := ss.Status()
	if st.State != models.SecretsOK || !reflect.DeepEqual(st.SetAside, []string{name}) {
		t.Errorf("status = %+v", st)
	}
	if err := writes["set provider keys"](ss); err != nil {
		t.Errorf("saving after starting again: %v", err)
	}
}

func TestSecretStore_StartAgainRefusesAStoreThatWorks(t *testing.T) {
	ss, _, _ := newTestSecretStore(t)
	if err := ss.SetSecret("search", "brave", "BSA-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := ss.StartAgain(); !errors.Is(err, models.ErrSecretsReadable) {
		t.Fatalf("err = %v", err)
	}
	if ss.GetSecret("search", "brave") != "BSA-1" {
		t.Error("the working store was emptied")
	}
}

func TestSecretStore_StartAgainChangesNothingWhenTheCopyFails(t *testing.T) {
	ss, file := storeWithForeignSecrets(t)
	if err := os.Remove(file); err != nil { // nothing to copy
		t.Fatal(err)
	}
	if _, err := ss.StartAgain(); err == nil {
		t.Fatal("want an error")
	}
	if ss.Status().State != models.SecretsUnreadable {
		t.Error("the store was emptied without a copy")
	}
}

func TestSecretStore_StatusNamesWhatIsStoredWithoutValues(t *testing.T) {
	ss, _, _ := newTestSecretStore(t)
	if err := ss.SetProviderKeys("openai", []models.APIKeyItem{{ID: "a", Name: "one", Key: "sk-aaaa"}, {ID: "b", Name: "two", Key: "sk-bbbb"}}); err != nil {
		t.Fatal(err)
	}
	if err := ss.SetSecret("search", "brave", "BSA-1"); err != nil {
		t.Fatal(err)
	}
	if err := ss.SetProviderKeys("groq", nil); err != nil { // a provider whose keys were all removed is not listed
		t.Fatal(err)
	}
	st := ss.Status()
	want := []models.StoredSecret{{Name: "openai", Provider: true, Count: 2}, {Name: "search:brave", Count: 1}}
	if !reflect.DeepEqual(st.Stored, want) || st.KeySource != models.MasterKeyFromFile {
		t.Errorf("status = %+v", st)
	}
	t.Setenv(paths.EnvMasterKey, strings.Repeat("ab", 32))
	if got := ss.Status().KeySource; got != models.MasterKeyFromEnvironment {
		t.Errorf("key source = %q", got)
	}
}

func TestSetProviderKeys_AMaskThatMatchesNoSavedKeyIsRefused(t *testing.T) {
	ss, _, _ := newTestSecretStore(t)
	if err := ss.SetProviderKeys("openai", []models.APIKeyItem{{ID: "a", Name: "one", Key: "sk-aaaa"}}); err != nil {
		t.Fatal(err)
	}
	err := ss.SetProviderKeys("openai", []models.APIKeyItem{{ID: "other", Name: "two", Key: "***"}})
	if !errors.Is(err, models.ErrMaskedKeyUnknown) {
		t.Fatalf("err = %v", err)
	}
	if got := ss.GetProviderKeys("openai"); len(got) != 1 || got[0].Key != "sk-aaaa" {
		t.Errorf("keys = %+v", got)
	}
}

func TestSetProviderKeys_AnEmptyBaseURLClearsIt(t *testing.T) {
	ss, _, _ := newTestSecretStore(t)
	if err := ss.SetProviderKeys("openai", []models.APIKeyItem{{ID: "a", Name: "one", Key: "sk-aaaa", BaseURL: "https://old.example"}}); err != nil {
		t.Fatal(err)
	}
	if err := ss.SetProviderKeys("openai", []models.APIKeyItem{{ID: "a", Name: "one", Key: "***"}}); err != nil {
		t.Fatal(err)
	}
	if got := ss.GetProviderKeys("openai")[0]; got.BaseURL != "" || got.Key != "sk-aaaa" {
		t.Errorf("key = %+v", got)
	}
}

func TestFactoryReset_RemovesSetAsideKeys(t *testing.T) {
	mgr, p := resetTestManager(t)
	old := filepath.Join(p.ConfigDir, models.SecretsSetAsidePrefix+"-20260101-000000.000")
	if err := os.WriteFile(old, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res, err := mgr.FactoryReset(); err != nil || len(res.Warnings) != 0 {
		t.Fatalf("reset: %+v %v", res, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the set-aside keys are still there: %v", err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
