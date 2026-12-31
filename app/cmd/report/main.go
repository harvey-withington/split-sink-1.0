// Command report keeps the list of what people reported about the services, and the
// table made of it in the README. Run it in app:
//
//	go run ./cmd/report                            makes the table again
//	go run ./cmd/report <body.md> <login> <issue>  adds an issue's report first
//
// The second prints a title for the change. .github/workflows/service-report.yml
// runs it.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/services"
)

const (
	reportsFile = "internal/services/reports.json"
	readmeFile  = "../README.md"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	raw, err := os.ReadFile(reportsFile)
	if err != nil {
		return err
	}
	var reports []services.Report
	if err := json.Unmarshal(raw, &reports); err != nil {
		return err
	}
	title := ""
	switch len(args) {
	case 0:
	case 3:
		body, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		issue, err := strconv.Atoi(args[2])
		if err != nil {
			return err
		}
		if reports, title, err = services.Apply(reports, string(body), args[1], issue, time.Now()); err != nil {
			return err
		}
		if raw, err = services.Encode(reports); err != nil {
			return err
		}
	default:
		return errors.New("use: report [<body.md> <login> <issue>]")
	}
	readme, err := os.ReadFile(readmeFile)
	if err != nil {
		return err
	}
	if readme, err = services.WithTable(readme, reports); err != nil {
		return err
	}
	if err := errors.Join(os.WriteFile(reportsFile, raw, 0o644), os.WriteFile(readmeFile, readme, 0o644)); err != nil {
		return err
	}
	if title != "" {
		fmt.Println(title)
	}
	return nil
}
