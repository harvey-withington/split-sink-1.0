package cloud

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/rclone/rclone/fs/config"
)

// sectionPrefix starts the rclone remote name of every account. It also stops
// a one-letter nickname being read as a drive letter.
const sectionPrefix = "account-"

func sectionFor(nickname string) string { return sectionPrefix + nickname }

// secretFor is the name an account's login is kept under.
func secretFor(a Account) string {
	if a.IsGoogle() {
		return "google:" + a.Name
	}
	return "place:" + a.Name
}

func driveOptions(client GoogleClient, token string) map[string]string {
	return map[string]string{
		"type":                    "drive",
		"scope":                   "drive.file",
		config.ConfigClientID:     client.ID,
		config.ConfigClientSecret: client.Secret,
		config.ConfigToken:        token,
	}
}

// storage is the configuration rclone sees: one remote per account, with
// its login in the SecretStore. It takes the place of rclone.conf, so rclone
// never writes a login to a file, and the user's own rclone setup is neither
// read nor changed.
type storage struct {
	secrets SecretStore

	mu       sync.Mutex
	sections map[string]map[string]string
	unsaved  map[string]bool // sections whose login changed since the last Save
}

func newStorage(secrets SecretStore) *storage {
	return &storage{secrets: secrets, sections: map[string]map[string]string{}, unsaved: map[string]bool{}}
}

// put sets up an account's remote.
func (s *storage) put(nickname string, options map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sections[sectionFor(nickname)] = options
}

func (s *storage) GetSectionList() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.sections))
}

func (s *storage) HasSection(section string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sections[section] != nil
}

func (s *storage) DeleteSection(section string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sections, section)
	delete(s.unsaved, section)
}

func (s *storage) GetKeyList(section string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.sections[section]))
}

func (s *storage) GetValue(section, key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, found := s.sections[section][key]
	return value, found
}

// SetValue is how rclone hands back a refreshed login. A section that has gone
// is not recreated: the account was removed while a sync was finishing.
func (s *storage) SetValue(section, key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := s.sections[section]
	if values == nil {
		return
	}
	values[key] = value
	if key == config.ConfigToken {
		s.unsaved[section] = true
	}
}

func (s *storage) DeleteKey(section, key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, found := s.sections[section][key]
	delete(s.sections[section], key)
	return found
}

func (s *storage) Load() error { return nil }

// Save writes changed logins to the SecretStore. rclone retries it on error.
func (s *storage) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	for section := range s.unsaved {
		name := secretFor(googleAccount(strings.TrimPrefix(section, sectionPrefix))) // only Google renews logins
		if err := s.secrets.Set(name, s.sections[section][config.ConfigToken]); err != nil {
			errs = append(errs, err)
			continue
		}
		delete(s.unsaved, section)
	}
	return errors.Join(errs...)
}

// Serialize is refused, as the result would hold every login in plain text.
func (s *storage) Serialize() (string, error) {
	return "", errors.New("Split Sink's accounts can't be exported")
}

var _ config.Storage = (*storage)(nil)
