// Package cloud wraps rclone: the accounts on this PC, on Google Drive and other
// services, and copying folders to them. It knows nothing of the UI.
package cloud

import (
	"context"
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
	"github.com/harvey-withington/split-sink-1.0/app/internal/swap"
)

const (
	accountsFile     = "accounts.json"
	oldAccountsFile  = "accounts-v1.json" // what beta 3 and before can read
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

	mu       sync.Mutex
	accounts []Account
	old      []byte // accounts.json as an earlier version left it, or nil
}

// googleRecipe is the Recipe of a Google account. It is no recipe file: Google has
// a sign-in of its own.
const googleRecipe = "google"

// Account is somewhere that folders can go.
type Account struct {
	Name string `json:"name"` // the nickname
	// Recipe says how it is reached, and Service is that in words.
	Recipe  string `json:"recipe"`
	Service string `json:"service"`
	// Variant is which kind of that service it is, such as Cloudflare for S3, or "".
	Variant string `json:"variant"`
	// Where is the folder, server or bucket, for the user to know it by.
	Where string `json:"where"`
	// Place is the ID in the place's marker, and "" for Google.
	Place string `json:"place"`
}

// IsGoogle reports whether it is a Google Drive account.
func (a Account) IsGoogle() bool { return a.Recipe == googleRecipe }

// Label is an account in words: "S3 (work)".
func (a Account) Label() string { return a.Service + " (" + a.Name + ")" }

// Label is the account called nickname in words. The project may name one that
// this PC doesn't have.
func (c *Cloud) Label(nickname string) string {
	if a, found := c.account(nickname); found {
		return a.Label()
	}
	return nickname
}

func googleAccount(nickname string) Account {
	return Account{Name: nickname, Recipe: googleRecipe, Service: "Google Drive"}
}

// accountsDoc is accounts.json. It never holds a login or an address of a person.
type accountsDoc struct {
	Version  int       `json:"version"`
	Accounts []Account `json:"accounts"`
}

const accountsVersion = 2

func isOld(raw []byte) bool {
	var doc struct {
		Version int `json:"version"`
	}
	return json.Unmarshal(raw, &doc) == nil && doc.Version < accountsVersion
}

func readAccounts(raw []byte) ([]Account, error) {
	var version struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &version); err != nil {
		return nil, err
	}
	switch version.Version {
	case 1: // only Google, by nickname
		var doc struct {
			Accounts []string `json:"accounts"`
		}
		err := json.Unmarshal(raw, &doc)
		accounts := make([]Account, 0, len(doc.Accounts))
		for _, nickname := range doc.Accounts {
			accounts = append(accounts, googleAccount(nickname))
		}
		return accounts, err
	case accountsVersion:
		var doc accountsDoc
		err := json.Unmarshal(raw, &doc)
		return doc.Accounts, err
	}
	return nil, errors.New("it was made by a newer version of Split Sink")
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

	raw, err := swap.Read(filepath.Join(dir, accountsFile))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if c.accounts, err = readAccounts(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", accountsFile, err)
	}
	if isOld(raw) {
		c.old = raw
	}
	return c, nil
}

// Accounts lists the accounts on this PC.
func (c *Cloud) Accounts() []Account {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Account{}, c.accounts...)
}

func (c *Cloud) account(nickname string) (Account, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := slices.IndexFunc(c.accounts, func(a Account) bool { return a.Name == nickname })
	if i < 0 {
		return Account{}, false
	}
	return c.accounts[i], true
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
func (c *Cloud) add(a Account, login string) error {
	if err := c.secrets.Set(secretFor(a), login); err != nil {
		return fmt.Errorf("the login couldn't be stored: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	accounts := slices.Clone(c.accounts)
	i := slices.IndexFunc(accounts, func(other Account) bool { return other.Name == a.Name })
	switch {
	case i < 0:
		accounts = append(accounts, a)
	case accounts[i] == a:
		return nil
	default:
		accounts[i] = a
	}
	return c.saveLocked(accounts)
}

// Remove forgets an account and its login. Nothing changes where its files are.
func (c *Cloud) Remove(nickname string) error {
	a, found := c.account(nickname)
	if !found {
		return nil
	}
	if err := c.secrets.Delete(secretFor(a)); err != nil {
		return err
	}
	c.storage.DeleteSection(sectionFor(nickname))
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saveLocked(slices.DeleteFunc(slices.Clone(c.accounts), func(a Account) bool { return a.Name == nickname }))
}

func (c *Cloud) saveLocked(accounts []Account) error {
	if c.old != nil {
		// An earlier version can't read what is written now, and may be put back.
		if err := swap.Write(filepath.Join(c.dir, oldAccountsFile), c.old, 0o600); err != nil {
			return err
		}
		c.old = nil
	}
	raw, err := json.MarshalIndent(accountsDoc{Version: accountsVersion, Accounts: accounts}, "", "  ")
	if err != nil {
		return err
	}
	if err := swap.Write(filepath.Join(c.dir, accountsFile), raw, 0o600); err != nil {
		return err
	}
	c.accounts = accounts
	return nil
}

// remote readies an account's rclone remote and returns the path of the folder in
// it that holds everything of Split Sink's. It is an error if that isn't there.
func (c *Cloud) remote(ctx context.Context, nickname string) (Account, string, error) {
	a, found := c.account(nickname)
	if !found {
		return a, "", ErrSignInAgain
	}
	login, err := c.secrets.Get(secretFor(a))
	if err != nil {
		return a, "", err
	}
	if a.IsGoogle() {
		client, err := c.GoogleClient()
		if err != nil {
			return a, "", err
		}
		if login == "" {
			return a, "", ErrSignInAgain
		}
		c.storage.put(nickname, driveOptions(client, login))
		return a, sectionFor(nickname) + ":", nil
	}
	if login == "" {
		return a, "", ErrSignInAgain
	}
	r, err := c.recipe(a.Recipe)
	if err != nil {
		return a, "", err
	}
	var answers map[string]string
	if err := json.Unmarshal([]byte(login), &answers); err != nil {
		return a, "", ErrSignInAgain
	}
	if err := c.put(nickname, r, answers); err != nil {
		return a, "", err
	}
	base := sectionFor(nickname) + ":" + baseOf(answers[folderOption])
	return a, base, c.check(ctx, a, base)
}
