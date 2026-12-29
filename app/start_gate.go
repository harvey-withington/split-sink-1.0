package main

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
)

// startPatience is how long a launch waits for another that is starting. It
// is far more than that takes, but a stuck one mustn't block the app for good.
const startPatience = 20 * time.Second

// errStarting means that another launch didn't get through in time.
var errStarting = errors.New("Split Sink is still starting; try again in a moment")

// enterStart lets launches with the same id through one at a time. Wails hands a
// second launch to the running app, but one that comes before the first has made
// its hidden window for that would become a second app, syncing the same
// projects. The first calls leave once it can be reached; the others end inside
// Wails, and Windows then lets the next one in.
func enterStart(id string) (leave func(), err error) {
	name, err := windows.UTF16PtrFromString(id + "-start")
	if err != nil {
		return nil, err
	}
	entered, left := make(chan error), make(chan struct{})
	go func() {
		runtime.LockOSThread() // a mutex belongs to a thread
		defer runtime.UnlockOSThread()
		gate, err := windows.CreateMutex(nil, false, name)
		if gate == 0 {
			entered <- fmt.Errorf("start gate: %w", err)
			return
		}
		defer windows.CloseHandle(gate)
		switch event, err := windows.WaitForSingleObject(gate, uint32(startPatience.Milliseconds())); {
		case err != nil:
			entered <- fmt.Errorf("start gate: %w", err)
			return
		case event == uint32(windows.WAIT_TIMEOUT):
			entered <- errStarting
			return
		}
		// Got it, or it was abandoned by a launch that ended, which is the same.
		entered <- nil
		<-left
		_ = windows.ReleaseMutex(gate)
	}()
	if err := <-entered; err != nil {
		return nil, err
	}
	return func() { close(left) }, nil
}
