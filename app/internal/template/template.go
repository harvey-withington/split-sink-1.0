// Package template makes a project from a Folder Templates template: a folder with
// .ft/template.json in it. The engine is Folder Templates' own; what is here
// is what a synced project needs on top of it.
package template

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	engine "github.com/harvey-withington/folder-templates-2.0/engine"

	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// ErrExists means that the project folder is there already.
var ErrExists = errors.New("this project is there already; choose another name or folder")

// projectFile is where a project's file is, from its folder.
const projectFile = ".split-sink/project.json"

// Question is something to ask for a new project.
type Question struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
	Default     string `json:"default"`
	// Required answers are for the name of a file or folder.
	Required bool `json:"required"`
}

// Form is what the window needs to ask for a template.
type Form struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Questions   []Question `json:"questions"`
	// Parent is where the template says its projects go.
	Parent string `json:"parent"`
}

// Plan is what a template would make.
type Plan struct {
	// Folder is the one that the template makes, and Project the one that is synced:
	// the same, or a version's folder in it.
	Folder  string `json:"folder"`
	Project string `json:"project"`
	Files   int    `json:"files"`
	// Accounts are those that folders of the project go to.
	Accounts []string `json:"accounts"`
}

// Template is a template folder.
type Template struct{ t *engine.Template }

// Open reads the template at dir. It is nil if dir isn't one.
func Open(dir string) (*Template, error) {
	t, err := engine.Load(dir)
	if errors.Is(err, engine.ErrNotATemplate) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Template{t}, errors.Join(t.Validate()...)
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Form is what to ask.
func (t *Template) Form() Form {
	f := Form{Name: t.t.Name, Description: t.t.Description, Questions: []Question{}, Parent: engine.ResolveDefaultTarget(t.t)}
	for _, p := range t.t.Parameters {
		if !p.Internal() {
			f.Questions = append(f.Questions, Question{
				Name: p.Name, Label: text(p.Prompt), Placeholder: text(p.Placeholder), Default: text(p.DefaultValue),
				Required: p.ReplaceInFileNames,
			})
		}
	}
	return f
}

// Plan says what Make would make in parent, and changes nothing. It is ErrExists,
// with the plan, if that can't be.
func (t *Template) Plan(parent string, values map[string]string) (Plan, error) {
	if root, err := project.FindRoot(parent); err == nil {
		return Plan{}, fmt.Errorf("%s is in the project %s; a project can't be in another one", parent, root)
	} else if !errors.Is(err, project.ErrNotProject) {
		return Plan{}, err
	}
	preview, err := engine.PreviewAt(t.t, parent, values, nil, nil)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Folder: preview.RootPath, Accounts: []string{}}
	entries, err := t.wanted(preview, values)
	if err != nil {
		return plan, err
	}
	inside, file := projectIn(preview.RootName, entries)
	plan.Project = filepath.Join(parent, filepath.FromSlash(inside))
	for _, e := range entries {
		if !e.IsDir {
			plan.Files++
		}
	}
	if file != nil {
		raw, err := t.read(*file, values)
		if err != nil {
			return plan, err
		}
		p, err := project.Parse(raw)
		if err != nil {
			return plan, fmt.Errorf("%s in the template: %w", projectFile, err)
		}
		for _, r := range p.Routes {
			if r.To == project.Cloud && !slices.Contains(plan.Accounts, r.Account) {
				plan.Accounts = append(plan.Accounts, r.Account)
			}
		}
	}
	if _, err := os.Lstat(plan.Project); !errors.Is(err, fs.ErrNotExist) {
		return plan, errors.Join(err, ErrExists)
	}
	return plan, nil
}

// wanted leaves out what belongs to the template folder itself: its git
// repository, and that it is a project of its own.
func (t *Template) wanted(preview *engine.PreviewResult, values map[string]string) ([]engine.PreviewEntry, error) {
	drop := map[string]bool{preview.RootName + "/.git": true, preview.RootName + "/.split-sink/local": true}
	own := preview.RootName + "/" + projectFile
	for _, e := range preview.Entries {
		if e.OutputRel != own || e.IsDir {
			continue
		}
		raw, err := t.read(e, values)
		if err != nil {
			return nil, err
		}
		// One that is meant for new projects has no id yet.
		if p, err := project.Parse(raw); err == nil && p.ID != "" {
			drop[own] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(preview.Entries), func(e engine.PreviewEntry) bool {
		for part := e.OutputRel; part != "."; part = path.Dir(part) {
			if drop[part] {
				return true
			}
		}
		return false
	}), nil
}

// read is what a file of the template becomes.
func (t *Template) read(e engine.PreviewEntry, values map[string]string) ([]byte, error) {
	if !e.Processed {
		return os.ReadFile(filepath.Join(t.t.Dir(), filepath.FromSlash(e.SourceRel)))
	}
	_, after, err := engine.RenderFile(t.t, e.SourceRel, values, nil, nil)
	return []byte(after), err
}

// projectIn finds the folder that is the project, and its project file if it has
// one. A template can make a folder for all versions of a project with the
// first version in it, which is then the project.
func projectIn(root string, entries []engine.PreviewEntry) (folder string, file *engine.PreviewEntry) {
	var top []engine.PreviewEntry
	for i, e := range entries {
		if e.OutputRel == "" || e.OutputRel == root {
			continue
		}
		if path.Dir(e.OutputRel) == root {
			top = append(top, e)
		}
		found, is := strings.CutSuffix(e.OutputRel, "/"+projectFile)
		if is && !e.IsDir && (file == nil || len(found) < len(folder)) {
			folder, file = found, &entries[i]
		}
	}
	if file != nil {
		return folder, file
	}
	if len(top) == 1 && top[0].IsDir {
		return top[0].OutputRel, nil
	}
	return root, nil
}

// Make makes the project in parent. It is made beside its place and then moved
// there, so that a failure leaves nothing. A folder that is there already gets
// the new project in it, and none of its files change.
func (t *Template) Make(ctx context.Context, parent string, values map[string]string) (plan Plan, err error) {
	if plan, err = t.Plan(parent, values); err != nil {
		return plan, err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return plan, err
	}
	stage, err := os.MkdirTemp(parent, ".split-sink-new-")
	if err != nil {
		return plan, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(stage)) }()
	if _, err := engine.GenerateContext(ctx, t.t, stage, values, nil, nil); err != nil {
		return plan, err
	}
	preview, err := engine.PreviewAt(t.t, parent, values, nil, nil)
	if err != nil {
		return plan, err
	}
	entries, err := t.wanted(preview, values)
	if err != nil {
		return plan, err
	}
	keep := map[string]bool{}
	for _, e := range entries {
		keep[e.OutputRel] = true
	}
	made := filepath.Join(stage, preview.RootName)
	for _, e := range slices.Backward(preview.Entries) { // what is in a folder comes after it
		if e.OutputRel != "" && e.OutputRel != preview.RootName && !keep[e.OutputRel] {
			if err := os.RemoveAll(filepath.Join(stage, filepath.FromSlash(e.OutputRel))); err != nil {
				return plan, err
			}
		}
	}
	return plan, move(made, plan.Folder)
}

// move moves a folder to where there may be one already. What is there stays.
func move(from, to string) error {
	info, err := os.Lstat(to)
	if errors.Is(err, fs.ErrNotExist) {
		return os.Rename(from, to)
	}
	if err != nil {
		return err
	}
	source, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !source.IsDir() {
		return nil // skipped
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is a file, where the template has a folder", to)
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := move(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
