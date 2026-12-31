package services

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A report is an issue on GitHub, from the form .github/ISSUE_TEMPLATE/service.yml.
// The app fills it in and the user sends it. The workflow service-report.yml gives
// the issue's text to cmd/report, for a change that a maintainer merges. The text
// is only ever read as data.

const newIssue = "https://github.com/harvey-withington/split-sink-1.0/issues/new"

// The form's fields, by the labels that GitHub puts above the answers.
const (
	fieldService = "Service"
	fieldWorks   = "Did it work?"
	fieldRecipe  = "Recipe"
	fieldApp     = "Split Sink version"
	fieldWindows = "Windows version"
)

// ReportURL is the form with everything filled in but what happened. It says
// nothing of who the user is, or of their account, server or files.
func (c *Catalog) ReportURL(id, variant string, works bool, app, windows string) (string, error) {
	s, err := find(c.list, Service{ID: id, Variant: variant}.key())
	if err != nil {
		return "", err
	}
	answer, title := "No", "Has issues: "
	if works {
		answer, title = "Yes", "Works: "
	}
	form := url.Values{
		"template": {"service.yml"}, "title": {title + s.key()}, "service": {s.key()}, "works": {answer},
		"recipe": {s.recipe}, "app": {app}, "windows": {windows},
	}
	return newIssue + "?" + form.Encode(), nil
}

// fields reads what was filled in: the text under each "### Label".
func fields(body string) map[string]string {
	out := map[string]string{}
	body = "\n" + strings.ReplaceAll(body, "\r\n", "\n")
	for _, part := range strings.Split(body, "\n### ")[1:] {
		label, answer, _ := strings.Cut(part, "\n")
		answer = strings.TrimSpace(answer)
		if answer == "_No response_" {
			answer = ""
		}
		label = strings.TrimSpace(label)
		if _, twice := out[label]; !twice { // "What happened" is last, and can hold anything
			out[label] = answer
		}
	}
	return out
}

var (
	validVersion = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,40}$`)
	validLogin   = regexp.MustCompile(`^[0-9A-Za-z-]{1,40}(\[bot\])?$`)
)

// Apply adds an issue's report to the others, in place of an earlier one from the
// same issue. It also returns the title for the change.
func Apply(reports []Report, body, by string, issue int, now time.Time) ([]Report, string, error) {
	list, err := supported()
	if err != nil {
		return nil, "", err
	}
	answers := fields(body)
	s, err := find(list, answers[fieldService])
	if err != nil {
		return nil, "", err
	}
	r := Report{Service: s.key(), Recipe: s.recipe, App: answers[fieldApp], Windows: answers[fieldWindows], Date: now.UTC().Format(time.DateOnly), By: by, Issue: issue}
	title := "has issues"
	switch strings.ToLower(answers[fieldWorks]) {
	case "yes":
		r.Works, title = true, "works"
	case "no":
	default:
		return nil, "", errors.New(`answer "Did it work?" with Yes or No`)
	}
	switch {
	case answers[fieldRecipe] != s.recipe:
		return nil, "", errors.New("the recipe of this service has changed since that version of Split Sink; please try it with the newest one")
	case !validVersion.MatchString(r.App):
		return nil, "", errors.New("say which version of Split Sink it was; Settings shows it")
	case r.Windows != "" && !validVersion.MatchString(r.Windows):
		return nil, "", errors.New("the Windows version is a number such as 10.0.26100")
	case !validLogin.MatchString(by):
		return nil, "", errors.New("that isn't a GitHub account")
	}
	others := slices.DeleteFunc(slices.Clone(reports), func(one Report) bool { return issue != 0 && one.Issue == issue })
	return append(others, r), s.key() + " " + title, nil
}

// Encode is the list as reports.json has it.
func Encode(reports []Report) ([]byte, error) {
	raw, err := json.MarshalIndent(reports, "", "  ")
	return append(raw, '\n'), err
}
