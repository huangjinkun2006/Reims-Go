package cli

// TUIHooks bridge the few data-root operations that live in the Wails-backed
// app package into the headless terminal UI. main.go installs them at startup;
// the CLI package itself never imports internal/app.

// TUIImage is a minimal copy of app.LinuxVMImage (no import cycle).
type TUIImage struct {
	ID       string
	Name     string
	Version  string
	Arch     string
	Filename string
	Size     string
	URL      string
	Family   string
	Cached   bool
	Path     string
}

type TUIHooks struct {
	ListImages    func(dataRoot string) []TUIImage
	DownloadImage func(dataRoot, id string, onProgress func(int, string)) error
	DeleteImage   func(dataRoot, id string) error
	CreateVM      func(dataRoot, name, imageID, isoPath, family string, cpus, memoryMiB, diskGB int) error
}

var tuiHooks *TUIHooks

// SetTUIHooks installs the app-side callbacks. Safe to call before command
// dispatch; no-op for commands other than `tui`.
func SetTUIHooks(h *TUIHooks) { tuiHooks = h }

func hooks() *TUIHooks {
	if tuiHooks == nil {
		return &TUIHooks{}
	}
	return tuiHooks
}
