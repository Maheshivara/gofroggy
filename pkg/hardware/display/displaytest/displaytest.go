// Package display_test provides an in-memory display for testing code that
// draws, such as scenes, without the device.
package display_test

import (
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// Display implements display.DisplayController over a plain slice. The
// logical size equals the render size.
type Display struct {
	W, H int
	Buf  []uint16

	Updates     int  // frames shown
	Screenshots int  // screenshots requested
	Closed      bool // Close was called
}

var _ display.DisplayController = (*Display)(nil)

// New returns a black w x h display.
func New(w, h int) *Display {
	return &Display{W: w, H: h, Buf: make([]uint16, w*h)}
}

// Width returns the width.
func (d *Display) Width() int { return d.W }

// Height returns the height.
func (d *Display) Height() int { return d.H }

// LogicalSize returns the size, equal to the render size.
func (d *Display) LogicalSize() (int, int) { return d.W, d.H }

// Scale returns 1, 1.
func (d *Display) Scale() (sx, sy float64) { return 1, 1 }

// Board returns nil.
func (d *Display) Board() *dtb.Board { return nil }

// Buffer returns the frame.
func (d *Display) Buffer() []uint16 { return d.Buf }

// Update counts a shown frame.
func (d *Display) Update() error {
	d.Updates++
	return nil
}

// Clear fills the frame with c.
func (d *Display) Clear(c uint16) {
	for i := range d.Buf {
		d.Buf[i] = c
	}
}

// SetPixel sets a pixel; outside the frame is ignored.
func (d *Display) SetPixel(x, y int, c uint16) {
	if x >= 0 && x < d.W && y >= 0 && y < d.H {
		d.Buf[y*d.W+x] = c
	}
}

// GetPixel returns a pixel; outside the frame it is black.
func (d *Display) GetPixel(x, y int) uint16 {
	if x < 0 || x >= d.W || y < 0 || y >= d.H {
		return 0
	}
	return d.Buf[y*d.W+x]
}

// HLine fills x0..x1 of row y, clipped.
func (d *Display) HLine(x0, x1, y int, c uint16) {
	for x := max(x0, 0); x <= min(x1, d.W-1); x++ {
		d.SetPixel(x, y, c)
	}
}

// SaveScreenshot does nothing.
func (d *Display) SaveScreenshot(string) error { return nil }

// SaveScreenshotAsync counts the request.
func (d *Display) SaveScreenshotAsync(string) { d.Screenshots++ }

// Stats reports the backend "test".
func (d *Display) Stats() display.Stats { return display.Stats{Backend: "test"} }

// Close records that the display was closed.
func (d *Display) Close() { d.Closed = true }

// Lit reports whether any pixel is not black.
func (d *Display) Lit() bool {
	for _, c := range d.Buf {
		if c != 0 {
			return true
		}
	}
	return false
}
