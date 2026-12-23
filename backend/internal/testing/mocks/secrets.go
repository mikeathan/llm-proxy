package mocks

import (
	"llm-proxy/models"
)

type MockSecretsStore struct {
	GetProviderKeysFunc            func(provider string) []models.APIKeyItem
	SetProviderKeysFunc            func(provider string, keys []models.APIKeyItem) error
	DeleteProviderKeyFunc          func(provider, keyID string) error
	DeleteAllProviderKeysFunc      func(provider string) error
	MaskedProviderKeysFunc         func(provider string) []models.APIKeyItem
	GetSecretFunc                  func(category, provider string) string
	SetSecretFunc                  func(category, provider, value string) error
	DeleteSecretFunc               func(category, provider string) error
	MaskedSecretFunc               func(category, provider string) string
	GetResolvedProviderKeyFunc     func(provider, name string) (string, error)
	GetResolvedProviderKeyInfoFunc func(provider, name string) (*models.ResolvedProviderKeyInfo, error)
	ResolveMaskedKeyFunc           func(provider, maskedKey string) (string, error)
	StatusFunc                     func() models.SecretsStatus
	StartAgainFunc                 func() (string, error)
}

func (m *MockSecretsStore) GetProviderKeys(provider string) []models.APIKeyItem {
	if m.GetProviderKeysFunc != nil {
		return m.GetProviderKeysFunc(provider)
	}
	return nil
}

func (m *MockSecretsStore) SetProviderKeys(provider string, keys []models.APIKeyItem) error {
	if m.SetProviderKeysFunc != nil {
		return m.SetProviderKeysFunc(provider, keys)
	}
	return nil
}

func (m *MockSecretsStore) DeleteProviderKey(provider, keyID string) error {
	if m.DeleteProviderKeyFunc != nil {
		return m.DeleteProviderKeyFunc(provider, keyID)
	}
	return nil
}

func (m *MockSecretsStore) DeleteAllProviderKeys(provider string) error {
	if m.DeleteAllProviderKeysFunc != nil {
		return m.DeleteAllProviderKeysFunc(provider)
	}
	return nil
}

func (m *MockSecretsStore) MaskedProviderKeys(provider string) []models.APIKeyItem {
	if m.MaskedProviderKeysFunc != nil {
		return m.MaskedProviderKeysFunc(provider)
	}
	return nil
}

func (m *MockSecretsStore) GetSecret(category, provider string) string {
	if m.GetSecretFunc != nil {
		return m.GetSecretFunc(category, provider)
	}
	return ""
}

func (m *MockSecretsStore) SetSecret(category, provider, value string) error {
	if m.SetSecretFunc != nil {
		return m.SetSecretFunc(category, provider, value)
	}
	return nil
}

func (m *MockSecretsStore) DeleteSecret(category, provider string) error {
	if m.DeleteSecretFunc != nil {
		return m.DeleteSecretFunc(category, provider)
	}
	return nil
}

func (m *MockSecretsStore) MaskedSecret(category, provider string) string {
	if m.MaskedSecretFunc != nil {
		return m.MaskedSecretFunc(category, provider)
	}
	return ""
}

func (m *MockSecretsStore) GetResolvedProviderKey(provider, name string) (string, error) {
	if m.GetResolvedProviderKeyFunc != nil {
		return m.GetResolvedProviderKeyFunc(provider, name)
	}
	return "", nil
}

func (m *MockSecretsStore) GetResolvedProviderKeyInfo(provider, name string) (*models.ResolvedProviderKeyInfo, error) {
	if m.GetResolvedProviderKeyInfoFunc != nil {
		return m.GetResolvedProviderKeyInfoFunc(provider, name)
	}
	return nil, nil
}

func (m *MockSecretsStore) ResolveMaskedKey(provider, maskedKey string) (string, error) {
	if m.ResolveMaskedKeyFunc != nil {
		return m.ResolveMaskedKeyFunc(provider, maskedKey)
	}
	return "", nil
}

func (m *MockSecretsStore) Status() models.SecretsStatus {
	if m.StatusFunc != nil {
		return m.StatusFunc()
	}
	return models.SecretsStatus{State: models.SecretsOK}
}

func (m *MockSecretsStore) StartAgain() (string, error) {
	if m.StartAgainFunc != nil {
		return m.StartAgainFunc()
	}
	return "", nil
}

// Ensure interface compliance
var _ models.SecretsStore = (*MockSecretsStore)(nil)
