package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
	"github.com/harvey-withington/split-sink-1.0/app/internal/shell"
)

// These are for the installer. They show nothing, so that a silent install
// never waits for a click: the exit code says whether they worked.
const (
	// quitCommand ends the running app, if there is one, and waits for that.
	quitCommand = "--quit"
	// featuresCommand turns on the features in a comma-separated list, and the
	// others off.
	featuresCommand = "--features"
)

// quitPatience is how long git and uploads get to let go of a project.
const quitPatience = time.Minute

func isCommand(args []string) bool {
	return len(args) > 0 && (args[0] == quitCommand || args[0] == featuresCommand)
}

func runCommand(args []string, dir string, accounts *cloud.Cloud) error {
	if args[0] == quitCommand {
		return quitRunning(instance.ID(dir), quitPatience)
	}
	on, err := parseFeatures(args[1:])
	if err != nil {
		return err
	}
	sh, err := shell.Open()
	if err != nil {
		return err
	}
	var errs []error
	for _, f := range shell.Features {
		// Another copy of the app may have put its own entries there: those stay.
		if want := slices.Contains(on, f); want || sh.On(f) {
			errs = append(errs, sh.Set(f, want, menuAccounts(accounts)))
		}
	}
	return errors.Join(errs...)
}

func parseFeatures(args []string) ([]shell.Feature, error) {
	var on []shell.Feature
	for name := range strings.SplitSeq(strings.Join(args, ","), ",") {
		if name == "" {
			continue
		}
		if !slices.Contains(shell.Features, shell.Feature(name)) {
			return nil, fmt.Errorf("unknown feature %q", name)
		}
		on = append(on, shell.Feature(name))
	}
	return on, nil
}

// onQuitCommand calls quit when quitRunning asks for it. Windows removes the
// event when this process has ended, which is what quitRunning waits for.
func onQuitCommand(id string, quit func()) error {
	name, err := windows.UTF16PtrFromString(id + "-quit")
	if err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 0, 0, name)
	if event == 0 {
		return err
	}
	go func() {
		if got, _ := windows.WaitForSingleObject(event, windows.INFINITE); got == windows.WAIT_OBJECT_0 {
			quit()
		}
	}()
	return nil
}

func quitRunning(id string, patience time.Duration) error {
	name, err := windows.UTF16PtrFromString(id + "-quit")
	if err != nil {
		return err
	}
	asked := false
	for limit := time.Now().Add(patience); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
		event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return nil
		}
		if err == nil && !asked {
			err = windows.SetEvent(event)
			asked = true
		}
		if event != 0 {
			_ = windows.CloseHandle(event)
		}
		if err != nil {
			return err
		}
	}
	return errors.New("the running app didn't quit in time")
}
