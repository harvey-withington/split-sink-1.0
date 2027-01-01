package main

import "github.com/harvey-withington/split-sink-1.0/app/internal/vscode"

// VSCode says whether VS Code has the extension that came with this app.
func (a *App) VSCode() (vscode.Status, error) { return vscode.Here(appFolder()).Status() }

// InstallVSCode installs or updates the extension, and says how things are then.
func (a *App) InstallVSCode() (vscode.Status, error) {
	here := vscode.Here(appFolder())
	if err := here.Install(a.work); err != nil {
		return "", err
	}
	return here.Status()
}
