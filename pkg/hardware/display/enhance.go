package display

import (
	"fmt"
	"syscall"
	"unsafe"
)

// FBEnhance is the picture enhancement block of a framebuffer layer
// (hcfb_enhance_t). Brightness, contrast, saturation and hue go from 0 to 100
// with 50 meaning unchanged, CSCMode is 0 for BT.601 and 1 for BT.709, and
// Sharpness goes from 0 to 10 with 5 meaning unchanged: lower softens, higher
// sharpens. The SF3000 kernel reads back exactly what was written.
type FBEnhance struct {
	Brightness, Contrast, Saturation, Hue, Sharpness, CSCMode int32
}

// NeutralFBEnhance returns a new block that leaves the picture unchanged.
func NeutralFBEnhance() *FBEnhance {
	return &FBEnhance{Brightness: 50, Contrast: 50, Saturation: 50, Hue: 50, Sharpness: 5, CSCMode: 1}
}

// WithSharpness returns e with its sharpness set to v, limited to 0..10.
func (e FBEnhance) WithSharpness(v int) FBEnhance {
	e.Sharpness = int32(min(max(v, 0), 10))
	return e
}

func (e FBEnhance) String() string {
	return fmt.Sprintf("brightness=%d contrast=%d saturation=%d hue=%d sharpness=%d csc=%d",
		e.Brightness, e.Contrast, e.Saturation, e.Hue, e.Sharpness, e.CSCMode)
}

func (e FBEnhance) validate() error {
	for _, f := range []struct {
		name   string
		v, max int32
	}{
		{"brightness", e.Brightness, 100},
		{"contrast", e.Contrast, 100},
		{"saturation", e.Saturation, 100},
		{"hue", e.Hue, 100},
		{"sharpness", e.Sharpness, 10},
		{"csc mode", e.CSCMode, 1},
	} {
		if f.v < 0 || f.v > f.max {
			return fmt.Errorf("enhance %s %d out of range 0..%d", f.name, f.v, f.max)
		}
	}
	return nil
}

func getEnhance(fd int) (e FBEnhance, err error) {
	err = fbIoctl(fd, hcfbioGetEnhance, unsafe.Pointer(&e))
	return e, err
}

func setEnhance(fd int, e FBEnhance) error {
	return fbIoctl(fd, hcfbioSetEnhance, unsafe.Pointer(&e))
}

// ReadFBEnhance reads the enhancement block of a framebuffer device.
//
// The driver switches a layer off and resets it when its last user closes it,
// so read it while the layer is held open, as the fb backend does.
func ReadFBEnhance(device string) (FBEnhance, error) {
	var e FBEnhance
	err := withDevice(device, syscall.O_RDONLY, func(fd int) (err error) {
		e, err = getEnhance(fd)
		return err
	})
	if err != nil {
		return FBEnhance{}, fmt.Errorf("HCFBIOGET_ENHANCE %s: %w", device, err)
	}
	return e, nil
}

// WriteFBEnhance sets the enhancement block of a framebuffer device; the same
// advice about keeping the layer open applies.
func WriteFBEnhance(device string, e FBEnhance) error {
	if err := e.validate(); err != nil {
		return err
	}
	err := withDevice(device, syscall.O_RDWR, func(fd int) error { return setEnhance(fd, e) })
	if err != nil {
		return fmt.Errorf("HCFBIOSET_ENHANCE %s: %w", device, err)
	}
	return nil
}

func withDevice(path string, flags int, f func(fd int) error) error {
	fd, err := syscall.Open(path, flags, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = syscall.Close(fd) }()
	return f(fd)
}

// enhanceLease keeps a layer open while its enhancement block is changed and
// puts the previous block back on release.
type enhanceLease struct {
	fd   int
	dev  string
	prev FBEnhance
}

func acquireEnhance(device string, e FBEnhance) (*enhanceLease, error) {
	if err := e.validate(); err != nil {
		return nil, err
	}
	fd, err := syscall.Open(device, syscall.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", device, err)
	}
	prev, err := getEnhance(fd)
	if err != nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("HCFBIOGET_ENHANCE %s: %w", device, err)
	}
	if err := setEnhance(fd, e); err != nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("HCFBIOSET_ENHANCE %s: %w", device, err)
	}
	return &enhanceLease{fd: fd, dev: device, prev: prev}, nil
}

func (l *enhanceLease) release() {
	if err := setEnhance(l.fd, l.prev); err != nil {
		warnf("restore %s enhance: %v", l.dev, err)
	}
	_ = syscall.Close(l.fd)
}
