//go:build !linux

package app

// setAppWindowFullscreen is only used on Linux, where the VM display is
// rendered inside the application window. On other platforms hosted VM display
// windows are owned by the host and handled by host.ToggleProcessTreeWindowFullscreen.
func (a *App) setAppWindowFullscreen(_ *bool) (bool, bool) {
	return false, false
}

func (a *App) toggleAppWindowFullscreen() (bool, bool) {
	return a.setAppWindowFullscreen(nil)
}

// ExitAppWindowFullscreen is only used on Linux; see fullscreen_appwindow_linux.go.
func (a *App) ExitAppWindowFullscreen() error {
	return nil
}
