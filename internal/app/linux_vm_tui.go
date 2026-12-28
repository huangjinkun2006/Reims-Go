package app

// This file exposes the few data-root operations the terminal UI needs
// without pulling the Wails App instance (and its tray/poll lifecycle) into a
// headless process. All heavy lifting reuses the same package-private helpers
// as the desktop GUI.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
)

// TUIListImages returns the unified built-in ISO catalog annotated with local
// cache state.
func TUIListImages(cfg config.Config) []LinuxVMImage {
	images := builtinUnifiedImages()
	for i := range images {
		path := linuxISOPath(cfg, images[i])
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			images[i].Cached = true
			images[i].Path = path
		} else if info, err := os.Stat(path + ".part"); err == nil && info.Size() > 0 {
			images[i].Path = path + ".part"
		}
	}
	return images
}

// TUIDownloadImage downloads (or resumes) a built-in catalog image into the
// data root. onProgress receives percent (0-100) and a short status line.
func TUIDownloadImage(ctx context.Context, cfg config.Config, id string, onProgress func(int, string)) error {
	image, ok := linuxImageByID(strings.TrimSpace(id))
	if !ok {
		return fmt.Errorf("unknown image: %s", id)
	}
	dir := linuxISODir(cfg, image)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(dir, image.Filename)
	if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
		if onProgress != nil {
			onProgress(100, "already cached")
		}
		return nil
	}
	partial := dest + ".part"
	urls := linuxImageURLs(image)
	client := &http.Client{Timeout: 0}
	buf := make([]byte, 1<<20)

	for attempt := 0; attempt < len(urls)*3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		url := urls[attempt%len(urls)]
		var done int64
		if info, err := os.Stat(partial); err == nil {
			done = info.Size()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		if done > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", done))
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if attempt == len(urls)*3-1 {
				return err
			}
			continue
		}
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && done > 0 {
			_ = resp.Body.Close()
			_ = os.Remove(partial)
			continue
		}
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			status := resp.Status
			_ = resp.Body.Close()
			if attempt == len(urls)*3-1 {
				return fmt.Errorf("download failed: HTTP %s", status)
			}
			continue
		}

		flag := os.O_CREATE | os.O_WRONLY
		if done > 0 && resp.StatusCode == http.StatusPartialContent {
			flag |= os.O_APPEND
		} else {
			done = 0
			flag |= os.O_TRUNC
		}
		f, err := os.OpenFile(partial, flag, 0o644)
		if err != nil {
			_ = resp.Body.Close()
			return err
		}
		total := resp.ContentLength + done
		if total <= 0 {
			total = -1
		}
		for {
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				if _, wErr := f.Write(buf[:n]); wErr != nil {
					_ = f.Close()
					_ = resp.Body.Close()
					return wErr
				}
				done += int64(n)
				if onProgress != nil {
					pct := -1
					if total > 0 {
						pct = int(done * 100 / total)
					}
					onProgress(pct, fmt.Sprintf("%.1f / %.1f MiB", float64(done)/(1<<20), float64(total)/(1<<20)))
				}
			}
			if readErr != nil {
				_ = f.Close()
				_ = resp.Body.Close()
				if readErr == io.EOF {
					if err := os.Rename(partial, dest); err != nil {
						return err
					}
					if onProgress != nil {
						onProgress(100, "download complete")
					}
					return nil
				}
				break
			}
		}
		_ = f.Close()
		_ = resp.Body.Close()
	}
	return fmt.Errorf("download failed after retries: %s", image.Name)
}

// TUIDeleteImage removes a cached catalog image (including a partial file).
func TUIDeleteImage(cfg config.Config, id string) error {
	image, ok := linuxImageByID(strings.TrimSpace(id))
	if !ok {
		return fmt.Errorf("unknown image: %s", id)
	}
	for _, p := range []string{linuxISOPath(cfg, image), linuxISOPath(cfg, image) + ".part"} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// TUICreateVM creates a VM through the exact same core as the desktop GUI.
func TUICreateVM(cfg config.Config, name, imageID, isoPath, family string, cpus, memoryMiB, diskGB int) error {
	_, qemuImgPath := linuxQEMUPaths(nil)
	return createLinuxVMCore(cfg, nil, qemuImgPath, name, imageID, isoPath, family, cpus, memoryMiB, diskGB)
}
