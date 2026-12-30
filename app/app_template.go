package main

import (
	"errors"
	"slices"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/template"
)

// TemplatePlan is what a template would make, and what is in the way.
type TemplatePlan struct {
	template.Plan
	Exists bool `json:"exists"`
	// Missing are the accounts that folders go to and that this PC doesn't have.
	Missing []string `json:"missing"`
}

// Template is what to ask for the template in folder, or nil if it isn't one.
func (a *App) Template(folder string) (*template.Form, error) {
	t, err := template.Open(folder)
	if t == nil || err != nil {
		return nil, err
	}
	form := t.Form()
	return &form, nil
}

// PlanTemplate says what AddFromTemplate would make, and changes nothing.
func (a *App) PlanTemplate(folder, parent string, answers map[string]string) (TemplatePlan, error) {
	t, err := openTemplate(folder)
	if err != nil {
		return TemplatePlan{}, err
	}
	plan, err := t.Plan(parent, answers)
	out := TemplatePlan{Plan: plan, Exists: errors.Is(err, template.ErrExists), Missing: []string{}}
	if err != nil && !out.Exists {
		return out, err
	}
	for _, account := range plan.Accounts {
		if !slices.ContainsFunc(a.cloud.Accounts(), func(known cloud.Account) bool { return known.Name == account }) {
			out.Missing = append(out.Missing, account)
		}
	}
	return out, nil
}

// AddFromTemplate makes a project in parent from the template in folder, adds it
// and returns its folder. accounts are the ones to use in place of others.
func (a *App) AddFromTemplate(folder, parent string, answers, accounts map[string]string) (string, error) {
	t, err := openTemplate(folder)
	if err != nil {
		return "", err
	}
	plan, err := t.Make(a.work, parent, answers)
	if err != nil {
		return "", err
	}
	root, err := a.AddProject(plan.Project)
	if err != nil {
		return "", err
	}
	return root, a.syncer.Edit(a.work, root, func(p *project.Project) error {
		for _, r := range p.Routes {
			if other := accounts[r.Account]; r.To == project.Cloud && other != "" {
				if err := p.SetRoute(r.Path, r.To, other); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func openTemplate(folder string) (*template.Template, error) {
	t, err := template.Open(folder)
	if err == nil && t == nil {
		err = errors.New(folder + " isn't a template")
	}
	return t, err
}
