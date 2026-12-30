package cloud

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// driveFileScope lets the app see only the files it created.
const driveFileScope = "https://www.googleapis.com/auth/drive.file"

// signInLimit is how long the browser has to come back.
const signInLimit = 5 * time.Minute

const signedInPage = `<!doctype html><meta charset="utf-8"><title>Split Sink</title>
<p style="font:16px system-ui;margin:3rem">You can close this tab and go back to Split Sink.</p>`

// SignIn connects a Google account under nickname, or renews its login. It
// opens Google's page with openBrowser and waits for the answer on a loopback
// port, as Google asks of desktop apps.
//
// rclone has its own sign-in, but it needs port 53682 free and can't be
// cancelled cleanly.
func (c *Cloud) SignIn(ctx context.Context, nickname string, openBrowser func(url string)) error {
	if !validNickname(nickname) {
		return errors.New("a nickname can use lowercase letters, numbers and hyphens")
	}
	if a, found := c.account(nickname); found && !a.IsGoogle() {
		return fmt.Errorf("there is another account called %s; choose another nickname", nickname)
	}
	client, err := c.GoogleClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, signInLimit)
	defer cancel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	conf := &oauth2.Config{
		ClientID:     client.ID,
		ClientSecret: client.Secret,
		Endpoint:     c.endpoint,
		RedirectURL:  fmt.Sprintf("http://%s/", listener.Addr()),
		Scopes:       []string{driveFileScope},
	}
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	answers := make(chan answer, 1)
	server := &http.Server{Handler: answerHandler(state, answers), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		// Lets the closing page finish loading.
		stop, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		_ = server.Shutdown(stop)
	}()

	// "consent" makes Google send a refresh token every time, not only the
	// first time the account is connected.
	openBrowser(conf.AuthCodeURL(state, oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "consent select_account"), oauth2.S256ChallengeOption(verifier)))

	var got answer
	select {
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("sign-in took too long; try again")
		}
		return ctx.Err()
	case got = <-answers:
	}
	if got.err != "" {
		return fmt.Errorf("Google didn't sign in: %s", got.err)
	}
	token, err := conf.Exchange(ctx, got.code, oauth2.VerifierOption(verifier))
	if err != nil {
		return err
	}
	if token.RefreshToken == "" {
		return errors.New("Google sent no lasting login; try again")
	}
	if scope, _ := token.Extra("scope").(string); !strings.Contains(scope, driveFileScope) {
		return errors.New("Drive access wasn't allowed; sign in again and tick the Drive box")
	}
	raw, err := json.Marshal(token)
	if err != nil {
		return err
	}
	return c.add(googleAccount(nickname), string(raw))
}

// answer is what Google's redirect carried.
type answer struct{ code, err string }

// answerHandler takes the first redirect carrying our state. Anything else on
// the PC can reach the port too, so other requests are ignored.
func answerHandler(state string, answers chan<- answer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/" || q.Get("state") != state {
			http.NotFound(w, r)
			return
		}
		select {
		case answers <- answer{code: q.Get("code"), err: q.Get("error")}:
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, signedInPage)
	})
}
