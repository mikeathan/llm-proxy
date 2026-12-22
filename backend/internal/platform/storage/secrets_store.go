package storage

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/secretcrypto"
	"llm-proxy/models"
)

// SecretStore implements models.SecretsStore using a technical Store[models.EncryptedSecretData].
// It handles high-level logic like masking, hydration, credential resolution, and AES encryption.
type SecretStore struct {
	store     *Store[models.EncryptedSecretData]
	masterKey []byte

	// decrypted is a cache of the decrypted view (P1). getDecrypted no longer
	// AES-decrypts and unmarshals on every call — the request hot path only
	// pays the cost after a Load or Update invalidates the cache.
	mu        sync.RWMutex
	decrypted *models.SecretData
	readErr   error // why decrypted is empty; nil when the file was read
}

func NewSecretStore(store *Store[models.EncryptedSecretData], masterKey []byte) *SecretStore {
	s := &SecretStore{store: store, masterKey: masterKey}
	// Invalidate the cache whenever the underlying encrypted store changes
	// (external edits via the watcher, our own writes).
	store.OnChange(func(models.EncryptedSecretData) {
		s.invalidate()
	})
	return s
}

// invalidate drops the cached decrypted view. Safe for concurrent callers.
func (b *SecretStore) invalidate() {
	b.mu.Lock()
	b.decrypted, b.readErr = nil, nil
	b.mu.Unlock()
}

// getDecrypted returns the readable view. A file that cannot be read gives an empty one: callers then see "no key", and
// Status and every write say why.
func (b *SecretStore) getDecrypted() models.SecretData {
	data, _ := b.view()
	return data
}

// view returns the cached decrypted data and why the file could not be read, decrypting it when the cache is empty.
func (b *SecretStore) view() (models.SecretData, error) {
	b.mu.RLock()
	if b.decrypted != nil {
		cached, err := *b.decrypted, b.readErr
		b.mu.RUnlock()
		return cached, err
	}
	b.mu.RUnlock()

	b.mu.Lock()
	defer b.mu.Unlock()
	// Double-check after acquiring the write lock.
	if b.decrypted != nil {
		return *b.decrypted, b.readErr
	}

	edata := b.store.Get()
	groups, err := b.open(edata)
	if err != nil {
		logging.Error("the saved keys cannot be read; they are left as they are", "error", err)
	}
	if edata.Version > models.SecretVersionCurrent {
		logging.Warn("secrets.json was written by a newer version; it is read but not changed",
			"version", edata.Version, "supported", models.SecretVersionCurrent)
	}
	b.decrypted = &models.SecretData{Version: edata.Version, ProviderKeys: groups}
	b.readErr = err
	return *b.decrypted, err
}

// open decrypts the file's content. The map is never nil, so a caller that only reads may ignore the error.
func (b *SecretStore) open(edata models.EncryptedSecretData) (map[string][]models.SecretEntry, error) {
	groups := make(map[string][]models.SecretEntry)
	if edata.Ciphertext == "" && edata.Nonce == "" {
		return groups, nil // a store that has never held a key
	}
	plaintext, err := secretcrypto.DecryptAES(b.masterKey, edata.Ciphertext, edata.Nonce)
	if err != nil {
		return groups, fmt.Errorf("%w (%v)", models.ErrSecretsUnreadable, err)
	}
	var stored map[string][]models.SecretEntry
	if err := json.Unmarshal(plaintext, &stored); err != nil {
		// The JSON error can quote the plaintext, so it is not repeated.
		return groups, fmt.Errorf("%w (its content is not a list of keys)", models.ErrSecretsUnreadable)
	}
	if stored != nil {
		groups = stored
	}
	return groups, nil
}

// updateEncrypted changes the stored keys. It refuses, and changes nothing, when it cannot read what is there or a newer
// version wrote it: writing would replace every saved key with only the new one. Restoring the right master key or
// StartAgain are the ways out.
func (b *SecretStore) updateEncrypted(fn func(data *models.SecretData) error) error {
	return b.store.Update(func(edata *models.EncryptedSecretData) error {
		if edata.Version > models.SecretVersionCurrent {
			return models.ErrSecretsNewer
		}
		groups, err := b.open(*edata)
		if err != nil {
			return err
		}
		data := models.SecretData{Version: edata.Version, ProviderKeys: groups}
		if err := fn(&data); err != nil {
			return err
		}
		return b.seal(edata, data.ProviderKeys)
	})
}

// seal encrypts groups into edata.
func (b *SecretStore) seal(edata *models.EncryptedSecretData, groups map[string][]models.SecretEntry) error {
	plaintext, err := json.Marshal(groups)
	if err != nil {
		return fmt.Errorf("failed to marshal updated secrets: %w", err)
	}
	cipher, nonce, err := secretcrypto.EncryptAES(b.masterKey, plaintext)
	if err != nil {
		return fmt.Errorf("failed to encrypt updated secrets: %w", err)
	}
	edata.Version = models.SecretVersionCurrent
	edata.Ciphertext = cipher
	edata.Nonce = nonce
	return nil
}

func (b *SecretStore) GetProviderKeys(provider string) []models.APIKeyItem {
	data := b.getDecrypted()
	entries, ok := data.ProviderKeys[provider]
	if !ok {
		return []models.APIKeyItem{}
	}
	res := make([]models.APIKeyItem, len(entries))
	for i, e := range entries {
		res[i] = models.APIKeyItem{
			ID:      e.ID,
			Name:    e.Name,
			Key:     e.Key,
			BaseURL: e.BaseURL,
		}
	}
	return res
}

// SetProviderKeys replaces a provider's keys. A masked key stands for the stored key with the same id; one that matches
// no stored key is refused, because storing the mask would leave a key that can never work. The base URL is stored as
// sent, so an empty one clears it.
func (b *SecretStore) SetProviderKeys(provider string, keys []models.APIKeyItem) error {
	return b.updateEncrypted(func(data *models.SecretData) error {
		stored := make(map[string]string)
		for _, e := range data.ProviderKeys[provider] {
			stored[e.ID] = e.Key
		}
		entries := make([]models.SecretEntry, len(keys))
		for i, k := range keys {
			if IsMasked(k.Key) {
				real, ok := stored[k.ID]
				if !ok {
					return fmt.Errorf("%w: enter the full key for %q", models.ErrMaskedKeyUnknown, k.Name)
				}
				k.Key = real
			}
			entries[i] = models.SecretEntry{ID: k.ID, Name: k.Name, Key: k.Key, BaseURL: k.BaseURL}
		}
		data.ProviderKeys[provider] = entries
		return nil
	})
}

func (b *SecretStore) DeleteProviderKey(provider, keyID string) error {
	return b.updateEncrypted(func(data *models.SecretData) error {
		entries, ok := data.ProviderKeys[provider]
		if !ok {
			return nil
		}
		filtered := entries[:0]
		for _, e := range entries {
			if e.ID != keyID {
				filtered = append(filtered, e)
			}
		}
		data.ProviderKeys[provider] = filtered
		return nil
	})
}

func (b *SecretStore) DeleteAllProviderKeys(provider string) error {
	return b.SetProviderKeys(provider, []models.APIKeyItem{})
}

func (b *SecretStore) MaskedProviderKeys(provider string) []models.APIKeyItem {
	keys := b.GetProviderKeys(provider)
	for i := range keys {
		keys[i].Key = MaskKey(keys[i].Key)
	}
	return keys
}

// GetSecret (Tool Secret) - for the bridge we map these to the "tools" provider group
func (b *SecretStore) GetSecret(category, provider string) string {
	data := b.getDecrypted()
	key := category + ":" + provider
	for _, entries := range data.ProviderKeys {
		for _, e := range entries {
			if e.ID == key {
				return e.Key
			}
		}
	}
	return ""
}

// SetSecret stores a tool secret (search/connector/…). Masked-shaped or empty
// input is rejected rather than silently ignored: the value here is always a
// real credential, so a redacted display string or an empty body means the
// caller sent the wrong thing, and persisting it would replace a working key
// with an unusable one.
func (b *SecretStore) SetSecret(category, provider, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("refusing to store an empty %s:%s secret; delete it instead", category, provider)
	}
	if looksMasked(category, value) {
		return fmt.Errorf("refusing to store a masked value as the %s:%s secret: re-enter the full key", category, provider)
	}
	key := category + ":" + provider
	return b.updateEncrypted(func(data *models.SecretData) error {
		// Try to update existing
		for p, entries := range data.ProviderKeys {
			for i, e := range entries {
				if e.ID == key {
					data.ProviderKeys[p][i].Key = value
					return nil
				}
			}
		}
		// If not found, add to "tools" provider
		data.ProviderKeys["tools"] = append(data.ProviderKeys["tools"], models.SecretEntry{
			ID:   key,
			Name: key,
			Key:  value,
		})
		return nil
	})
}

// DeleteSecret removes a tool secret (search/connector/…). Deleting an absent
// entry is a no-op so callers can treat it as idempotent cleanup. The provider
// group is dropped when it becomes empty, keeping the store free of dead
// entries that would otherwise mask a later "not configured" state.
func (b *SecretStore) DeleteSecret(category, provider string) error {
	key := category + ":" + provider
	return b.updateEncrypted(func(data *models.SecretData) error {
		for group, entries := range data.ProviderKeys {
			kept := entries[:0]
			for _, e := range entries {
				if e.ID != key {
					kept = append(kept, e)
				}
			}
			if len(kept) == 0 {
				delete(data.ProviderKeys, group)
				continue
			}
			data.ProviderKeys[group] = kept
		}
		return nil
	})
}

func (b *SecretStore) MaskedSecret(category, provider string) string {
	val := b.GetSecret(category, provider)
	if val == "" {
		return ""
	}
	return MaskKey(val)
}

// resolveKey finds the matching API key entry for a provider. With an empty
// name it returns the first key (the default credential); with a name it
// matches Name or ID. It backs both GetResolvedProviderKey and
// GetResolvedProviderKeyInfo so the linear scan lives in one place.
func (b *SecretStore) resolveKey(provider, name string) (models.APIKeyItem, error) {
	keys := b.GetProviderKeys(provider)
	if len(keys) == 0 {
		return models.APIKeyItem{}, fmt.Errorf("provider %q not found", provider)
	}

	if name != "" {
		for _, k := range keys {
			if k.Name == name || k.ID == name {
				return k, nil
			}
		}
		return models.APIKeyItem{}, fmt.Errorf("key %q not found for provider %q", name, provider)
	}

	return keys[0], nil
}

func (b *SecretStore) GetResolvedProviderKey(provider, name string) (string, error) {
	k, err := b.resolveKey(provider, name)
	if err != nil {
		return "", err
	}
	return k.Key, nil
}

func (b *SecretStore) GetResolvedProviderKeyInfo(provider, name string) (*models.ResolvedProviderKeyInfo, error) {
	k, err := b.resolveKey(provider, name)
	if err != nil {
		return nil, err
	}
	return &models.ResolvedProviderKeyInfo{Key: k.Key, BaseURL: k.BaseURL}, nil
}

func (b *SecretStore) ResolveMaskedKey(provider, maskedKey string) (string, error) {
	keys := b.GetProviderKeys(provider)
	if !IsMasked(maskedKey) {
		return "", fmt.Errorf("provided key is not masked")
	}

	// Short keys share one mask ("***"), so a mask that fits more than one key names none of them.
	found, matches := "", 0
	for _, k := range keys {
		if MaskKey(k.Key) == maskedKey {
			found = k.Key
			matches++
		}
	}
	switch matches {
	case 0:
		return "", fmt.Errorf("no key matching mask found for %q", provider)
	case 1:
		return found, nil
	}
	return "", fmt.Errorf("mask matches %d keys for %q; resolve by key id", matches, provider)
}
