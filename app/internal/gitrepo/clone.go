package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CloneName is the folder name for the repository at address, as git would
// choose it: "film" for https://github.com/ann/film.git.
func CloneName(address string) (string, error) {
	name := strings.TrimRight(strings.TrimSpace(address), `/\`)
	name = strings.TrimSuffix(name, ".git")
	name = strings.TrimRight(name, `/\`) // .../film/.git
	if i := strings.LastIndexAny(name, `/\:`); i >= 0 {
		name = name[i+1:]
	}
	if name == "" || !filepath.IsLocal(name) || strings.Trim(name, ".") == "" || strings.ContainsAny(name, `<>"|?*`) {
		return "", errors.New("that isn't the address of a git repository")
	}
	return name, nil
}

// Clone copies the repository at address to dir, which must be empty or not
// exist yet. If it fails or is cancelled, dir is left as it was. Git asks for a login in a
// window of its own.
func Clone(ctx context.Context, address, dir string) error {
	address = strings.TrimSpace(address)
	// Git would make an empty repository of it.
	if strings.EqualFold(filepath.Clean(address), dir) {
		return errors.New("a repository can't be cloned to where it is")
	}
	exe, err := findGit()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	existed := err == nil
	if len(entries) > 0 {
		return fmt.Errorf("%s is there already, and isn't empty", dir)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r := &Repo{exe: exe, root: filepath.Dir(dir)}
	// After "--", an address can't be taken for an option.
	_, err = r.git(ctx, "clone", "--quiet", "--", address, dir)
	if err != nil {
		return errors.Join(err, removeClone(dir, existed))
	}
	return nil
}

// removeClone deletes what a failed clone left, but not dir itself if keep is
// set. The programs git started may
// hold on to it for a moment.
func removeClone(dir string, keep bool) error {
	var err error
	for range 20 {
		if err = os.RemoveAll(dir); err == nil && keep {
			err = os.Mkdir(dir, 0o755)
		}
		if err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}
