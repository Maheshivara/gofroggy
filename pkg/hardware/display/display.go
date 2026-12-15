// Package display shows RGB565 frames on the SF3000 screen.
//
// Applications draw in logical pixels, which by default are the landscape
// panel size, and call Update to show the frame. Two backends are available:
// the fb backend writes to the Linux framebuffer and is pure Go, the drive
// backend loads the vendor driver and needs cgo. See docs/display.md for how
// the screen hardware works and why the fb backend switches fb0 to the
// panel's native size.
package display

import (
	"errors"
	"time"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// DisplayController is the screen you draw on. It is not safe for concurrent
// use.
type DisplayController interface {
	// Width and Height return the render size in pixels.
	Width() int
	Height() int

	// LogicalSize returns the size to lay a screen out in: the configured
	// size when Width and Height are set, the panel size otherwise.
	LogicalSize() (w, h int)

	// Scale returns render pixels per logical pixel, 1 when no size is
	// configured.
	Scale() (sx, sy float64)

	// Board returns what the device tree says about the device, or nil when
	// no device tree was available.
	Board() *dtb.Board

	// Buffer returns the frame: Width*Height RGB565 pixels, row by row. The
	// slice stays valid until Close.
	Buffer() []uint16

	// Update shows the frame. It returns once the frame is handed over, not
	// when it is on screen.
	Update() error

	// Clear fills the frame with color c.
	Clear(c uint16)

	// SetPixel sets a pixel in render coordinates; outside the frame is
	// ignored.
	SetPixel(x, y int, c uint16)

	// GetPixel returns a pixel in render coordinates; outside the frame it is
	// black.
	GetPixel(x, y int) uint16

	// HLine fills x0..x1 (inclusive) of row y, clipped to the frame.
	HLine(x0, x1, y int, color uint16)

	// SaveScreenshot writes the frame to outputDir as the next NNNN.png.
	SaveScreenshot(outputDir string) error

	// SaveScreenshotAsync does the same in the background and reports an
	// error on stderr.
	SaveScreenshotAsync(outputDir string)

	// Stats returns the active backend and the latest frame timings.
	Stats() Stats

	// Close releases the hardware and restores what the display changed.
	// Calling it twice is safe.
	Close()
}

// Stats holds the active backend and recent frame timings.
type Stats struct {
	// Backend is "fb" or "drive".
	Backend string

	// VSyncActive reports whether waiting for the vertical blank works.
	VSyncActive bool

	// Copy is the time spent preparing the latest frame.
	Copy time.Duration

	// Wait is the vertical blank wait of the previous frame.
	Wait time.Duration

	// Show is the time the previous frame took to hand over.
	Show time.Duration

	// Skipped counts frames not shown because they matched the previous one
	// (see Config.DisableFrameCheck).
	Skipped uint64
}

// ErrCGODisabled means the drive backend was requested in a build without cgo.
var ErrCGODisabled = errors.New("the drive display backend needs cgo (build with CGO_ENABLED=1)")

// driveCtor is registered by drive.go and is nil in builds without cgo.
var driveCtor func(cfg Config) (DisplayController, error)

// NewDisplayController starts the backend chosen in cfg. Call Close when done.
func NewDisplayController(cfg Config) (DisplayController, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	if cfg.Backend == BackendDrive {
		if driveCtor == nil {
			return nil, ErrCGODisabled
		}
		return driveCtor(cfg)
	}

	d, err := NewFBDisplayController(cfg)
	if err != nil {
		return nil, err
	}
	return d, nil
}
