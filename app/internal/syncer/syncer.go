// Package syncer syncs projects one at a time: cloud folders to Drive, then
// saved versions to the git remote. It also downloads what a PC lacks. It knows
// nothing of the UI.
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
	Upload(ctx context.Context, job cloud.Copy, report func(cloud.Progress)) (cloud.Left, error)
	Download(ctx context.Context, job cloud.Copy, report func(cloud.Progress)) (differs []string, err error)
	Exists(ctx context.Context, account, remotePath string) (bool, error)
	MakeFolder(ctx context.Context, account, remotePath string) error
}

// job is a project's turn in the queue.
type job struct {
	root string
	// download fetches the files this PC lacks, instead of syncing: all of
	// them, or only those of folder.
	download bool
	folder   string
}

// Syncer is the queue, and the projects this PC knows.
type Syncer struct {
	cloud   Cloud
	dir     string
	changed func()
	waits   []time.Duration // before each repeat of an upload that failed

	// Finished, if set before Run, hears of every sync and download that got
	// to its end.
	Finished func(p Project, download bool)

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
	queue   []job
	untrack map[string][]string // by root; folders to take out of git
	replace map[string][]string // by root; folders to upload over newer files
	running job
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
		waits:   []time.Duration{5 * time.Second, 30 * time.Second},
		wake:    make(chan struct{}, 1),
		states:  map[string]Project{},
		untrack: map[string][]string{},
		replace: map[string][]string{},
	}, nil
}

// Run syncs whatever is queued until ctx ends.
func (s *Syncer) Run(ctx context.Context) {
	s.readAll()
	for ctx.Err() == nil {
		jobCtx, j := s.next(ctx)
		if j.root == "" {
			select {
			case <-ctx.Done():
			case <-s.wake:
			}
			continue
		}
		s.changed()
		if j.download {
			s.download(jobCtx, j)
		} else {
			s.sync(jobCtx, j.root)
		}
		finished := jobCtx.Err() == nil
		s.finish(jobCtx)
		s.changed()
		if finished && s.Finished != nil {
			s.Finished(s.project(j.root), j.download)
		}
	}
}

func (s *Syncer) next(ctx context.Context) (context.Context, job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paused || len(s.queue) == 0 {
		return nil, job{}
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
	s.running, s.cancel = job{}, nil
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
	if s.running.root != "" && sameRoot(s.running.root, root) {
		return errors.New("this project is syncing")
	}
	err := s.saveLocked(slices.DeleteFunc(slices.Clone(s.known), func(k known) bool { return sameRoot(k.Root, root) }))
	if err != nil {
		return err
	}
	s.queue = slices.DeleteFunc(s.queue, func(j job) bool { return sameRoot(j.root, root) })
	maps.DeleteFunc(s.states, func(r string, _ Project) bool { return sameRoot(r, root) })
	for _, asked := range []map[string][]string{s.untrack, s.replace} {
		maps.DeleteFunc(asked, func(r string, _ []string) bool { return sameRoot(r, root) })
	}
	return nil
}

// Sync queues a project that Add has accepted. One that is already waiting
// isn't queued twice; one that is running syncs again afterwards.
func (s *Syncer) Sync(root string) { s.enqueue(job{root: root}, nil, "") }

// StopTracking queues a sync that ends by taking a routed folder out of git,
// if everything in it was uploaded. Its files on this PC stay.
func (s *Syncer) StopTracking(root, folder string) {
	s.enqueue(job{root: root}, s.untrack, folder)
}

// Replace queues a sync that uploads a routed folder's files also where Drive
// has newer ones, which are kept with the old versions.
func (s *Syncer) Replace(root, folder string) {
	s.enqueue(job{root: root}, s.replace, folder)
}

// Download queues fetching the files this PC lacks from Drive: those of one
// routed folder, or of all with "". It never changes a file that is here.
func (s *Syncer) Download(root, folder string) {
	s.enqueue(job{root: root, download: true, folder: folder}, nil, "")
}

// SyncAll queues every known project.
func (s *Syncer) SyncAll() {
	s.mu.Lock()
	projects := slices.Clone(s.known)
	s.mu.Unlock()
	for _, k := range projects {
		s.enqueue(job{root: k.Root}, nil, "")
	}
}

// enqueue adds j to the queue, and folder to what was asked of its sync.
func (s *Syncer) enqueue(j job, asked map[string][]string, folder string) {
	s.mu.Lock()
	if i := indexOf(s.known, j.root); i >= 0 {
		j.root = s.known[i].Root // one spelling, as it is a key
	}
	if asked != nil && !slices.Contains(asked[j.root], folder) {
		asked[j.root] = append(asked[j.root], folder)
	}
	if !slices.Contains(s.queue, j) {
		s.queue = append(s.queue, j)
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
// back to the front of the queue; what it had uploaded isn't sent again.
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
		case s.running.root == k.Root && s.running.download:
			state.Status = Downloading
		case s.running.root == k.Root:
			state.Status = Syncing
		case slices.ContainsFunc(s.queue, func(j job) bool { return j.root == k.Root }):
			state.Status = Queued
		}
		state.Folders = append([]Folder{}, state.Folders...)
		state.Problems = append([]Problem{}, state.Problems...)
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
