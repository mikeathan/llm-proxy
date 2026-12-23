package models

import "errors"

var ErrSecretNotFound = errors.New("secret not found")

// The store refuses a write in these cases instead of replacing keys it could not read.
var (
	ErrSecretsUnreadable = errors.New("the saved keys cannot be read with this master key, so nothing was changed: put back the master key that belongs to them, or start again under Settings → Security")
	ErrSecretsNewer      = errors.New("the saved keys were written by a newer version of this program, so nothing was changed: update the program, or start again under Settings → Security")
	ErrSecretsReadable   = errors.New("the saved keys can be read, so there is nothing to start again")
	ErrMaskedKeyUnknown  = errors.New("a hidden key does not match a saved one")
)

// SecretsState says whether the saved keys can be read and changed.
type SecretsState string

const (
	SecretsOK         SecretsState = "ok"
	SecretsUnreadable SecretsState = "unreadable" // the master key does not open the file, or its content is damaged
	SecretsNewer      SecretsState = "newer"      // read, but not changed: a newer version wrote it
)

// Where the master key comes from.
const (
	MasterKeyFromFile        = "file"
	MasterKeyFromEnvironment = "environment"
	MasterKeyFromSystem      = "system"    // systemd hands it over (ADR-0166)
	MasterKeyFromElsewhere   = "elsewhere" // a file outside the data folder, named by LLM_MASTER_KEY_FILE
)

// SecretsStatus describes the store without any value in it.
type SecretsStatus struct {
	State     SecretsState   `json:"state"`
	KeySource string         `json:"key_source"`
	Stored    []StoredSecret `json:"stored"`
	SetAside  []string       `json:"set_aside"`
}

// StoredSecret names something a key is saved for: a model provider (with how many keys) or a tool, as category:name.
type StoredSecret struct {
	Name     string `json:"name"`
	Provider bool   `json:"provider"`
	Count    int    `json:"count"`
}

// SecretVersionCurrent is the format version written to secrets.json and the
// encrypted payload. It is incremented only on a breaking format change and
// validated on read so schema drift is detectable (D4).
const SecretVersionCurrent = 1

type SecretData struct {
	Version      int                      `json:"version"`
	ProviderKeys map[string][]SecretEntry `json:"provider_keys,omitempty"`
}

type EncryptedSecretData struct {
	Version    int    `json:"version"`
	Ciphertext string `json:"ciphertext,omitempty"`
	Nonce      string `json:"nonce,omitempty"`
}

type SecretsStore interface {
	GetProviderKeys(provider string) []APIKeyItem
	SetProviderKeys(provider string, keys []APIKeyItem) error
	DeleteProviderKey(provider, keyID string) error
	DeleteAllProviderKeys(provider string) error
	MaskedProviderKeys(provider string) []APIKeyItem

	GetSecret(category, provider string) string
	SetSecret(category, provider, value string) error
	DeleteSecret(category, provider string) error
	MaskedSecret(category, provider string) string

	GetResolvedProviderKey(provider, name string) (string, error)
	GetResolvedProviderKeyInfo(provider, name string) (*ResolvedProviderKeyInfo, error)

	ResolveMaskedKey(provider, maskedKey string) (string, error)

	Status() SecretsStatus
	// StartAgain sets an unreadable store aside, starts an empty one, and returns the name of the kept file.
	StartAgain() (string, error)
}

type SecretEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Key     string `json:"key"`
	BaseURL string `json:"base_url,omitempty"`
}

// ResolvedProviderKeyInfo holds the resolved credentials and metadata for a provider key.
type ResolvedProviderKeyInfo struct {
	Key     string
	BaseURL string
}
