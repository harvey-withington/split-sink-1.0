// Package services knows which services Split Sink supports, and what people have
// reported about them. Nobody has an account with all of them, so one that nobody
// has reported on is said to be untested.
//
// It runs on GitHub too, on Linux, so it needs neither rclone nor Windows.
package services

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud/recipes"
)

// listURL is the newest list of reports.
const listURL = "https://raw.githubusercontent.com/harvey-withington/split-sink-1.0/main/app/internal/services/reports.json"

//go:embed reports.json
var ownReports []byte

// Status is what the newest report says.
type Status string

const (
	Untested Status = "untested"
	Works    Status = "works"
	Issues   Status = "issues"
)

// Service is one that Split Sink supports, or one kind of it, and what is known.
type Service struct {
	ID string `json:"id"`
	// Variant is the kind, such as Cloudflare for S3, or "".
	Variant string `json:"variant"`
	Name    string `json:"name"`
	Status  Status `json:"status"`
	// Date is that of the newest report: 2026-12-31, or "".
	Date string `json:"date"`

	recipe string // the hash of its recipe, if it has one
}

// key is how a report names it: "s3/Cloudflare".
func (s Service) key() string {
	if s.Variant == "" {
		return s.ID
	}
	return s.ID + "/" + s.Variant
}

// Report is what somebody said of a service.
type Report struct {
	Service string `json:"service"`
	Works   bool   `json:"works"`
	// Recipe is the hash of the recipe it was tried with. After a change to the
	// recipe the report no longer counts.
	Recipe  string `json:"recipe,omitempty"`
	App     string `json:"app"`
	Windows string `json:"windows,omitempty"`
	Date    string `json:"date"`
	By      string `json:"by"`
	// Issue is where it was reported, or 0.
	Issue int `json:"issue,omitempty"`
}

func readReports(raw []byte) ([]Report, error) {
	var reports []Report
	return reports, json.Unmarshal(raw, &reports)
}

// supported lists the services, all untested.
func supported() ([]Service, error) {
	out := []Service{{ID: "google", Name: "Google Drive"}}
	for _, id := range recipes.IDs {
		raw, err := recipes.Read(id)
		if err != nil {
			return nil, err
		}
		var recipe struct {
			Name string `yaml:"name"`
			Ask  []struct {
				Option  string   `yaml:"option"`
				Choices []string `yaml:"choices"`
			} `yaml:"ask"`
		}
		if err := yaml.Unmarshal(raw, &recipe); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		one := Service{ID: id, Name: recipe.Name, recipe: recipes.Hash(raw)}
		variants := []string{""}
		for _, q := range recipe.Ask {
			if slices.Contains(recipes.VariantOptions, q.Option) {
				variants = q.Choices
			}
		}
		for _, one.Variant = range variants {
			out = append(out, one)
		}
	}
	for _, host := range []string{"GitHub", "GitLab", "Bitbucket", "Other"} {
		out = append(out, Service{ID: "git", Variant: host, Name: "Git"})
	}
	for i := range out {
		out[i].Status = Untested
	}
	return out, nil
}

// with adds what the reports say. The newest one decides, and of those of one day
// the last.
func with(list []Service, reports []Report) []Service {
	out := slices.Clone(list)
	for i := range out {
		for _, r := range reports {
			if r.Service != out[i].key() || r.Recipe != out[i].recipe || r.Date < out[i].Date {
				continue
			}
			out[i].Date, out[i].Status = r.Date, Issues
			if r.Works {
				out[i].Status = Works
			}
		}
	}
	return out
}

// Catalog is the services with the newest reports that are known.
type Catalog struct {
	url  string
	http *http.Client
	list []Service

	mu      sync.Mutex
	reports []Report
}

// New knows the reports that came with the app.
func New() (*Catalog, error) {
	list, err := supported()
	if err != nil {
		return nil, err
	}
	reports, err := readReports(ownReports)
	if err != nil {
		return nil, err
	}
	return &Catalog{url: listURL, http: &http.Client{Timeout: 10 * time.Second}, list: list, reports: reports}, nil
}

// All lists the services.
func (c *Catalog) All() []Service {
	c.mu.Lock()
	defer c.mu.Unlock()
	return with(c.list, c.reports)
}

// Refresh gets the newest reports from GitHub. Without them, the ones before stay.
func (c *Catalog) Refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "SplitSink")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	reports, err := readReports(raw)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reports = reports
	return nil
}

// find returns the service that a report is about.
func find(list []Service, key string) (Service, error) {
	i := slices.IndexFunc(list, func(s Service) bool { return strings.EqualFold(s.key(), key) })
	if i < 0 {
		return Service{}, fmt.Errorf("Split Sink has no service %q", key)
	}
	return list[i], nil
}

const (
	tableStart = "<!-- services: made by app/cmd/report -->\n"
	tableEnd   = "<!-- /services -->"
)

var inWords = map[Status]string{Untested: "Untested", Works: "Works", Issues: "Has issues"}

// WithTable returns the README with its table of services made again.
func WithTable(readme []byte, reports []Report) ([]byte, error) {
	list, err := supported()
	if err != nil {
		return nil, err
	}
	before, rest, found := bytes.Cut(readme, []byte(tableStart))
	_, after, ended := bytes.Cut(rest, []byte(tableEnd))
	if !found || !ended {
		return nil, errors.New("the README has no place for the table of services")
	}
	var table strings.Builder
	table.WriteString("| Service | Kind | Status | Last report |\n|---|---|---|---|\n")
	for _, s := range with(list, reports) {
		fmt.Fprintf(&table, "| %s | %s | %s | %s |\n", s.Name, s.Variant, inWords[s.Status], s.Date)
	}
	return slices.Concat(before, []byte(tableStart), []byte(table.String()), []byte(tableEnd), after), nil
}
