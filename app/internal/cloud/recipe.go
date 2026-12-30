package cloud

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/harvey-withington/split-sink-1.0/app/internal/swap"
)

// folderOption is the question for where in the service the files go. The other
// options are rclone's.
const folderOption = "folder"

// backends are the rclone backends that a recipe can use, with the options it can
// set or ask for. Anything else is refused, as a recipe can come from anyone and
// some of rclone's options run a command, read a file or send a login elsewhere.
var backends = map[string][]string{
	"local": {},
	"s3": {
		"provider", "access_key_id", "secret_access_key", "region", "endpoint", "location_constraint", "storage_class",
		"force_path_style", "no_check_bucket", "directory_markers",
	},
	"sftp":   {"host", "port", "user", "pass", "key_file", "key_file_pass"},
	"webdav": {"url", "vendor", "user", "pass"},
	"ftp":    {"host", "port", "user", "pass", "tls", "explicit_tls"},
}

// obscured are the options that rclone wants scrambled. That is no protection:
// the answers are kept in the SecretStore.
var obscured = []string{"pass", "key_file_pass"}

// alwaysSecret are never shown or kept in a file, whatever a recipe says.
var alwaysSecret = []string{"pass", "key_file_pass", "access_key_id", "secret_access_key"}

// QuestionKind is how a question is asked.
type QuestionKind string

const (
	AskText   QuestionKind = ""
	AskSecret QuestionKind = "secret"
	AskFolder QuestionKind = "folder" // on this PC
	AskChoice QuestionKind = "choice"
	AskCheck  QuestionKind = "check" // "true" or "false"
)

// Question is something to ask the user for a new account.
type Question struct {
	Option   string       `yaml:"option" json:"option"`
	Label    string       `yaml:"label" json:"label"`
	Hint     string       `yaml:"hint" json:"hint"`
	Kind     QuestionKind `yaml:"kind" json:"kind"`
	Default  string       `yaml:"default" json:"default"`
	Optional bool         `yaml:"optional" json:"optional"`
	Choices  []string     `yaml:"choices" json:"choices"`
}

// Recipe says how to connect to a service: which part of rclone, with what set
// and what asked. It holds no code.
type Recipe struct {
	ID      string            `yaml:"id" json:"id"`
	Name    string            `yaml:"name" json:"name"`
	About   string            `yaml:"about" json:"about"`
	Backend string            `yaml:"backend" json:"backend"`
	Options map[string]string `yaml:"options" json:"options"`
	Ask     []Question        `yaml:"ask" json:"ask"`

	// BuiltIn came with the app. Others have to be approved by the user, and
	// again after every change.
	BuiltIn  bool `yaml:"-" json:"builtIn"`
	Approved bool `yaml:"-" json:"approved"`
	// Hash is of the file as it was read, and is what the user approves.
	Hash string `yaml:"-" json:"hash"`
	// File is where it is, unless it is built in, and Problem is why it can't be used.
	File    string `yaml:"-" json:"file"`
	Problem string `yaml:"-" json:"problem"`
}

//go:embed recipes/*.yaml
var ownRecipes embed.FS

const (
	recipesFolder = "recipes"
	approvedFile  = "approved-recipes.json"
)

// ErrRecipe means that the recipe of an account isn't there or isn't approved.
var ErrRecipe = errors.New("the recipe of this account is missing, or has changed and needs your approval in Settings")

func readRecipe(raw []byte) (Recipe, error) {
	var r Recipe
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true) // or a typo would only be noticed much later
	if err := decoder.Decode(&r); err != nil {
		return r, err
	}
	sum := sha256.Sum256(raw)
	r.Hash = hex.EncodeToString(sum[:])
	return r, r.check()
}

func (r Recipe) check() error {
	if !validNickname(r.ID) || r.Name == "" {
		return errors.New("a recipe needs a name, and an id of lowercase letters, numbers and hyphens")
	}
	allowed, found := backends[r.Backend]
	if !found {
		return fmt.Errorf("Split Sink doesn't support the backend %q", r.Backend)
	}
	for option := range r.Options {
		if !slices.Contains(allowed, option) {
			return fmt.Errorf("a recipe can't set %q for %s", option, r.Backend)
		}
	}
	asked := map[string]bool{}
	for _, q := range r.Ask {
		_, set := r.Options[q.Option]
		switch {
		case q.Option != folderOption && !slices.Contains(allowed, q.Option):
			return fmt.Errorf("a recipe can't ask for %q for %s", q.Option, r.Backend)
		case set || asked[q.Option]:
			return fmt.Errorf("%q is there twice", q.Option)
		case q.Label == "":
			return fmt.Errorf("the question for %q has no label", q.Option)
		case !slices.Contains([]QuestionKind{AskText, AskSecret, AskFolder, AskChoice, AskCheck}, q.Kind):
			return fmt.Errorf("unknown kind of question %q", q.Kind)
		case slices.Contains(alwaysSecret, q.Option) && q.Kind != AskSecret:
			return fmt.Errorf("%q has to be asked as a secret", q.Option)
		}
		asked[q.Option] = true
	}
	if !asked[folderOption] {
		return errors.New(`a recipe has to ask for the "folder" the files go to`)
	}
	return nil
}

// Recipes lists those that came with the app and then those in the user's
// folder, also the ones that can't be used yet.
func (c *Cloud) Recipes() ([]Recipe, error) {
	var out []Recipe
	for _, name := range []string{"folder", "s3", "sftp", "webdav", "ftp"} {
		raw, err := ownRecipes.ReadFile("recipes/" + name + ".yaml")
		if err != nil {
			return nil, err
		}
		r, err := readRecipe(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		r.BuiltIn, r.Approved = true, true
		out = append(out, r)
	}
	approved, err := c.approved()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(c.RecipesFolder())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		if ext := strings.ToLower(filepath.Ext(entry.Name())); entry.IsDir() || ext != ".yaml" && ext != ".yml" {
			continue
		}
		file := filepath.Join(c.RecipesFolder(), entry.Name())
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		r, err := readRecipe(raw)
		r.File = file
		if err == nil && slices.ContainsFunc(out, func(other Recipe) bool { return other.ID == r.ID }) {
			err = fmt.Errorf("there is another recipe with the id %q", r.ID)
		}
		if err != nil {
			r.Problem = err.Error()
			if r.Name == "" {
				r.Name = entry.Name()
			}
		} else {
			r.Approved = approved[r.ID] == r.Hash
		}
		out = append(out, r)
	}
	return out, nil
}

// RecipesFolder is where the user puts recipes from others.
func (c *Cloud) RecipesFolder() string { return filepath.Join(c.dir, recipesFolder) }

// recipe finds one that can be used.
func (c *Cloud) recipe(id string) (Recipe, error) {
	all, err := c.Recipes()
	if err != nil {
		return Recipe{}, err
	}
	for _, r := range all {
		if r.ID == id && r.Problem == "" && r.Approved {
			return r, nil
		}
	}
	return Recipe{}, ErrRecipe
}

func (c *Cloud) approved() (map[string]string, error) {
	approved := map[string]string{}
	raw, err := swap.Read(filepath.Join(c.dir, approvedFile))
	if errors.Is(err, os.ErrNotExist) {
		return approved, nil
	}
	if err != nil {
		return nil, err
	}
	return approved, json.Unmarshal(raw, &approved)
}

// Approve lets a recipe be used as it was when its hash was shown.
func (c *Cloud) Approve(id, hash string) error {
	all, err := c.Recipes()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(r Recipe) bool { return r.ID == id && r.Hash == hash && r.Problem == "" }) {
		return errors.New("the recipe has changed meanwhile; look at it again")
	}
	approved, err := c.approved()
	if err != nil {
		return err
	}
	approved[id] = hash
	raw, err := json.MarshalIndent(approved, "", "  ")
	if err != nil {
		return err
	}
	return swap.Write(filepath.Join(c.dir, approvedFile), raw, 0o600)
}
