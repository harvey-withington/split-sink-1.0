// Package cloud wraps rclone: the Google accounts on this PC, and copying
// folders to them. It knows nothing of the UI.
package cloud

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/rclone/rclone/fs/config"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/harvey-withington/split-sink-1.0/app/internal/nickname"
)

const (
	accountsFile     = "accounts.json"
	googleClientFile = "google-client.json"
)

// builtin holds google-client.json in a released app, and nothing in others.
//
//go:embed all:builtin
var builtin embed.FS

var (
	// ErrNoGoogleClient means the app has no Google client to sign in with.
	ErrNoGoogleClient = errors.New("no Google client is set up")
	// ErrSignInAgain means an account's login is missing or no longer accepted.
	ErrSignInAgain = errors.New("this account needs to sign in again")
)

// validNickname is nickname.Valid, under a name that "nickname" arguments here
// don't hide.
var validNickname = nickname.Valid

// GoogleClient identifies the app to Google. It is not a user's login. Google
// doesn't treat a desktop app's client secret as confidential.
type GoogleClient struct {
	ID     string `json:"client_id"`
	Secret string `json:"client_secret"`
	// BuiltIn is false for the user's own client.
	BuiltIn bool `json:"-"`
}

// Cloud is the accounts on this PC. rclone's configuration is global to the
// process, so there is one Cloud at a time.
type Cloud struct {
	dir      string
	secrets  SecretStore
	storage  *storage
	builtin  []byte // a client file, or nil
	endpoint oauth2.Endpoint

	mu        sync.Mutex
	nicknames []string
}

// accountsDoc is accounts.json: nicknames only, never a login or an address.
type accountsDoc struct {
	Version  int      `json:"version"`
	Accounts []string `json:"accounts"`
}

// Open reads the accounts listed in dir, with their logins from secrets.
func Open(dir string, secrets SecretStore) (*Cloud, error) {
	c := &Cloud{dir: dir, secrets: secrets, storage: newStorage(secrets), endpoint: google.Endpoint}
	c.builtin, _ = builtin.ReadFile("builtin/" + googleClientFile)
	config.SetData(c.storage)
	if config.Data() != config.Storage(c.storage) {
		// rclone ignores SetData when RCLONE_CONFIG is set but empty.
		return nil, errors.New("rclone didn't accept Split Sink's account storage; is RCLONE_CONFIG set?")
	}

	raw, err := os.ReadFile(filepath.Join(dir, accountsFile))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	var doc accountsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", accountsFile, err)
	}
	c.nicknames = doc.Accounts
	return c, nil
}

// Accounts lists the nicknames of the accounts on this PC.
func (c *Cloud) Accounts() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.nicknames...)
}

// GoogleClientPath is where users can put a Google client of their own: the JSON
// file the Google Cloud console offers for a "Desktop app" client.
func (c *Cloud) GoogleClientPath() string { return filepath.Join(c.dir, googleClientFile) }

// GoogleClient is the user's own client, or else the one built in, or else
// ErrNoGoogleClient. Drive only shows a client the files it uploaded itself, so
// a user's own keeps working when a release brings one.
func (c *Cloud) GoogleClient() (GoogleClient, error) {
	raw, err := os.ReadFile(c.GoogleClientPath())
	builtIn := errors.Is(err, os.ErrNotExist)
	if builtIn {
		if c.builtin == nil {
			return GoogleClient{}, ErrNoGoogleClient
		}
		raw, err = c.builtin, nil
	}
	if err != nil {
		return GoogleClient{}, err
	}
	var doc struct {
		Installed GoogleClient `json:"installed"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return GoogleClient{}, fmt.Errorf("%s: %w", googleClientFile, err)
	}
	if doc.Installed.ID == "" || doc.Installed.Secret == "" {
		return GoogleClient{}, fmt.Errorf("%s isn't for a Desktop app client", googleClientFile)
	}
	doc.Installed.BuiltIn = builtIn
	return doc.Installed, nil
}

// add stores a new or renewed login, then lists the account.
func (c *Cloud) add(nickname, token string) error {
	if err := c.secrets.Set(secretFor(nickname), token); err != nil {
		return fmt.Errorf("the login couldn't be stored: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.Contains(c.nicknames, nickname) {
		return nil
	}
	return c.saveLocked(append(slices.Clone(c.nicknames), nickname))
}

// Remove forgets an account and its login. Nothing in Drive changes.
func (c *Cloud) Remove(nickname string) error {
	if err := c.secrets.Delete(secretFor(nickname)); err != nil {
		return err
	}
	c.storage.DeleteSection(sectionFor(nickname))
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saveLocked(slices.DeleteFunc(slices.Clone(c.nicknames), func(n string) bool { return n == nickname }))
}

func (c *Cloud) saveLocked(nicknames []string) error {
	raw, err := json.MarshalIndent(accountsDoc{Version: 1, Accounts: nicknames}, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(c.dir, accountsFile)
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	c.nicknames = nicknames
	return nil
}

// remote readies an account's rclone remote and returns its name.
func (c *Cloud) remote(nickname string) (string, error) {
	client, err := c.GoogleClient()
	if err != nil {
		return "", err
	}
	token, err := c.secrets.Get(secretFor(nickname))
	if err != nil {
		return "", err
	}
	if token == "" {
		return "", ErrSignInAgain
	}
	c.storage.put(nickname, client, token)
	return sectionFor(nickname), nil
}
