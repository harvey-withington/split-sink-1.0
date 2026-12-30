package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config"
	"github.com/rclone/rclone/lib/oauthutil"
	"golang.org/x/oauth2"
)

func write(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// openTest is a Cloud with a Google client, whose sign-in and refresh go to a
// stand-in for Google.
func openTest(t *testing.T, secrets SecretStore, tokens http.HandlerFunc) *Cloud {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, googleClientFile), []byte(`{"installed":{"client_id":"id","client_secret":"shh"}}`))
	c, err := Open(dir, secrets)
	if err != nil {
		t.Fatal(err)
	}
	if tokens != nil {
		server := httptest.NewServer(tokens)
		t.Cleanup(server.Close)
		c.endpoint = oauth2.Endpoint{AuthURL: server.URL + "/auth", TokenURL: server.URL, AuthStyle: oauth2.AuthStyleInParams}
	}
	return c
}

func reply(w http.ResponseWriter, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// approve plays the browser: it follows the sign-in URL's redirect.
func approve(t *testing.T, answer url.Values) func(string) {
	return func(raw string) {
		u, err := url.Parse(raw)
		if err != nil {
			t.Error(err)
			return
		}
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("access_type") != "offline" || q.Get("scope") != driveFileScope {
			t.Errorf("sign-in URL is missing something: %s", raw)
		}
		// A request without our state must not end the wait.
		if res, err := http.Get(q.Get("redirect_uri") + "?state=wrong&code=stolen"); err != nil || res.StatusCode != http.StatusNotFound {
			t.Errorf("wrong state: %v %v", res, err)
		}
		answer.Set("state", q.Get("state"))
		res, err := http.Get(q.Get("redirect_uri") + "?" + answer.Encode())
		if err != nil {
			t.Error(err)
			return
		}
		res.Body.Close()
	}
}

func TestSignInStoresLoginOnlyInSecrets(t *testing.T) {
	secrets := &MemorySecrets{}
	c := openTest(t, secrets, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code") != "the-code" || r.FormValue("code_verifier") == "" {
			t.Errorf("unexpected exchange: %v", r.Form)
		}
		reply(w, map[string]any{"access_token": "at-1", "refresh_token": "rt-1", "expires_in": 3600, "token_type": "Bearer", "scope": driveFileScope})
	})
	if err := c.SignIn(t.Context(), "personal", approve(t, url.Values{"code": {"the-code"}})); err != nil {
		t.Fatal(err)
	}
	if got, _ := secrets.Get("google:personal"); !strings.Contains(got, "rt-1") {
		t.Errorf("login not stored: %q", got)
	}
	err := filepath.WalkDir(c.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if bytes.Contains(raw, []byte("rt-1")) || bytes.Contains(raw, []byte("at-1")) {
			t.Errorf("%s holds a login", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	again, err := Open(c.dir, secrets)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Accounts(); len(got) != 1 || got[0] != googleAccount("personal") {
		t.Errorf("accounts after reopening: %v", got)
	}
}

func TestSignInRefusals(t *testing.T) {
	c := openTest(t, &MemorySecrets{}, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"access_token": "a", "refresh_token": "r", "scope": "openid"})
	})
	if err := c.SignIn(t.Context(), "x", approve(t, url.Values{"error": {"access_denied"}})); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Errorf("denied: %v", err)
	}
	if err := c.SignIn(t.Context(), "x", approve(t, url.Values{"code": {"c"}})); err == nil || !strings.Contains(err.Error(), "Drive access") {
		t.Errorf("no Drive scope: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if err := c.SignIn(ctx, "x", func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if got := c.Accounts(); len(got) != 0 {
		t.Errorf("a failed sign-in left an account: %v", got)
	}
}

// When a login expires, rclone refreshes it by itself. The new one has to
// reach the SecretStore, through the same path an upload uses.
func TestRefreshedLoginIsStored(t *testing.T) {
	secrets := &MemorySecrets{}
	c := openTest(t, secrets, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("refresh_token") != "rt-1" {
			t.Errorf("unexpected refresh: %v", r.Form)
		}
		reply(w, map[string]any{"access_token": "at-2", "expires_in": 3600, "token_type": "Bearer"})
	})
	old, _ := json.Marshal(oauth2.Token{AccessToken: "at-1", RefreshToken: "rt-1", Expiry: time.Now().Add(-time.Hour)})
	if err := c.add(googleAccount("personal"), string(old)); err != nil {
		t.Fatal(err)
	}
	_, base, err := c.remote(t.Context(), "personal")
	if err != nil {
		t.Fatal(err)
	}
	section := strings.TrimSuffix(base, ":")
	info, err := fs.Find("drive")
	if err != nil {
		t.Fatal(err)
	}
	m := fs.ConfigMap(info.Prefix, info.Options, section, nil)
	_, source, err := oauthutil.NewClient(t.Context(), section, m, &oauthutil.Config{TokenURL: c.endpoint.TokenURL, AuthURL: c.endpoint.AuthURL})
	if err != nil {
		t.Fatal(err)
	}
	if token, err := source.Token(); err != nil || token.AccessToken != "at-2" {
		t.Fatalf("refresh: %v %v", token, err)
	}
	if got, _ := secrets.Get("google:personal"); !strings.Contains(got, "at-2") || !strings.Contains(got, "rt-1") {
		t.Errorf("stored login: %s", got)
	}
}

func TestMissingLoginAsksToSignIn(t *testing.T) {
	c := openTest(t, &MemorySecrets{}, nil)
	if _, err := c.Sync(t.Context(), Job{Account: "personal", Folder: t.TempDir(), RemotePath: "x"}, func(Progress) {}); !errors.Is(err, ErrSignInAgain) {
		t.Errorf("got %v", err)
	}
}

// The real Windows Credential Manager, with a login of realistic size.
func TestCredentialManager(t *testing.T) {
	store := CredentialManager{Service: "SplitSink-test"}
	name := "google:" + t.Name()
	t.Cleanup(func() { _ = store.Delete(name) })
	login := `{"access_token":"` + strings.Repeat("a", 1024) + `","refresh_token":"` + strings.Repeat("r", 512) + `"}`
	if err := store.Set(name, login); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(name); err != nil || got != login {
		t.Fatalf("read back %d bytes, %v", len(got), err)
	}
	if err := store.Delete(name); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(name); err != nil || got != "" {
		t.Errorf("after delete: %q %v", got, err)
	}
}

func TestStorageKeepsLoginsPrivate(t *testing.T) {
	c := openTest(t, &MemorySecrets{}, nil)
	if err := c.add(googleAccount("personal"), "login"); err != nil {
		t.Fatal(err)
	}
	c.storage.put("personal", driveOptions(GoogleClient{}, "login"))
	if out, err := c.storage.Serialize(); err == nil || out != "" {
		t.Errorf("serialized: %q", out)
	}
	// A removed account isn't brought back by a refresh finishing late.
	if err := c.Remove("personal"); err != nil {
		t.Fatal(err)
	}
	c.storage.SetValue(sectionFor("personal"), config.ConfigToken, "late")
	if err := c.storage.Save(); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.secrets.Get(secretFor(googleAccount("personal"))); got != "" {
		t.Errorf("login came back: %q", got)
	}
}

// Syncs with a real account that has been connected in the app, as two PCs
// would. Opt in with SPLITSINK_LIVE_ACCOUNT=<nickname>. What it uploads stays
// in "Split Sink/_prototype".
func TestLiveSync(t *testing.T) {
	nickname := os.Getenv("SPLITSINK_LIVE_ACCOUNT")
	if nickname == "" {
		t.Skip("SPLITSINK_LIVE_ACCOUNT isn't set")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(filepath.Join(base, "SplitSink"), CredentialManager{Service: "SplitSink"})
	if err != nil {
		t.Fatal(err)
	}
	place := "_prototype/live-test-" + time.Now().Format("20060102-150405")
	runs := 0
	sync := func(pc string) (Result, Progress) {
		t.Helper()
		runs++
		var last Progress
		result, err := c.Sync(t.Context(), Job{
			Account: nickname, Folder: filepath.Join(pc, "footage"), RemotePath: "Split Sink/" + place,
			Private: filepath.Join(pc, "private"), PreviousHere: filepath.Join(pc, "private", "previous", strconv.Itoa(runs)),
			Previous: "Split Sink/_previous/" + place + "/" + strconv.Itoa(runs),
		}, func(p Progress) { last = p })
		if err != nil {
			t.Fatal(err)
		}
		return result, last
	}
	one, two := t.TempDir(), t.TempDir()
	in := func(pc, name string) string { return filepath.Join(pc, "footage", name) }
	big, _ := io.ReadAll(io.LimitReader(neverEnding('x'), 12<<20)) // over the 8 MB resumable cutoff
	write(t, in(one, "clip.bin"), big)
	write(t, in(one, "day 1/été.txt"), []byte("first"))
	write(t, in(one, "keep.txt"), []byte("keep"))
	if _, last := sync(one); last.Files != 3 {
		t.Errorf("first upload: %+v", last)
	}
	if _, last := sync(one); last.TotalFiles != 0 {
		t.Errorf("nothing had changed: %+v", last)
	}
	if _, last := sync(two); last.Files != 3 || content(t, in(two, "clip.bin")) != string(big) {
		t.Errorf("a second PC: %+v", last)
	}
	write(t, in(two, "day 1/été.txt"), []byte("second PC"))
	if err := os.Remove(in(two, "clip.bin")); err != nil {
		t.Fatal(err)
	}
	sync(two)
	sync(one)
	if got := content(t, in(one, "day 1/été.txt")); got != "second PC" {
		t.Errorf("the change didn't come back: %q", got)
	}
	if _, err := os.Stat(in(one, "clip.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the deletion didn't: %v", err)
	}
	if found, err := c.Exists(t.Context(), nickname, "Split Sink/_previous/"+place+"/4/clip.bin"); err != nil || !found {
		t.Errorf("the deleted file wasn't kept in Drive: %v %v", found, err)
	}
	write(t, in(one, "day 1/été.txt"), []byte("mine"))
	write(t, in(two, "day 1/été.txt"), []byte("theirs"))
	sync(one)
	if result, _ := sync(two); len(result.Conflicts) != 1 {
		t.Errorf("no conflict: %+v", result)
	}
}

type neverEnding byte

func (b neverEnding) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(b)
	}
	return len(p), nil
}

func TestGoogleClient(t *testing.T) {
	c := &Cloud{dir: t.TempDir()}
	if _, err := c.GoogleClient(); !errors.Is(err, ErrNoGoogleClient) {
		t.Errorf("none: %v", err)
	}
	c.builtin = []byte(`{"installed":{"client_id":"ours","client_secret":"shh"}}`)
	if got, err := c.GoogleClient(); err != nil || got.ID != "ours" || !got.BuiltIn {
		t.Errorf("built in: %q %v %v", got.ID, got.BuiltIn, err)
	}
	write(t, c.GoogleClientPath(), []byte(`{"installed":{"client_id":"theirs","client_secret":"shh"}}`))
	if got, err := c.GoogleClient(); err != nil || got.ID != "theirs" || got.BuiltIn {
		t.Errorf("the user's own: %q %v %v", got.ID, got.BuiltIn, err)
	}
	// A broken file is a problem to fix, not a reason to switch clients.
	write(t, c.GoogleClientPath(), []byte(`{}`))
	if _, err := c.GoogleClient(); err == nil {
		t.Error("a broken file was passed over")
	}
}
