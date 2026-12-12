package display

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

const (
	// Used only when neither the device tree nor /dev/fb0 tells the size.
	fallbackPanelW, fallbackPanelH = 854, 480

	// Where the vendor files live when no device tree says otherwise.
	legacyVendorDir = "/mnt/sdcard/cubegm"
)

// loadBoard returns the device description for cfg: cfg.Board when set,
// otherwise the device tree at cfg.DTBPath, $GOFROGGY_DTB or dtb.DefaultPath.
//
// A location that was asked for (cfg.DTBPath or the environment) must be
// usable. The default location may simply not exist, as on a development
// machine, and then the result is (nil, nil): callers fall back to probing.
// A default file that exists but cannot be parsed is still an error, so a
// damaged tree is never silently replaced by guesses.
func loadBoard(cfg Config) (*dtb.Board, error) {
	if cfg.Board != nil {
		return cfg.Board, nil
	}
	path, explicit := dtb.ResolvePath(cfg.DTBPath)
	b, err := dtb.ReadBoard(path)
	if err == nil {
		return b, nil
	}
	if !explicit && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return nil, fmt.Errorf("device tree: %w", err)
}

// boardPanel returns the landscape panel size the device tree describes.
func boardPanel(b *dtb.Board) (w, h int, ok bool) {
	if b == nil || !b.Panel.Valid() {
		return 0, 0, false
	}
	w, h = b.Panel.Landscape()
	return w, h, true
}

// resolvePanel returns the landscape panel size: the device tree first, then
// what /dev/fb0 reports, then the SF3000's 854x480.
func resolvePanel(b *dtb.Board) (w, h int, source string) {
	if w, h, ok := boardPanel(b); ok {
		return w, h, "device tree " + b.Panel.Source
	}
	if w, h, ok := readFBPanelSize(); ok {
		return w, h, "/dev/fb0"
	}
	return fallbackPanelW, fallbackPanelH, "built-in default"
}

// warnPanelMismatch tells the user when the device tree and /dev/fb0 disagree
// about the panel, which usually means the wrong dtb.bin was given.
func warnPanelMismatch(b *dtb.Board, fbW, fbH int) {
	w, h, ok := boardPanel(b)
	if !ok {
		return
	}
	if lw, lh := max(fbW, fbH), min(fbW, fbH); lw != w || lh != h {
		fmt.Fprintf(os.Stderr, "display: device tree %s says the panel is %dx%d but /dev/fb0 is %dx%d; is it the right dtb?\n",
			b.Path, w, h, fbW, fbH)
	}
}

// vendorDirs lists the folders searched for the vendor driver and the bridge
// helper: next to the device tree (they ship in the same folder), then the
// stock location.
func vendorDirs(b *dtb.Board) []string {
	dirs := []string{}
	if d := b.Dir(); d != "" {
		dirs = append(dirs, d)
	}
	if len(dirs) == 0 || filepath.Clean(dirs[0]) != legacyVendorDir {
		dirs = append(dirs, legacyVendorDir)
	}
	return dirs
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// resolveDriverPath finds the vendor display driver: cfg.DriverPath, then
// TF_DRIVER, then /usr/lib/driver.so, then driver_sf3000.so in the vendor
// folders. When nothing exists it returns the first vendor folder's path so
// the loader's error names a useful place.
func resolveDriverPath(cfg Config, b *dtb.Board) string {
	if cfg.DriverPath != "" {
		return cfg.DriverPath
	}
	path, err := getDriverPath()
	if err != nil {
		path = "/usr/lib/driver.so"
	}
	if exists(path) {
		return path
	}
	dirs := vendorDirs(b)
	for _, d := range dirs {
		if p := filepath.Join(d, "driver_sf3000.so"); exists(p) {
			return p
		}
	}
	return filepath.Join(dirs[0], "driver_sf3000.so")
}

// resolveBridgePath finds the driver_bridge helper: cfg.BridgePath (which must
// exist), then the working directory, then the vendor folders.
func resolveBridgePath(cfg Config, b *dtb.Board) (string, error) {
	if cfg.BridgePath != "" {
		if _, err := os.Stat(cfg.BridgePath); err != nil {
			return "", err
		}
		return cfg.BridgePath, nil
	}
	if exists("./driver_bridge") {
		return "./driver_bridge", nil
	}
	dirs := vendorDirs(b)
	for _, d := range dirs {
		if p := filepath.Join(d, "driver_bridge"); exists(p) {
			return p, nil
		}
	}
	return filepath.Join(dirs[0], "driver_bridge"), nil
}
