package cloud

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

// SecretStore keeps logins out of the app's files.
type SecretStore interface {
	// Get is the secret with this name; "" when there is none.
	Get(name string) (string, error)
	Set(name, secret string) error
	// Delete forgets a secret; one that isn't there is not an error.
	Delete(name string) error
}

// CredentialManager keeps secrets in Windows Credential Manager, under
// "<service>:<name>".
type CredentialManager struct{ Service string }

func (c CredentialManager) Get(name string) (string, error) {
	secret, err := keyring.Get(c.Service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return secret, err
}

func (c CredentialManager) Set(name, secret string) error {
	return keyring.Set(c.Service, name, secret)
}

func (c CredentialManager) Delete(name string) error {
	if err := keyring.Delete(c.Service, name); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// MemorySecrets lasts as long as the process, for tests.
type MemorySecrets struct {
	mu      sync.Mutex
	secrets map[string]string
}

func (m *MemorySecrets) Get(name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.secrets[name], nil
}

func (m *MemorySecrets) Set(name, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.secrets == nil {
		m.secrets = map[string]string{}
	}
	m.secrets[name] = secret
	return nil
}

func (m *MemorySecrets) Delete(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.secrets, name)
	return nil
}
