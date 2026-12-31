package services

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

var newYear = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func catalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func status(t *testing.T, list []Service, key string) Status {
	t.Helper()
	s, err := find(list, key)
	if err != nil {
		t.Fatal(err)
	}
	return s.Status
}

// issue is what GitHub makes of the form, when it was opened with this address.
func issue(t *testing.T, address, notes string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	form := u.Query()
	var body strings.Builder
	for _, field := range [][2]string{{fieldService, "service"}, {fieldWorks, "works"}, {fieldRecipe, "recipe"}, {fieldApp, "app"}, {fieldWindows, "windows"}} {
		answer := form.Get(field[1])
		if answer == "" {
			answer = "_No response_"
		}
		body.WriteString("### " + field[0] + "\r\n\r\n" + answer + "\r\n\r\n")
	}
	return body.String() + "### What happened\r\n\r\n" + notes
}

func TestReport(t *testing.T) {
	c := catalog(t)
	report := func(reports []Report, id, variant string, works bool, number int, notes string) []Report {
		t.Helper()
		address, err := c.ReportURL(id, variant, works, "0.1.0+dev.1", "10.0.26300")
		if err != nil {
			t.Fatal(err)
		}
		reports, _, err = Apply(reports, issue(t, address, notes), "somebody", number, newYear)
		if err != nil {
			t.Fatal(err)
		}
		return reports
	}
	reports := report(nil, "s3", "Cloudflare", true, 7, "Fine.\n\n### Service\n\nsftp") // not what it is about
	list := with(c.list, reports)
	if status(t, list, "s3/Cloudflare") != Works || status(t, list, "s3/AWS") != Untested || status(t, list, "sftp") != Untested {
		t.Errorf("one that works: %+v", reports)
	}
	if reports = report(reports, "s3", "Cloudflare", false, 7, ""); len(reports) != 1 || status(t, with(c.list, reports), "s3/Cloudflare") != Issues {
		t.Errorf("the same issue, edited: %+v", reports)
	}
	if reports = report(reports, "s3", "Cloudflare", true, 8, ""); status(t, with(c.list, reports), "s3/Cloudflare") != Works {
		t.Errorf("a newer one decides: %+v", reports)
	}
	reports[0].Recipe, reports[1].Recipe = "before", "before"
	if status(t, with(c.list, reports), "s3/Cloudflare") != Untested {
		t.Error("the recipe has changed since, so nobody has tried it")
	}
	if status(t, with(c.list, report(nil, "git", "GitLab", true, 9, "")), "git/GitLab") != Works {
		t.Error("git has no recipe")
	}
}

func TestReportThatIsRefused(t *testing.T) {
	c := catalog(t)
	address, err := c.ReportURL("sftp", "", true, "1.0.0", "")
	if err != nil {
		t.Fatal(err)
	}
	good := issue(t, address, "")
	if _, _, err := Apply(nil, good, "somebody", 1, newYear); err != nil {
		t.Fatal(err)
	}
	for what, body := range map[string]string{
		"nothing":            "",
		"unknown service":    strings.Replace(good, "sftp", "gopher", 1),
		"neither yes nor no": strings.Replace(good, "Yes", "Maybe", 1),
		"another recipe":     strings.Replace(good, recipeOf(t, c, "sftp"), "abc", 1),
		"not a version":      strings.Replace(good, "1.0.0", "1.0.0 | [x](http://example.com)", 1),
	} {
		if body == good {
			t.Errorf("%s: the test changes nothing", what)
		}
		if got, _, err := Apply(nil, body, "somebody", 1, newYear); err == nil {
			t.Errorf("%s: %+v", what, got)
		}
	}
	if _, err := c.ReportURL("acme", "", true, "1.0.0", ""); err == nil {
		t.Error("a recipe from somebody else has no place in the list")
	}
}

func TestRefresh(t *testing.T) {
	c := catalog(t)
	answer, code := `[{"service":"ftp","works":true,"recipe":"`+recipeOf(t, c, "ftp")+`","date":"2027-01-01"}]`, http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	c.url = server.URL
	if err := c.Refresh(t.Context()); err != nil || status(t, c.All(), "ftp") != Works {
		t.Errorf("new reports: %v %+v", err, c.All())
	}
	for _, answer = range []string{"<html>", `{"no": "list"}`} {
		if err := c.Refresh(t.Context()); err == nil || status(t, c.All(), "ftp") != Works {
			t.Errorf("%s: %v", answer, err)
		}
	}
	if code = http.StatusNotFound; c.Refresh(t.Context()) == nil {
		t.Error("not there")
	}
}

// The README and the list are changed together, by cmd/report.
func TestReadme(t *testing.T) {
	readme, err := os.ReadFile("../../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	reports, err := readReports(ownReports)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := WithTable(readme, reports); err != nil || !bytes.Equal(readme, again) {
		t.Errorf("the table of services isn't up to date; run go run ./cmd/report in app (%v)", err)
	}
	list, _ := supported()
	for _, r := range reports {
		if _, err := find(list, r.Service); err != nil {
			t.Error(err)
		}
	}
}

func recipeOf(t *testing.T, c *Catalog, key string) string {
	t.Helper()
	s, err := find(c.list, key)
	if err != nil {
		t.Fatal(err)
	}
	return s.recipe
}
