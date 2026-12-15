package display

import (
	"fmt"
	"unsafe"
)

const (
	fbActivateForce = 0x80 // FB_ACTIVATE_FORCE
	maxScaleTerm    = 1<<16 - 1
)

// hcfbScale is hcfb_scale_t: a layer of HDiv x VDiv pixels is shown on an area
// of HMul x VMul pixels.
type hcfbScale struct{ HDiv, VDiv, HMul, VMul uint16 }

// nativeMode remembers the framebuffer mode found before it was switched to
// the panel's native size, so that Close can put it back.
type nativeMode struct {
	fd               int
	prev             fbVarScreeninfo
	screenW, screenH int
}

// setFBScale shows a layer of xres x yres pixels on a w x h area, the way the
// vendor framebuffer driver does. Equal sizes switch the scaler off.
func setFBScale(fd, xres, yres, w, h int) error {
	for _, v := range []int{xres, yres, w, h} {
		if v <= 0 || v > maxScaleTerm {
			return fmt.Errorf("scale term %d out of range", v)
		}
	}
	s := hcfbScale{uint16(xres), uint16(yres), uint16(w), uint16(h)}
	if err := fbIoctl(fd, hcfbioSetScale, unsafe.Pointer(&s)); err != nil {
		return fmt.Errorf("HCFBIOSET_SCALE %dx%d to %dx%d: %w", xres, yres, w, h, err)
	}
	return nil
}

// panelScreen returns the area the display engine reports for the panel
// output, or the panel size when it cannot be read.
func panelScreen(pw, ph int) (w, h int) {
	if screens, err := ReadDisScreens(); err == nil {
		for _, s := range screens {
			if s.Type == disTypeHD && s.Err == nil && s.W > 0 && s.H > 0 {
				return s.W, s.H
			}
		}
	}
	return pw, ph
}

// switchToNativeMode sets the framebuffer to the panel's native size pw x ph,
// keeping its page count and pixel format, and sets the layer scaler the way
// the vendor driver does. v and fix are refreshed with the new mode. On
// failure the previous mode is put back.
func switchToNativeMode(fd int, v *fbVarScreeninfo, fix *fbFixScreeninfo, pw, ph int) (*nativeMode, error) {
	if v.Yres == 0 {
		return nil, fmt.Errorf("framebuffer has no height")
	}
	m := &nativeMode{fd: fd, prev: *v}
	m.screenW, m.screenH = panelScreen(pw, ph)

	pages := max(int(v.YresVirtual)/int(v.Yres), 3)
	next := *v
	next.Xres, next.Yres = uint32(pw), uint32(ph)
	next.XresVirtual, next.YresVirtual = uint32(pw), uint32(ph*pages)
	next.Xoffset, next.Yoffset = 0, 0
	next.Activate |= fbActivateForce
	if err := fbIoctl(fd, fbioPutVScreenInfo, unsafe.Pointer(&next)); err != nil {
		return nil, fmt.Errorf("FBIOPUT_VSCREENINFO %dx%d: %w", pw, ph, err)
	}

	if err := setFBScale(fd, pw, ph, m.screenW, m.screenH); err != nil {
		m.restore()
		return nil, err
	}
	nv, nfix, err := fbInfo(fd)
	if err != nil {
		m.restore()
		return nil, err
	}
	if int(nv.Xres) != pw || int(nv.Yres) != ph {
		m.restore()
		return nil, fmt.Errorf("the driver kept %dx%d instead of %dx%d", nv.Xres, nv.Yres, pw, ph)
	}
	*v, *fix = nv, nfix
	return m, nil
}

// restore puts the previous mode back, with the scaler the vendor driver
// would set for it.
func (m *nativeMode) restore() {
	prev := m.prev
	prev.Activate |= fbActivateForce
	if err := fbIoctl(m.fd, fbioPutVScreenInfo, unsafe.Pointer(&prev)); err != nil {
		warnf("restore framebuffer mode: FBIOPUT_VSCREENINFO: %v", err)
		return
	}
	if err := setFBScale(m.fd, int(prev.Xres), int(prev.Yres), m.screenW, m.screenH); err != nil {
		warnf("restore framebuffer scale: %v", err)
	}
}
