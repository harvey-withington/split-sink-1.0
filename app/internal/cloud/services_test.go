package cloud

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/rclone/rclone/cmd/serve/ftp"
	_ "github.com/rclone/rclone/cmd/serve/s3"
	_ "github.com/rclone/rclone/cmd/serve/sftp"
	_ "github.com/rclone/rclone/cmd/serve/webdav"
	"github.com/rclone/rclone/fs/rc"
)

// Every service that folders can go to has to pass the same tests of a sync.
// They run against real servers on this PC, which rclone brings along. Each
// serves a folder, so that the tests can see and change what is "there".

const (
	testUser     = "ann"
	testPassword = "a pass: word"
	testKey      = "AKIDEXAMPLE"
	testSecret   = "secretsecretsecret"
)

// service is a running server that is connected as an account.
type service struct {
	name  string
	cloud *Cloud
	disk  string // what it serves, as far as the account goes
}

func serve(t *testing.T, params rc.Params) (addr string) {
	t.Helper()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr = free.Addr().String() // one server doesn't tell which port it chose
	if err := free.Close(); err != nil {
		t.Fatal(err)
	}
	params["addr"] = addr
	params["dir_cache_time"] = serverMemory.String()
	out, err := rc.Calls.Get("serve/start").Fn(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := rc.Calls.Get("serve/stop").Fn(context.Background(), rc.Params{"id": out["id"]}); err != nil {
			t.Log(err)
		}
	})
	return addr
}

// serverMemory is how long a server takes to notice what a test does to its files.
// With none at all it would be busy with nothing else.
const serverMemory = 5 * time.Millisecond

// answersFor starts a server and says how to connect to it.
func answersFor(t *testing.T, name, disk string) map[string]string {
	t.Helper()
	hostPort := func(params rc.Params) (host, port string) {
		host, port, _ = strings.Cut(serve(t, params), ":")
		return host, port
	}
	switch name {
	case "folder":
		return map[string]string{"folder": disk}
	case "webdav":
		addr := serve(t, rc.Params{"type": name, "fs": disk, "user": testUser, "pass": testPassword})
		return map[string]string{"url": "http://" + addr, "user": testUser, "pass": testPassword}
	case "sftp", "ftp":
		params := rc.Params{"type": name, "fs": disk, "user": testUser, "pass": testPassword}
		if name == "sftp" {
			params["authorized_keys"] = "" // not those of whoever runs the tests
		}
		host, port := hostPort(params)
		return map[string]string{"host": host, "port": port, "user": testUser, "pass": testPassword, "explicit_tls": "false"}
	case "s3":
		if err := os.Mkdir(filepath.Join(disk, "bucket"), 0o755); err != nil {
			t.Fatal(err)
		}
		addr := serve(t, rc.Params{"type": name, "fs": disk, "auth_key": []string{testKey + "," + testSecret}})
		return map[string]string{
			"provider": "Other", "endpoint": "http://" + addr, "folder": "bucket",
			"access_key_id": testKey, "secret_access_key": testSecret,
		}
	}
	t.Fatal(name)
	return nil
}

func startService(t *testing.T, name string) *service {
	t.Helper()
	s := &service{name: name, cloud: openTest(t, &MemorySecrets{}, nil), disk: t.TempDir()}
	if err := s.cloud.Connect(t.Context(), "my-"+name, name, answersFor(t, name, s.disk)); err != nil {
		t.Fatal(err)
	}
	if name == "s3" {
		s.disk = filepath.Join(s.disk, "bucket")
	}
	return s
}

// everywhere runs a test of a sync with a plain folder in place of Drive, as the
// app has always done, and then with every service.
func everywhere(t *testing.T, test func(t *testing.T, newWorld func(*testing.T) *world)) {
	t.Run("drive", func(t *testing.T) { test(t, newWorld) })
	for _, name := range []string{"folder", "s3", "sftp", "webdav", "ftp"} {
		t.Run(name, func(t *testing.T) {
			s := startService(t, name)
			worlds := 0
			test(t, func(t *testing.T) *world {
				worlds++
				base := "Split Sink/world " + strconv.Itoa(worlds)
				w := &world{
					t: t, drive: filepath.Join(s.disk, base, "drive"), old: filepath.Join(s.disk, base, "old"),
					source: "my-" + name, setsTime: name == "webdav" || name == "ftp", toTheSecond: name == "sftp",
					account: "my-" + name, remote: base + "/drive", place: s.cloud.Accounts()[0].Place,
				}
				w.run = func(ctx context.Context, job Job, run string, report func(Progress)) (Result, error) {
					time.Sleep(2 * serverMemory)
					job.Previous = base + "/old/" + run
					return s.cloud.Sync(ctx, job, report)
				}
				return w
			})
		})
	}
}

// What a service can't tell has to be found out, never assumed.
func TestChangeOfTheSameSize(t *testing.T) {
	everywhere(t, func(t *testing.T, newWorld func(*testing.T) *world) {
		w := newWorld(t)
		one, two := w.pc(), w.pc()
		one.write("a.txt", "aaaa")
		one.write("b.txt", "bbbb")
		one.sync()
		two.sync()
		waitForClock(w)
		two.write("a.txt", "AAAA")
		two.sync()
		one.sync()
		if got := content(t, one.path("a.txt")); got != "AAAA" {
			t.Errorf("the change didn't arrive: %q", got)
		}
		if one.sync(); one.last.Files != 0 {
			t.Errorf("copied again: %+v", one.last)
		}
	})
}

func TestPlaceThatIsGoneNeverDeletes(t *testing.T) {
	for _, name := range []string{"folder", "s3", "sftp", "webdav", "ftp"} {
		t.Run(name, func(t *testing.T) {
			s := startService(t, name)
			dir := t.TempDir()
			local := filepath.Join(dir, "footage")
			sync := func() error {
				time.Sleep(2 * serverMemory)
				_, err := s.cloud.Sync(t.Context(), Job{
					Account: "my-" + name, Folder: local, RemotePath: "Split Sink/film/footage", Previous: "Split Sink/_previous/1",
					Private: filepath.Join(dir, "private"), PreviousHere: filepath.Join(dir, "old"),
				}, func(Progress) {})
				return err
			}
			write(t, filepath.Join(local, "only.txt"), []byte("the only one"))
			if err := sync(); err != nil {
				t.Fatal(err)
			}
			// Another drive under the same letter, or an emptied bucket.
			own := filepath.Join(s.disk, ownFolder)
			if err := os.Rename(own, own+" elsewhere"); err != nil {
				t.Fatal(err)
			}
			if err := sync(); !errors.Is(err, ErrPlaceGone) {
				t.Errorf("a sync: %v", err)
			}
			if _, err := s.cloud.Exists(t.Context(), "my-"+name, "Split Sink/film/footage"); !errors.Is(err, ErrPlaceGone) {
				t.Errorf("looking for a folder: %v", err)
			}
			if err := s.cloud.MakeFolder(t.Context(), "my-"+name, "Split Sink/film/footage"); !errors.Is(err, ErrPlaceGone) {
				t.Errorf("making a folder: %v", err)
			}
			expect(t, "here", local, map[string]string{"only.txt": "the only one"})
			if err := os.Rename(own+" elsewhere", own); err != nil {
				t.Fatal(err)
			}
			if err := sync(); err != nil {
				t.Errorf("back again: %v", err)
			}
			expect(t, "here", local, map[string]string{"only.txt": "the only one"})
		})
	}
}

// It goes while a sync is at work: after the check at the start.
func TestPlaceThatGoesDuringASync(t *testing.T) {
	w := newWorld(t)
	one := w.pc()
	one.write("only.txt", "the only one")
	one.sync()
	gone := errors.New("gone")
	if err := os.RemoveAll(w.drive); err != nil {
		t.Fatal(err)
	}
	w.stillThere = func() error { return gone }
	if _, err := one.try(t.Context(), nil); !errors.Is(err, gone) {
		t.Errorf("got %v", err)
	}
	// Even if that is only noticed at the deletion itself.
	one.write("b.txt", "b")
	w.stillThere = func() error { return nil }
	one.sync()
	if err := os.Remove(filepath.Join(w.drive, "b.txt")); err != nil {
		t.Fatal(err)
	}
	w.stillThere = func() error { return gone }
	if _, err := one.try(t.Context(), nil); !errors.Is(err, gone) {
		t.Errorf("got %v", err)
	}
	if content(t, one.path("b.txt")) != "b" {
		t.Error("deleted")
	}
}

func TestConnect(t *testing.T) {
	s := startService(t, "sftp")
	c := s.cloud
	secrets := c.secrets.(*MemorySecrets)
	login := secrets.secrets["place:my-sftp"]
	if !strings.Contains(login, "host_keys") || !strings.Contains(login, testPassword) {
		t.Errorf("stored: %s", login)
	}
	for _, file := range []string{accountsFile} {
		if text := content(t, filepath.Join(c.dir, file)); strings.Contains(text, testUser) || strings.Contains(text, testPassword) || !strings.Contains(text, "127.0.0.1") {
			t.Errorf("%s: %s", file, text)
		}
	}
	again, err := Open(c.dir, secrets)
	if err != nil || len(again.Accounts()) != 1 || again.Accounts()[0] != c.Accounts()[0] {
		t.Errorf("reopened: %+v %v", again.Accounts(), err)
	}

	var answers map[string]string
	mustUnmarshal(t, login, &answers)
	try := func(nickname, recipe string, change func(map[string]string)) error {
		given := map[string]string{}
		for k, v := range answers {
			given[k] = v
		}
		change(given)
		return again.Connect(t.Context(), nickname, recipe, given)
	}
	same := func(map[string]string) {}
	if err := try("my-sftp", "sftp", same); err != nil {
		t.Errorf("connected again: %v", err)
	}
	if err := try("my-sftp", "webdav", same); err == nil {
		t.Error("another service took over the nickname")
	}
	if err := try("my-sftp", "sftp", func(a map[string]string) { a["pass"] = "wrong" }); err == nil || strings.Contains(err.Error(), "wrong") {
		t.Errorf("a wrong password: %v", err)
	}
	if err := try("other", "sftp", func(a map[string]string) { a["folder"] = "nowhere" }); err == nil {
		t.Error("a folder that isn't there")
	}
	if err := os.Mkdir(filepath.Join(s.disk, "second"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := try("my-sftp", "sftp", func(a map[string]string) { a["folder"] = "second" }); err == nil {
		t.Error("the nickname went to another place")
	}
	if got := secrets.secrets["place:my-sftp"]; got != login {
		t.Errorf("a failure changed the login: %s", got)
	}
	if err := again.Remove("my-sftp"); err != nil || len(secrets.secrets) != 0 {
		t.Errorf("%v %v", secrets.secrets, err)
	}
}

// Nobody can put another server in the place of the one that was connected.
func TestAnotherServer(t *testing.T) {
	s := startService(t, "sftp")
	var answers map[string]string
	mustUnmarshal(t, s.cloud.secrets.(*MemorySecrets).secrets["place:my-sftp"], &answers)
	const otherKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	answers["host_keys"] = otherKey
	raw := mustMarshal(t, answers)
	if err := s.cloud.secrets.Set("place:my-sftp", raw); err != nil {
		t.Fatal(err)
	}
	if _, err := s.cloud.Exists(t.Context(), "my-sftp", "x"); err == nil {
		t.Error("it was let in")
	}
	delete(answers, "host_keys")
	if err := s.cloud.Connect(t.Context(), "my-sftp", "sftp", answers); err == nil {
		t.Error("connecting again was enough")
	}
}

func TestFolderInsideTheDestination(t *testing.T) {
	s := startService(t, "folder")
	inside := filepath.Join(s.disk, ownFolder, "film", "footage")
	write(t, filepath.Join(inside, "a.txt"), nil)
	if _, err := s.cloud.Sync(t.Context(), Job{Account: "my-folder", Folder: inside, RemotePath: "Split Sink/x", Private: t.TempDir()}, func(Progress) {}); err == nil {
		t.Error("it would sync with itself")
	}
}
