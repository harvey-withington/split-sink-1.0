package github

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreate(t *testing.T) {
	const token = "secret-token"
	status, reply, scopes := 200, `{"login": "ann"}`, "gist, repo, workflow"
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("no login")
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.Header().Set("X-OAuth-Scopes", scopes)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer server.Close()
	c := &Client{api: server.URL, http: server.Client()}

	if name, err := c.Account(t.Context(), token); err != nil || name != "ann" {
		t.Errorf("account: %q %v", name, err)
	}
	scopes = "gist, public_repo"
	if _, err := c.Account(t.Context(), token); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a login that can't: %v", err)
	}
	status, reply = 201, `{"clone_url": "https://github.com/ann/film.git"}`
	if address, err := c.Create(t.Context(), token, "film", true); err != nil || address != "https://github.com/ann/film.git" {
		t.Errorf("create: %q %v", address, err)
	}
	if sent["name"] != "film" || sent["private"] != true {
		t.Errorf("sent %v", sent)
	}
	for _, test := range []struct {
		status int
		reply  string
		want   error
	}{
		{401, `{"message": "Bad credentials"}`, ErrLogin},
		{403, `{"message": "Resource not accessible"}`, ErrNotAllowed},
		{422, `{"message": "Repository creation failed.", "errors": [{"message": "name already exists on this account"}]}`, ErrNameTaken},
		{500, `oops`, nil},
	} {
		status, reply = test.status, test.reply
		_, err := c.Create(t.Context(), token, "film", true)
		if err == nil || test.want != nil && !errors.Is(err, test.want) || strings.Contains(err.Error(), token) {
			t.Errorf("%d: %v", test.status, err)
		}
	}
}

func TestName(t *testing.T) {
	for project, want := range map[string]string{
		"Harbour film": "Harbour-film", "a & b": "a-b", "été": "t", "映画": "project", "v1.0": "v1.0", strings.Repeat("x", 120): strings.Repeat("x", 100),
	} {
		if got := Name(project); got != want {
			t.Errorf("%s: %s", project, got)
		}
	}
}
