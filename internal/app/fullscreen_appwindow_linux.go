//go:build linux

package app

import (
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// setAppWindowFullscreen sets or toggles fullscreen on the main Wails window.
//
// On Linux the VM display is rendered inside the main window as a frontend
// canvas (QEMU runs with -display none and has no window of its own), so the
// correct window to make fullscreen is the application window itself.
// When want is nil the state is toggled; otherwise it is set explicitly.
// Returns (newFullscreenState, handled); handled is always true on Linux.
func (a *App) setAppWindowFullscreen(want *bool) (bool, bool) {
	ctx := a.baseCtx()
	next := !wailsRuntime.WindowIsFullscreen(ctx)
	if want != nil {
		next = *want
	}
	if next {
		wailsRuntime.WindowFullscreen(ctx)
	} else {
		wailsRuntime.WindowUnfullscreen(ctx)
	}
	return next, true
}

func (a *App) toggleAppWindowFullscreen() (bool, bool) {
	return a.setAppWindowFullscreen(nil)
}

// ExitAppWindowFullscreen leaves borderless fullscreen on the main application
// window if it is currently fullscreen. It is a no-op otherwise, so a global
// Alt+Esc handler can safely call it without knowing which VM is displayed.
func (a *App) ExitAppWindowFullscreen() error {
	ctx := a.baseCtx()
	if wailsRuntime.WindowIsFullscreen(ctx) {
		wailsRuntime.WindowUnfullscreen(ctx)
		a.emitStateChanged()
	}
	return nil
}
