package main

import (
	"fmt"
	"log/slog"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"

	"github.com/harvey-withington/split-sink-1.0/app/internal/services"
)

// Services lists the services that Split Sink supports, with what was reported.
func (a *App) Services() []services.Service { return a.services.All() }

// RefreshServices is Services with the newest reports. Offline they are the ones
// that came with the app, which is no problem to bother the user with.
func (a *App) RefreshServices() []services.Service {
	if err := a.services.Refresh(a.work); err != nil {
		slog.Info("the newest reports on services", "error", err)
	}
	return a.services.All()
}

// ReportService opens a form on GitHub that says whether a service works, for the
// user to look at and send.
func (a *App) ReportService(id, variant string, works bool) error {
	url, err := a.services.ReportURL(id, variant, works, version, windowsVersion())
	if err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, url)
	return nil
}

func windowsVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}
