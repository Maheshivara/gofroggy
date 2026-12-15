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
	// Panel size used when neither the device tree nor /dev/fb0 tells it.
	fallbackPanelW, fallbackPanelH = 854, 480

	// Folder of the vendor files when no device tree says otherwise.
	stockVendorDir = "/mnt/sdcard/cubegm"
)

// loadBoard returns the device tree description for cfg: cfg.Board when set,
// otherwise the file named by cfg.DTBPath, $GOFROGGY_DTB or dtb.DefaultPath.
//
// A location that was asked for must be readable. The default location may be
// missing, as on a development machine, and then the result is (nil, nil).
// A default file that exists but cannot be parsed is an error, so a damaged
// tree is never replaced by guesses.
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

// panelNative returns the panel's scan-out size, portrait on the SF3000.
func panelNative(b *dtb.Board) (w, h int, ok bool) {
	if b == nil || !b.Panel.Valid() {
		return 0, 0, false
	}
	return b.Panel.Width, b.Panel.Height, true
}

// panelLandscape returns the panel size as the application sees it.
func panelLandscape(b *dtb.Board) (w, h int, ok bool) {
	if b == nil || !b.Panel.Valid() {
		return 0, 0, false
	}
	w, h = b.Panel.Landscape()
	return w, h, true
}

// warnPanelMismatch tells the user when the device tree and the framebuffer
// disagree about the panel, which usually means the wrong dtb.bin.
func warnPanelMismatch(b *dtb.Board, fbW, fbH int) {
	w, h, ok := panelLandscape(b)
	if !ok {
		return
	}
	if lw, lh := max(fbW, fbH), min(fbW, fbH); lw != w || lh != h {
		fmt.Fprintf(os.Stderr, "display: device tree %s says the panel is %dx%d but the framebuffer is %dx%d; is it the right dtb?\n",
			b.Path, w, h, fbW, fbH)
	}
}

// vendorDirs lists where the vendor driver is looked for: next to the device
// tree, which is where it ships, then the stock location.
func vendorDirs(b *dtb.Board) []string {
	var dirs []string
	if d := b.Dir(); d != "" {
		dirs = append(dirs, d)
	}
	if len(dirs) == 0 || filepath.Clean(dirs[0]) != stockVendorDir {
		dirs = append(dirs, stockVendorDir)
	}
	return dirs
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
