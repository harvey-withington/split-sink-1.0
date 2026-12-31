package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/obscure"
	"github.com/rclone/rclone/fs/object"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud/recipes"
)

// ErrPlaceGone means that the place an account's files go to isn't there, such as
// a share that isn't connected, or is another one than before.
var ErrPlaceGone = errors.New("the place these files go to can't be found")

// A place, which is anywhere but Google Drive, gets a small file that says which
// one it is. Nothing is synced without having seen it. A share that isn't
// connected, another USB drive under the same letter or an emptied bucket would
// otherwise look like a place where every file was deleted.
const markerPath = ownFolder + "/place.json"

// connectPatience is how long a service gets to answer when it is connected.
const connectPatience = time.Minute

type marker struct {
	About string `json:"about"`
	ID    string `json:"id"`
}

const markerAbout = "Split Sink keeps synced folders here, and knows the place by this file. Don't delete it."

// put readies a place's rclone remote.
func (c *Cloud) put(nickname string, r Recipe, answers map[string]string) error {
	options := maps.Clone(r.Options)
	if options == nil {
		options = map[string]string{}
	}
	maps.Copy(options, answers)
	delete(options, folderOption)
	for _, option := range obscured {
		if options[option] != "" {
			hidden, err := obscure.Obscure(options[option])
			if err != nil {
				return err
			}
			options[option] = hidden
		}
	}
	options["type"] = r.Backend
	c.storage.put(nickname, options)
	return nil
}

// baseOf is the folder in a service that holds all of Split Sink's, with a slash
// at the end unless it is the top one.
func baseOf(folder string) string {
	if folder == "" {
		return ""
	}
	return strings.TrimRight(folder, `/\`) + "/"
}

// checkAnswers returns the answers to a recipe's questions, with its defaults.
func checkAnswers(r Recipe, given map[string]string) (map[string]string, error) {
	answers := map[string]string{}
	for _, q := range r.Ask {
		answer, found := given[q.Option]
		if q.Kind != AskSecret {
			answer = strings.TrimSpace(answer)
		}
		if !found || answer == "" && !q.Optional {
			answer = q.Default
		}
		switch {
		case answer == "" && !q.Optional:
			return nil, fmt.Errorf("%s is missing", q.Label)
		case strings.ContainsAny(answer, "\r\n\x00"):
			return nil, fmt.Errorf("%s has to be one line", q.Label)
		case q.Kind == AskChoice && answer != "" && !slices.Contains(q.Choices, answer):
			return nil, fmt.Errorf("%s: %q isn't one of the choices", q.Label, answer)
		case q.Kind == AskFolder && !filepath.IsAbs(answer):
			return nil, fmt.Errorf("%s: %s isn't a full path", q.Label, answer)
		}
		if answer != "" {
			answers[q.Option] = answer
		}
	}
	if r.Backend == "webdav" && answers["user"] != "" && strings.HasPrefix(answers["url"], "http://") && !isLocalAddress(answers["url"]) {
		return nil, errors.New("the address starts with http://, so anyone on the way could read the password; use https://")
	}
	return answers, nil
}

func isLocalAddress(url string) bool {
	return strings.HasPrefix(url, "http://127.0.0.1:") || strings.HasPrefix(url, "http://localhost:")
}

// Connect connects a place under nickname, or changes how one is reached. It
// looks at the place first, and marks it.
func (c *Cloud) Connect(ctx context.Context, nickname, recipeID string, given map[string]string) error {
	if !validNickname(nickname) {
		return errors.New("a nickname can use lowercase letters, numbers and hyphens")
	}
	before, known := c.account(nickname)
	if known && before.Recipe != recipeID {
		return fmt.Errorf("there is another account called %s; choose another nickname", nickname)
	}
	r, err := c.recipe(recipeID)
	if err != nil {
		return err
	}
	answers, err := checkAnswers(r, given)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, connectPatience)
	defer cancel()

	// Under a name of its own, so that a failure leaves the account as it was.
	trial := "connecting-" + nickname
	defer c.storage.DeleteSection(sectionFor(trial))
	options := maps.Clone(answers)
	if r.Backend == "sftp" {
		// From now on it has to be this very server.
		if key := c.hostKeys(before, answers); key != "" {
			options["host_keys"] = key
		} else {
			options["pin_host_key"] = "true"
		}
	}
	if err := c.put(trial, r, options); err != nil {
		return err
	}
	id, err := mark(ctx, sectionFor(trial)+":"+baseOf(answers[folderOption]), before.Place)
	if err != nil {
		return err
	}
	if key, found := c.storage.GetValue(sectionFor(trial), "host_keys"); found {
		answers["host_keys"] = key
	}
	raw, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	return c.add(Account{Name: nickname, Recipe: r.ID, Service: r.Name, Variant: variant(answers), Where: where(r, answers), Place: id}, string(raw))
}

// variant is which kind of a service the answers are for.
func variant(answers map[string]string) string {
	for _, option := range recipes.VariantOptions {
		if answers[option] != "" {
			return answers[option]
		}
	}
	return ""
}

// hostKeys are those that an account's server had when it was first connected, or
// "" if this is another server.
func (c *Cloud) hostKeys(before Account, answers map[string]string) string {
	if before.Name == "" {
		return ""
	}
	login, err := c.secrets.Get(secretFor(before))
	var old map[string]string
	if err != nil || json.Unmarshal([]byte(login), &old) != nil || old["host"] != answers["host"] || old["port"] != answers["port"] {
		return ""
	}
	return old["host_keys"]
}

// where describes a place for the user, without who logs in.
func where(r Recipe, answers map[string]string) string {
	secret := func(option string) bool {
		return slices.ContainsFunc(r.Ask, func(q Question) bool { return q.Option == option && q.Kind == AskSecret })
	}
	parts := []string{}
	for _, option := range []string{"host", "url", "endpoint", folderOption} {
		if value := answers[option]; value != "" && !secret(option) {
			if at := strings.LastIndex(value, "@"); at >= 0 && option != folderOption {
				value = value[at+1:] // a login in an address
			}
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, " ")
}

// mark finds out which place this is, and marks a new one. want is what it has to
// be, or "".
func mark(ctx context.Context, base, want string) (string, error) {
	f, err := fs.NewFs(ctx, base)
	if err != nil {
		return "", err
	}
	if _, err := f.List(ctx, ""); err != nil {
		return "", fmt.Errorf("the folder can't be opened: %w", err)
	}
	id, err := readMarker(ctx, base)
	switch {
	case err == nil && want != "" && id != want:
		return "", errors.New("this is another place than before; connect it under another nickname")
	case err == nil:
		return id, nil
	case !errors.Is(err, ErrPlaceGone):
		return "", err
	case want != "":
		return "", errors.New("Split Sink's folder isn't in this place, so it is another one than before; connect it under another nickname")
	}
	raw, err := json.MarshalIndent(marker{About: markerAbout, ID: uuid.NewString()}, "", "  ")
	if err != nil {
		return "", err
	}
	info := object.NewStaticObjectInfo(markerPath, time.Now(), int64(len(raw)), true, nil, f)
	if _, err := f.Put(ctx, bytes.NewReader(raw), info); err != nil {
		return "", fmt.Errorf("nothing can be written there: %w", err)
	}
	return readMarker(ctx, base) // another PC may have been quicker
}

// readMarker is the ID of a place, or ErrPlaceGone if it has none.
func readMarker(ctx context.Context, base string) (string, error) {
	f, err := fs.NewFs(ctx, base)
	if err != nil {
		return "", err
	}
	o, err := f.NewObject(ctx, markerPath)
	if isNotFound(err) {
		return "", ErrPlaceGone
	}
	if err != nil {
		return "", err
	}
	in, err := o.Open(ctx)
	if err != nil {
		return "", err
	}
	raw, err := io.ReadAll(io.LimitReader(in, 4096))
	if err := errors.Join(err, in.Close()); err != nil {
		return "", err
	}
	var m marker
	if err := json.Unmarshal(raw, &m); err != nil || m.ID == "" {
		return "", fmt.Errorf("%w: %s is damaged", ErrPlaceGone, markerPath)
	}
	return m.ID, nil
}

// check is an error if an account's place isn't the one it was connected to.
func (c *Cloud) check(ctx context.Context, a Account, base string) error {
	if a.IsGoogle() {
		return nil
	}
	id, err := readMarker(ctx, base)
	switch {
	case err != nil && a.Recipe == "folder":
		return fmt.Errorf("%w: %s", ErrPlaceGone, a.Where) // whatever Windows says of it
	case err != nil:
		return err
	case id != a.Place:
		return fmt.Errorf("%w: another one is at %s now", ErrPlaceGone, a.Where)
	}
	return nil
}
