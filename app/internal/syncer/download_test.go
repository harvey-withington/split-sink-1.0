package syncer

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

func folders(p Project) map[string]Folder {
	out := map[string]Folder{}
	for _, f := range p.Folders {
		out[f.Path] = f
	}
	return out
}

func code(f Folder) Code {
	if f.Problem == nil {
		return ""
	}
	return f.Problem.Code
}

func TestDownload(t *testing.T) {
	t.Parallel()
	offline := &net.OpError{Op: "dial", Err: errors.New("no network")}
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal", "audio": "work", "gone": "personal"})
	s.add(t, root)
	synced := s.syncNow(t, root)
	before, err := os.ReadFile(filepath.Join(root, ".split-sink", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Never synced: nobody knows where it is in Drive.
	write(t, filepath.Join(root, "new", "a.txt"), "x")
	err = s.Edit(t.Context(), root, func(p *project.Project) error {
		return errors.Join(p.SetRoute("new", project.Cloud, "personal"), p.SetRoute("cache", project.Nowhere, ""))
	})
	if err != nil {
		t.Fatal(err)
	}
	f.download = func(_ context.Context, n int, job cloud.Copy) ([]string, error) {
		switch {
		case strings.HasSuffix(job.RemotePath, "gone"):
			return nil, cloud.ErrNotInDrive
		case strings.HasSuffix(job.RemotePath, "audio"):
			return []string{"take.wav"}, nil
		case n == 1:
			return nil, offline // once
		}
		return nil, nil
	}
	uploads := len(f.jobs)
	s.Download(root, "")
	got := s.wait(t, root, settled)
	if got.Status != Failed || !got.LastSync.Equal(synced.LastSync) || len(f.jobs) != uploads {
		t.Errorf("project: %+v", got)
	}
	list := folders(got)
	for path, want := range map[string]struct {
		status  Status
		code    Code
		inDrive bool
	}{
		"assets": {Downloaded, "", true},
		"audio":  {Downloaded, "", true},
		"gone":   {Failed, NotInDrive, true},
		"new":    {Failed, NoDriveFolder, false},
		"cache":  {Idle, "", false},
	} {
		if f := list[path]; f.Status != want.status || code(f) != want.code || f.InDrive != want.inDrive {
			t.Errorf("%s: %+v", path, f)
		}
	}
	if !reflect.DeepEqual(list["audio"].Differs, []string{"take.wav"}) {
		t.Errorf("differs: %+v", list["audio"])
	}

	// One folder leaves the others as they are.
	f.mu.Lock()
	f.downloads, f.download = nil, func(context.Context, int, cloud.Copy) ([]string, error) { return []string{"clip.bin"}, nil }
	f.mu.Unlock()
	s.Download(root, "assets")
	got = s.wait(t, root, func(p Project) bool { return settled(p) && len(folders(p)["assets"].Differs) == 1 })
	if len(f.downloads) != 1 || f.downloads[0].Folder != filepath.Join(root, "assets") || code(folders(got)["gone"]) != NotInDrive {
		t.Errorf("one folder: %+v %+v", f.downloads, got)
	}

	after, err := os.ReadFile(filepath.Join(root, ".split-sink", "project.json"))
	if err != nil || !strings.Contains(string(before), "Split Sink/video/assets") || !strings.Contains(string(after), "Split Sink/video/assets") {
		t.Errorf("project file: %s %v", after, err)
	}
}

func TestPausedDownloadCarriesOn(t *testing.T) {
	t.Parallel()
	started := make(chan struct{}, 10)
	f := &fakeCloud{download: func(ctx context.Context, n int, _ cloud.Copy) ([]string, error) {
		started <- struct{}{}
		if n > 1 {
			return nil, nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	s.syncNow(t, root)
	s.Download(root, "")
	<-started
	s.SetPaused(true)
	s.wait(t, root, func(p Project) bool { return p.Status == Queued })
	s.SetPaused(false)
	if got := s.wait(t, root, func(p Project) bool { return p.Status == Downloaded }); len(f.downloads) != 2 || len(f.jobs) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestNewerInDrive(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{upload: func(_ context.Context, _ int, job cloud.Copy) (cloud.Left, error) {
		if job.Replace {
			return cloud.Left{}, nil
		}
		return cloud.Left{Newer: []string{"clip.bin"}}, nil
	}}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	got := s.syncNow(t, root)
	if folder := got.Folders[0]; got.Status != Failed || code(folder) != NewerInDrive || !slices.Equal(folder.Newer, []string{"clip.bin"}) {
		t.Errorf("got %+v", got)
	}
	s.Replace(root, "assets")
	if got := s.wait(t, root, func(p Project) bool { return p.Status == Synced }); len(got.Folders[0].Newer) != 0 {
		t.Errorf("replaced: %+v", got)
	}
	// That was for once.
	if got := s.syncNow(t, root); got.Status != Failed {
		t.Errorf("replaced without being asked again: %+v", got)
	}
}

// A clone that syncs before it downloads must not claim new Drive folders for
// what isn't there.
func TestMissingFolderGetsNoDriveFolder(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal", "audio": "work"})
	if err := os.RemoveAll(filepath.Join(root, "audio")); err != nil {
		t.Fatal(err)
	}
	s.add(t, root)
	got := folders(s.syncNow(t, root))
	if code(got["audio"]) != FolderMissing || got["audio"].InDrive || !got["assets"].InDrive || len(f.folders) != 1 {
		t.Errorf("got %+v, folders %v", got, f.folders)
	}
}

// The version has to say where the folders are, for another PC to get them.
func TestSavedVersionNamesDriveFolders(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	git(t, root, "init", "--quiet")
	s.add(t, root)
	saved, unnamed, err := s.SaveVersion(t.Context(), root, "first")
	if err != nil || !saved || unnamed {
		t.Fatalf("%v %v %v", saved, unnamed, err)
	}
	if file := git(t, root, "show", "HEAD:.split-sink/project.json"); !strings.Contains(file, "Split Sink/video/assets") {
		t.Errorf("in git: %s", file)
	}
	if got := s.wait(t, root, func(Project) bool { return true }); !got.Folders[0].InDrive || len(f.jobs) != 0 {
		t.Errorf("got %+v", got)
	}
}
