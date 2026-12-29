// Package github creates repositories on GitHub with a login the user already
// has on this PC. It never keeps, logs or reports the login.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Host is where Git's login is for.
const Host = "github.com"

var (
	// ErrLogin means GitHub doesn't accept the login.
	ErrLogin = errors.New("GitHub doesn't accept the login on this PC")
	// ErrNotAllowed means the login may not create repositories.
	ErrNotAllowed = errors.New("the GitHub login on this PC isn't allowed to create repositories")
	// ErrNameTaken means the account has a repository of that name.
	ErrNameTaken = errors.New("your GitHub account already has a repository with that name")
)

// Client talks to GitHub.
type Client struct {
	api  string
	http *http.Client
}

// New is for github.com.
func New() *Client {
	return &Client{api: "https://api.github.com", http: &http.Client{Timeout: 30 * time.Second}}
}

// Account is the name of the login's account. It fails with ErrNotAllowed if
// it is clear already that the login can't create repositories.
func (c *Client) Account(ctx context.Context, token string) (string, error) {
	var user struct{ Login string }
	header, err := c.call(ctx, token, http.MethodGet, "/user", nil, &user)
	if err != nil {
		return "", err
	}
	// Only some kinds of login say what they may do.
	if scopes := header.Get("X-OAuth-Scopes"); scopes != "" {
		if !slices.Contains(strings.Split(strings.ReplaceAll(scopes, " ", ""), ","), "repo") {
			return "", ErrNotAllowed
		}
	}
	return user.Login, nil
}

// Create makes an empty repository and returns its address.
func (c *Client) Create(ctx context.Context, token, name string, private bool) (string, error) {
	var repo struct {
		CloneURL string `json:"clone_url"`
	}
	_, err := c.call(ctx, token, http.MethodPost, "/user/repos", map[string]any{"name": name, "private": private}, &repo)
	if err == nil && repo.CloneURL == "" {
		err = errors.New("GitHub didn't say where the new repository is")
	}
	return repo.CloneURL, err
}

func (c *Client) call(ctx context.Context, token, method, path string, body, into any) (http.Header, error) {
	var sent bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&sent).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, &sent)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach GitHub: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 == 2 {
		return res.Header, json.Unmarshal(raw, into)
	}
	var problem struct {
		Message string
		Errors  []struct{ Message string }
	}
	_ = json.Unmarshal(raw, &problem) // the status says enough
	details := []string{problem.Message}
	for _, e := range problem.Errors {
		if strings.Contains(e.Message, "already exists") {
			return nil, ErrNameTaken
		}
		details = append(details, e.Message)
	}
	limited := res.Header.Get("X-RateLimit-Remaining") == "0"
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return nil, ErrLogin
	case !limited && (res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound):
		return nil, ErrNotAllowed
	}
	return nil, fmt.Errorf("GitHub: %s (%d)", strings.TrimSpace(strings.Join(details, " ")), res.StatusCode)
}

// CLIToken is the login of GitHub's own command line tool, or "" if that isn't
// installed or signed in.
func CLIToken(ctx context.Context) string {
	cmd := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", Host)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Name turns a project's name into one that GitHub takes.
func Name(project string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.", r) {
			return r
		}
		return '-'
	}, project)
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}
	name = strings.Trim(name[:min(len(name), 100)], "-.")
	if name == "" {
		return "project"
	}
	return name
}
