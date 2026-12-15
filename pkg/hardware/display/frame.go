package display

import (
	"fmt"
	"os"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

const blackColor uint16 = 0

// maxRenderPixels bounds the frame buffer; larger renders are refused.
const (
	maxRenderSide   = 4096
	maxRenderPixels = 4096 * 2048
)

// frame is the frame buffer and drawing code shared by the backends.
type frame struct {
	board *dtb.Board // device tree facts; nil when none was available
	hw    layerState // hardware settings to put back on Close

	w, h         int // render size
	lw, lh       int // logical size
	buf          []uint16
	presentation presentation

	damageTracker
}

// resolveSize validates the drawing resolution against the panel.
func resolveSize(cfg Config, panelW, panelH int) (w, h int, err error) {
	if cfg.Scaling != ScalingCenter && cfg.Scaling != ScalingStretch && cfg.Scaling != ScalingFit {
		return 0, 0, fmt.Errorf("invalid scaling mode %d", cfg.Scaling)
	}
	if (cfg.Width == 0) != (cfg.Height == 0) {
		return 0, 0, fmt.Errorf("width and height must both be set or both zero")
	}
	w, h = cfg.Width, cfg.Height
	if w == 0 {
		w, h = panelW, panelH
	}
	if w < 2 || h < 2 || w > maxRenderSide || h > maxRenderSide || w*h > maxRenderPixels {
		return 0, 0, fmt.Errorf("invalid render size %dx%d (minimum 2x2; maximum %d per side and %d pixels)",
			w, h, maxRenderSide, maxRenderPixels)
	}
	if w%2 != 0 || h%2 != 0 {
		return 0, 0, fmt.Errorf("render dimensions must be even: got %dx%d", w, h)
	}
	if cfg.Scaling == ScalingCenter && (w > panelW || h > panelH) {
		return 0, 0, fmt.Errorf("centered %dx%d image exceeds the %dx%d panel; use ScalingFit or ScalingStretch",
			w, h, panelW, panelH)
	}
	return w, h, nil
}

// configure sizes the frame for a panel of panelW x panelH landscape pixels.
func (f *frame) configure(cfg Config, panelW, panelH int) error {
	w, h, err := resolveSize(cfg, panelW, panelH)
	if err != nil {
		return err
	}
	f.w, f.h = w, h
	f.lw, f.lh = panelW, panelH
	if cfg.Width > 0 {
		f.lw, f.lh = w, h
	}
	f.presentation = newPresentation(cfg, w, h, panelW, panelH)
	f.buf = make([]uint16, w*h)
	f.trackDrawDamage = cfg.TrackDrawDamage
	f.dirty = f.fullDamage()
	return nil
}

// Board returns the device tree description, or nil.
func (f *frame) Board() *dtb.Board { return f.board }

// Width returns the render width.
func (f *frame) Width() int { return f.w }

// Height returns the render height.
func (f *frame) Height() int { return f.h }

// LogicalSize returns the size to lay a screen out in.
func (f *frame) LogicalSize() (int, int) {
	if f.lw <= 0 || f.lh <= 0 {
		return f.w, f.h
	}
	return f.lw, f.lh
}

// Scale returns render pixels per logical pixel.
func (f *frame) Scale() (sx, sy float64) {
	if f.lw <= 0 || f.lh <= 0 {
		return 1, 1
	}
	return float64(f.w) / float64(f.lw), float64(f.h) / float64(f.lh)
}

// Buffer returns the frame.
func (f *frame) Buffer() []uint16 {
	f.exposeBuffer(f.buf)
	return f.buf
}

// SetBuffer replaces the frame and invalidates everything.
func (f *frame) SetBuffer(b []uint16) {
	f.buf = b
	f.invalidate(f.fullDamage())
}

// Clear fills the frame with c.
func (f *frame) Clear(c uint16) {
	f.noteClear(f.fullDamage())
	if c == 0 {
		clear(f.buf)
		return
	}
	fillPixels(f.buf, c)
}

// fillPixels sets every element of dst to c. It fills a few pixels, then
// doubles the filled part with copy, so long fills run at memmove speed.
func fillPixels(dst []uint16, c uint16) {
	n := min(len(dst), 16)
	for i := range n {
		dst[i] = c
	}
	for k := n; k < len(dst); k *= 2 {
		copy(dst[k:], dst[:k])
	}
}

// SetPixel sets a pixel in render coordinates.
func (f *frame) SetPixel(x, y int, c uint16) {
	if x < 0 || x >= f.w || y < 0 || y >= f.h {
		return
	}
	if i := y*f.w + x; f.buf[i] != c {
		f.buf[i] = c
		f.markDirty(damage{y, y, x, x})
	}
}

// GetPixel returns a pixel in render coordinates.
func (f *frame) GetPixel(x, y int) uint16 {
	if x < 0 || x >= f.w || y < 0 || y >= f.h {
		return blackColor
	}
	return f.buf[y*f.w+x]
}

// HLine fills x0..x1 (inclusive) of row y, clipped to the frame.
func (f *frame) HLine(x0, x1, y int, color uint16) {
	if y < 0 || y >= f.h {
		return
	}
	x0, x1 = max(x0, 0), min(x1, f.w-1)
	if x0 > x1 {
		return
	}
	fillPixels(f.buf[y*f.w+x0:y*f.w+x1+1], color)
	f.markDirty(damage{y, y, x0, x1})
}

// SaveScreenshot writes the frame as the next NNNN.png in outputDir.
func (f *frame) SaveScreenshot(outputDir string) error {
	return saveScreenshot(f.snapshot(), f.w, f.h, outputDir)
}

// SaveScreenshotAsync writes the screenshot in the background.
func (f *frame) SaveScreenshotAsync(outputDir string) {
	snap, w, h := f.snapshot(), f.w, f.h
	go func() {
		if err := saveScreenshot(snap, w, h, outputDir); err != nil {
			fmt.Fprintf(os.Stderr, "display: screenshot: %v\n", err)
		}
	}()
}

func (f *frame) snapshot() []uint16 {
	return append([]uint16(nil), f.buf...)
}
