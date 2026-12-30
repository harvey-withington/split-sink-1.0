package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/swap"
)

const knownFile = "projects.json"

// known is a project this PC has used, as kept in projects.json.
type known struct {
	Root     string    `json:"root"`
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	LastSync time.Time `json:"lastSync"`
	// Copy is the text of its project file when that was last read, to repair it with.
	Copy string `json:"copy,omitempty"`
}

type knownDoc struct {
	Version  int     `json:"version"`
	Projects []known `json:"projects"`
}

func loadKnown(dir string) ([]known, error) {
	raw, err := swap.Read(filepath.Join(dir, knownFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc knownDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", knownFile, err)
	}
	return doc.Projects, nil
}

func saveKnown(dir string, projects []known) error {
	raw, err := json.MarshalIndent(knownDoc{Version: 1, Projects: projects}, "", "  ")
	if err != nil {
		return err
	}
	return swap.Write(filepath.Join(dir, knownFile), raw, 0o600)
}

func sameRoot(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

func indexOf(projects []known, root string) int {
	return slices.IndexFunc(projects, func(k known) bool { return sameRoot(k.Root, root) })
}

// identify records p's id and name. If another folder has the same id, it is
// either where the project was before it moved, and is replaced, or the
// original that p was copied from: syncing both would mix their files in Drive.
func identify(projects []known, p *project.Project) ([]known, error) {
	projects = slices.Clone(projects)
	entry := known{Root: p.Root}
	if i := indexOf(projects, p.Root); i >= 0 {
		entry = projects[i]
	}
	if p.ID != "" {
		for i, k := range projects {
			if k.ID != p.ID || sameRoot(k.Root, p.Root) {
				continue
			}
			other, err := project.Load(k.Root)
			if err == nil && other.ID == p.ID {
				return nil, errCopied{k.Root}
			}
			if err != nil && !errors.Is(err, project.ErrNotProject) {
				return nil, err // can't tell
			}
			if err != nil {
				entry.LastSync = k.LastSync
				projects = slices.Delete(projects, i, i+1)
			}
			break
		}
	}
	entry.ID, entry.Name = p.ID, p.Name
	if text, err := p.Text(); err == nil {
		entry.Copy = text
	}
	if i := indexOf(projects, p.Root); i >= 0 {
		projects[i] = entry
		return projects, nil
	}
	return append(projects, entry), nil
}
