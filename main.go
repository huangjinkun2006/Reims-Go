package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Nwflower/reims-go/internal/app"
	"github.com/Nwflower/reims-go/internal/appwindow"
	"github.com/Nwflower/reims-go/internal/cli"
	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/selfupdate"
	"github.com/Nwflower/reims-go/internal/vmstart"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/assets/logo.png
var trayIconPNG []byte

//go:embed build/appicon.png
var appIconPNG []byte

//go:embed LICENSE
var licenseText string

//go:embed NOTICE.md
var noticeText string

// installTUIHooks connects the full-screen terminal UI to the data-root
// operations that otherwise live behind Wails-bound App methods.
func installTUIHooks() {
	cli.SetTUIHooks(&cli.TUIHooks{
		ListImages: func(dataRoot string) []cli.TUIImage {
			cfg, err := config.Load(filepath.Join(dataRoot, "reims-go.json"))
			if err != nil {
				return nil
			}
			cfg.DataRoot = dataRoot
			images := app.TUIListImages(*cfg)
			out := make([]cli.TUIImage, 0, len(images))
			for _, im := range images {
				out = append(out, cli.TUIImage{
					ID: im.ID, Name: im.Name, Version: im.Version, Arch: im.Arch,
					Filename: im.Filename, Size: im.Size, URL: im.URL, Family: im.Family,
					Cached: im.Cached, Path: im.Path,
				})
			}
			return out
		},
		DownloadImage: func(dataRoot, id string, onProgress func(int, string)) error {
			cfg, err := config.Load(filepath.Join(dataRoot, "reims-go.json"))
			if err != nil {
				return err
			}
			cfg.DataRoot = dataRoot
			return app.TUIDownloadImage(context.Background(), *cfg, id, onProgress)
		},
		DeleteImage: func(dataRoot, id string) error {
			cfg, err := config.Load(filepath.Join(dataRoot, "reims-go.json"))
			if err != nil {
				return err
			}
			cfg.DataRoot = dataRoot
			return app.TUIDeleteImage(*cfg, id)
		},
		CreateVM: func(dataRoot, name, imageID, isoPath, family string, cpus, memoryMiB, diskGB int) error {
			cfg, err := config.Load(filepath.Join(dataRoot, "reims-go.json"))
			if err != nil {
				return err
			}
			cfg.DataRoot = dataRoot
			return app.TUICreateVM(*cfg, name, imageID, isoPath, family, cpus, memoryMiB, diskGB)
		},
	})
}

// Dispatch private workers before single-instance handling so CLI-launched VMs can outlive their client.
func main() {
	installTUIHooks()
	args := os.Args[1:]
	if len(args) == 1 && args[0] == vmstart.BridgeWorkerArg {
		if err := vmstart.RunBridgeWorker(os.Stdin, os.Stdout); err != nil {
			_ = json.NewEncoder(os.Stdout).Encode(err.Error())
			os.Exit(1)
		}
		return
	}
	if len(args) == 3 && args[0] == host.QEMUASLRHelperArg {
		if err := host.ApplyQEMUASLR(args[1], args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			if errors.Is(err, host.ErrQEMUASLRImagePolicy) {
				os.Exit(host.QEMUASLRImagePolicyExitCode)
			}
			os.Exit(1)
		}
		return
	}
	if cli.IsCommand(args) {
		cli.AttachConsole()
		os.Exit(cli.Main(args))
	}
	launch, _ := appwindow.ParseWindowArgs(args)
	facilities := host.Platform()
	if !facilities.Tray {
		launch.Background = false
	}
	if launch.CloseVM != "" {
		if !cli.ForwardVMClose(launch.CloseVM) {
			os.Exit(1)
		}
		return
	}
	if launch.WaitPID != 0 {
		// Relaunched by an in-app update: let the old window exit first, or the
		// single-instance lock below hands this launch back to it.
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		_ = host.WaitProcessExit(ctx, launch.WaitPID, "")
		cancel()
	}

	if err := config.CheckFirstRunIsolation(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := requireWebKitHelpers(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	firstRun := os.Getenv("REIMS_GO_FIRST_RUN") == "1"
	releaseStartup := func() {}
	if !firstRun && !launch.TakeoverRelaunch && selfupdate.Supported() == nil {
		release, err := selfupdate.LockDesktopStartup(cli.InstanceID)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		} else {
			releaseStartup = release
			defer release()
			if !launch.Background && launch.WaitPID == 0 && launch.StartVM == "" && launch.ResumeVM == "" {
				pid := cli.WindowForUpdate()
				relaunch := launch
				relaunch.TakeoverRelaunch = true
				restarted, err := selfupdate.Takeover(pid, relaunch.Args(), cli.DesktopWindowPID)
				if restarted {
					return
				}
				if err != nil {
					release()
					selfupdate.ReportTakeoverError(err)
				}
			}
		}
	}
	app.RegisterLicenseTexts(licenseText, noticeText)
	desktopApp, hooks := app.New(trayIconPNG, launch)
	// A simulated first launch must open its own window even when an installed
	// instance is already running. The test mode requires a separate location file.
	instanceLock := &options.SingleInstanceLock{
		UniqueId:               cli.InstanceID,
		OnSecondInstanceLaunch: hooks.OnSecondInstanceLaunch,
	}
	if firstRun {
		instanceLock = nil
	}
	err := wails.Run(&options.App{
		Title:              "Reims-Go",
		StartHidden:        launch.Background,
		SingleInstanceLock: instanceLock,
		Width:              1280,
		Height:             820,
		MinWidth:           960,
		MinHeight:          640,
		// Hosts with NativeTitleBar (macOS and Linux) keep the platform window frame.
		Frameless: !facilities.NativeTitleBar,
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHidden(),
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
			CSSDropProperty:    "--wails-drop-target",
			CSSDropValue:       "drop",
		},
		AssetServer: &assetserver.Options{
			Assets:  newCompressedAssetsFS(assets),
			Handler: desktopApp.PluginAssetHandler(),
		},
		BackgroundColour: &options.RGBA{R: 28, G: 28, B: 30, A: 255},
		Linux: &linux.Options{
			Icon:             appIconPNG,
			WebviewGpuPolicy: linux.WebviewGpuPolicyNever,
		},
		Windows: wailsWindowsOptions(hooks),
		OnStartup: func(ctx context.Context) {
			if err := host.GuardDialogFocus(); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			releaseStartup()
			hooks.OnStartup(ctx)
		},
		OnBeforeClose: hooks.OnBeforeClose,
		OnShutdown:    hooks.OnShutdown,
		Bind: []any{
			desktopApp,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
