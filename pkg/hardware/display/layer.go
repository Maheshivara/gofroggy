package display

import (
	"fmt"
	"os"
)

// warnf reports a problem that does not stop the display from working.
func warnf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "display: "+format+"\n", args...)
}

// layerState holds the system settings an open display changed and that Close
// puts back.
type layerState struct {
	osd     *osdLease
	enhance *enhanceLease
}

// acquireLayerState applies the system settings the Config asks for:
// hiding the OSD and setting the enhancement block of cfg.Layer.
func (f *frame) acquireLayerState(cfg Config) error {
	if cfg.HideSystemOSD {
		if noOSDLayer(f.board) {
			warnf("HideSystemOSD ignored: the device tree describes no OSD framebuffer")
		} else {
			lease, err := acquireOSD()
			if err != nil {
				return fmt.Errorf("HideSystemOSD: %w", err)
			}
			f.hw.osd = lease
		}
	}

	if cfg.KeepEnhance {
		return nil
	}
	want, explicit := cfg.Enhance, cfg.Enhance != nil
	if want == nil {
		want = NeutralFBEnhance()
	}
	lease, err := acquireEnhance(cfg.Layer.device(), *want)
	switch {
	case err == nil:
		f.hw.enhance = lease
	case explicit:
		return fmt.Errorf("enhance: %w", err)
	default:
		warnf("leaving the picture enhancement as found: %v", err)
	}
	return nil
}

// releaseLayerState puts the system settings back.
func (f *frame) releaseLayerState() {
	if f.hw.osd != nil {
		f.hw.osd.Close()
		f.hw.osd = nil
	}
	if f.hw.enhance != nil {
		f.hw.enhance.release()
		f.hw.enhance = nil
	}
}
