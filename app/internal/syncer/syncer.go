// Package syncer syncs projects one at a time, both ways: what goes to git with
// its online copy, and cloud folders with Drive. It knows nothing of the UI.
package syncer

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// errPaused stops the sync that is running when the user pauses.
var errPaused = errors.New("paused")

// Cloud is what a sync needs from package cloud.
type Cloud interface {
	Sync(ctx context.Context, job cloud.Job, report func(cloud.Progress)) (cloud.Result, error)
	Exists(ctx context.Context, account, remotePath string) (bool, error)
	MakeFolder(ctx context.Context, account, remotePath string) error
}

// Syncer is the queue, and the projects this PC knows.
type Syncer struct {
	cloud   Cloud
	dir     string
	changed func()
	waits   []time.Duration // before each repeat of a sync that failed

	// Finished, if set before Run, hears of every sync that got to its end.
	Finished func(Project)

	// Elsewhere, if set, lists the project folders that another app syncs. This
	// one leaves those alone.
	Elsewhere func() ([]string, error)

	wake chan struct{}

	// files is held to change a project file, .gitignore or git's index, so
	// that the window and a running sync don't undo each other's work.
	files sync.Mutex

	// choosing is held to give folders their place in Drive, or two at once
	// could choose different ones for the same project.
	choosing sync.Mutex

	mu      sync.Mutex
	known   []known
	states  map[string]Project // by root; what the last sync found
	asked   map[string]asked   // by root; for the next sync
	queue   []string           // roots
	running string             // a root, or ""
	cancel  context.CancelCauseFunc
	paused  bool
	stamp   time.Time // of the last folder for old versions
}

// Open reads the known projects from dir. changed is called, from any
// goroutine, whenever Projects has something new.
func Open(dir string, c Cloud, changed func()) (*Syncer, error) {
	projects, err := loadKnown(dir)
	if err != nil {
		return nil, err
	}
	return &Syncer{
		cloud: c, dir: dir, changed: changed, known: projects,
		waits:  []time.Duration{5 * time.Second, 30 * time.Second},
		wake:   make(chan struct{}, 1),
		states: map[string]Project{},
		asked:  map[string]asked{},
	}, nil
}

// Run syncs whatever is queued until ctx ends.
func (s *Syncer) Run(ctx context.Context) {
	s.readAll()
	for ctx.Err() == nil {
		jobCtx, root := s.next(ctx)
		if root == "" {
			select {
			case <-ctx.Done():
			case <-s.wake:
			}
			continue
		}
		s.changed()
		s.sync(jobCtx, root)
		finished := jobCtx.Err() == nil
		s.finish(jobCtx)
		s.changed()
		if finished && s.Finished != nil {
			s.Finished(s.project(root))
		}
	}
}

func (s *Syncer) next(ctx context.Context) (context.Context, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paused || len(s.queue) == 0 {
		return nil, ""
	}
	s.running, s.queue = s.queue[0], s.queue[1:]
	jobCtx, cancel := context.WithCancelCause(ctx)
	s.cancel = cancel
	return jobCtx, s.running
}

func (s *Syncer) finish(jobCtx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if errors.Is(context.Cause(jobCtx), errPaused) && !slices.Contains(s.queue, s.running) {
		s.queue = slices.Insert(s.queue, 0, s.running)
	}
	s.cancel(nil)
	s.running, s.cancel = "", nil
}

func (s *Syncer) identify(p *project.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	projects, err := identify(s.known, p)
	if err != nil {
		return err
	}
	return s.saveLocked(projects)
}

func (s *Syncer) saveLocked(projects []known) error {
	if slices.Equal(projects, s.known) {
		return nil
	}
	if err := saveKnown(s.dir, projects); err != nil {
		return err
	}
	s.known = projects
	return nil
}

// Forget takes a project off the list. Its files, here and in the cloud, stay.
func (s *Syncer) Forget(root string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != "" && sameRoot(s.running, root) {
		return errors.New("this project is syncing")
	}
	err := s.saveLocked(slices.DeleteFunc(slices.Clone(s.known), func(k known) bool { return sameRoot(k.Root, root) }))
	if err != nil {
		return err
	}
	s.queue = slices.DeleteFunc(s.queue, func(r string) bool { return sameRoot(r, root) })
	maps.DeleteFunc(s.states, func(r string, _ Project) bool { return sameRoot(r, root) })
	maps.DeleteFunc(s.asked, func(r string, _ asked) bool { return sameRoot(r, root) })
	return nil
}

// SyncAll queues every known project.
func (s *Syncer) SyncAll() {
	s.mu.Lock()
	projects := slices.Clone(s.known)
	s.mu.Unlock()
	for _, k := range projects {
		s.Sync(k.Root, "", "")
	}
}

// enqueue adds a listed root to the queue.
func (s *Syncer) enqueue(root string) {
	s.mu.Lock()
	if !slices.Contains(s.queue, root) {
		s.queue = append(s.queue, root)
	}
	s.mu.Unlock()
	s.poke()
	s.changed()
}

func (s *Syncer) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SetPaused stops syncing or carries on. The project that was syncing goes
// back to the front of the queue; what it had copied isn't copied again.
func (s *Syncer) SetPaused(paused bool) {
	s.mu.Lock()
	s.paused = paused
	if paused && s.cancel != nil {
		s.cancel(errPaused)
	}
	s.mu.Unlock()
	s.poke()
	s.changed()
}

// Paused reports whether syncing is paused.
func (s *Syncer) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// Projects lists the known projects and how they are doing.
func (s *Syncer) Projects() []Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Project, 0, len(s.known))
	for _, k := range s.known {
		state, found := s.states[k.Root]
		if !found {
			state.Status = Idle
		}
		state.Root, state.Name, state.LastSync = k.Root, k.Name, k.LastSync
		switch {
		case s.running == k.Root:
			state.Status = Syncing
		case slices.Contains(s.queue, k.Root):
			state.Status = Queued
		}
		state.Folders = append([]Folder{}, state.Folders...)
		state.Problems = append([]Problem{}, state.Problems...)
		state.Conflicts = append(noConflicts(), state.Conflicts...)
		state.TooLarge = append([]string{}, state.TooLarge...)
		out = append(out, state)
	}
	return out
}

// project is the last result for the project at root, even if it is queued
// again.
func (s *Syncer) project(root string) Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[root]
	state.Root = root
	if i := indexOf(s.known, root); i >= 0 {
		state.Name, state.LastSync = s.known[i].Name, s.known[i].LastSync
	}
	return state
}

// update changes a project's state and tells the UI.
func (s *Syncer) update(root string, change func(*Project)) {
	s.mu.Lock()
	state := s.states[root]
	state.Folders = slices.Clone(state.Folders) // Projects may have handed out the old one
	change(&state)
	s.states[root] = state
	s.mu.Unlock()
	s.changed()
}
