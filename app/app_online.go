package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/harvey-withington/split-sink-1.0/app/internal/github"
	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// GitHubOffer is what CreateOnGitHub would do.
type GitHubOffer struct {
	// Account is "" if the user cancelled.
	Account string `json:"account"`
	Name    string `json:"name"`
}

// OfferGitHub finds the user's GitHub account. Git may open its sign-in window.
func (a *App) OfferGitHub(root string) (offer GitHubOffer, err error) {
	ctx, done, err := a.startOnline()
	if err != nil {
		return offer, err
	}
	defer done()
	p, err := project.Load(root)
	if err != nil {
		return offer, err
	}
	if _, err := connectable(ctx, root); err != nil {
		return offer, err
	}
	offer.Name = github.Name(p.Name)
	err = withGitHubLogin(ctx, func(token string) (err error) {
		offer.Account, err = github.New().Account(ctx, token)
		return err
	})
	return offer, unlessCancelled(ctx, err)
}

// CreateOnGitHub makes a repository on the user's GitHub account, connects the
// project to it and syncs.
func (a *App) CreateOnGitHub(root, name string, private bool) error {
	ctx, done, err := a.startOnline()
	if err != nil {
		return err
	}
	defer done()
	repo, err := connectable(ctx, root)
	if err != nil {
		return err
	}
	var address string
	err = withGitHubLogin(ctx, func(token string) (err error) {
		address, err = github.New().Create(ctx, token, name, private)
		return err
	})
	if err != nil {
		return unlessCancelled(ctx, err)
	}
	if err := repo.Connect(ctx, address); err != nil {
		return fmt.Errorf("%s was created, but couldn't be connected; try again with that address: %w", address, err)
	}
	a.syncer.Sync(root, "", "")
	return nil
}

// ConnectOnline makes the repository at address the project's online copy, and
// syncs.
func (a *App) ConnectOnline(root, address string) error {
	ctx, done, err := a.startOnline()
	if err != nil {
		return err
	}
	defer done()
	repo, err := connectable(ctx, root)
	if err != nil {
		return err
	}
	err = repo.Connect(ctx, address)
	if errors.Is(err, gitrepo.ErrOtherContent) {
		// A project that has nothing in it yet can become the one that is there.
		if blank, _ := a.syncer.Blank(ctx, root); blank {
			if err = a.syncer.TakeOver(ctx, root, address); err == nil {
				_, err = a.addCloned(root)
				return err
			}
		}
	}
	if err != nil {
		return unlessCancelled(ctx, err)
	}
	a.syncer.Sync(root, "", "")
	return nil
}

// CancelOnline stops waiting for a sign-in or a repository.
func (a *App) CancelOnline() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelOnline != nil {
		a.cancelOnline()
	}
}

func (a *App) startOnline() (context.Context, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelOnline != nil {
		return nil, nil, errors.New("another project is being connected")
	}
	ctx, cancel := context.WithCancel(a.work)
	a.cancelOnline = cancel
	return ctx, func() {
		cancel()
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancelOnline = nil
	}, nil
}

func unlessCancelled(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func connectable(ctx context.Context, root string) (*gitrepo.Repo, error) {
	repo, err := gitrepo.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	return repo, repo.CanConnect()
}

// withGitHubLogin calls use with Git's own login for GitHub. If that has
// expired, Git asks for a new one. If it won't do, the login of GitHub's command
// line tool is tried.
func withGitHubLogin(ctx context.Context, use func(token string) error) error {
	var err error
	for range 2 {
		var login *gitrepo.Login
		if login, err = gitrepo.GetLogin(ctx, github.Host); err != nil {
			break
		}
		if err = use(login.Password); err == nil {
			if err := login.Keep(ctx); err != nil {
				slog.Warn("keeping the GitHub login", "error", err)
			}
			return nil
		}
		if !errors.Is(err, github.ErrLogin) {
			break
		}
		if err := login.Reject(ctx); err != nil {
			slog.Warn("forgetting the GitHub login", "error", err)
			break
		}
	}
	if ctx.Err() == nil && (errors.Is(err, gitrepo.ErrNoLogin) || errors.Is(err, github.ErrLogin) || errors.Is(err, github.ErrNotAllowed)) {
		if token := github.CLIToken(ctx); token != "" {
			return use(token)
		}
	}
	return err
}
