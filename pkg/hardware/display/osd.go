package display

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

const (
	osdFramebuffer = "/dev/fb1"
	osdBlankState  = "/sys/class/graphics/fb1/blank"
)

// osdDevice is the system overlay framebuffer, which the application does not
// draw on; it is only blanked.
type osdDevice interface {
	blankState() (int, bool)
	setBlank(int) error
	close() error
}

var systemOSD struct {
	sync.Mutex
	dev   osdDevice
	users int
	prior int
	stop  chan struct{}
}

// openOSDDevice opens the overlay; tests replace it with a fake.
var openOSDDevice = openNativeOSDDevice

type osdLease struct {
	once sync.Once
}

// acquireOSD blanks the shared fb1 overlay until the last user releases it.
func acquireOSD() (*osdLease, error) {
	systemOSD.Lock()
	defer systemOSD.Unlock()
	if systemOSD.users != 0 {
		systemOSD.users++
		return &osdLease{}, nil
	}
	dev, err := openOSDDevice()
	if err != nil {
		return nil, err
	}
	prior, known := dev.blankState()
	if !known {
		prior = 0 // FBIOBLANK has no standard get-state ioctl.
	}
	if err := dev.setBlank(1); err != nil {
		_ = dev.close()
		return nil, fmt.Errorf("blank system OSD: %w", err)
	}
	systemOSD.dev = dev
	systemOSD.users = 1
	systemOSD.prior = prior
	systemOSD.stop = make(chan struct{})
	go keepOSDBlanked(systemOSD.stop)
	return &osdLease{}, nil
}

// keepOSDBlanked blanks the overlay again every two seconds, because the stock
// software switches it back on when the battery or volume changes.
func keepOSDBlanked(stop <-chan struct{}) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			systemOSD.Lock()
			if systemOSD.dev != nil && systemOSD.stop == stop {
				if err := systemOSD.dev.setBlank(1); err != nil {
					warnf("reblank /dev/fb1 OSD: %v", err)
				}
			}
			systemOSD.Unlock()
		}
	}
}

// Close restores the previous blank state when the last user is done.
func (l *osdLease) Close() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		systemOSD.Lock()
		defer systemOSD.Unlock()
		if systemOSD.users == 0 {
			return
		}
		systemOSD.users--
		if systemOSD.users != 0 {
			return
		}
		close(systemOSD.stop)
		state := systemOSD.prior
		if err := systemOSD.dev.setBlank(state); err != nil {
			warnf("restore /dev/fb1 OSD blank=%d: %v", state, err)
		}
		if err := systemOSD.dev.close(); err != nil {
			warnf("close /dev/fb1: %v", err)
		}
		systemOSD.dev = nil
		systemOSD.stop = nil
	})
}

// noOSDLayer reports whether the device tree lists framebuffers but no enabled
// second one, so there is no /dev/fb1 overlay.
func noOSDLayer(b *dtb.Board) bool {
	return b != nil && len(b.Framebuffers) > 0 && !b.HasOSD()
}

type nativeOSDDevice struct {
	fd int
}

// openNativeOSDDevice validates the secondary framebuffer before modifying it.
func openNativeOSDDevice() (osdDevice, error) {
	fd, err := syscall.Open(osdFramebuffer, syscall.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s (OSD layer): %w", osdFramebuffer, err)
	}
	var fix fbFixScreeninfo
	if err := fbIoctl(fd, fbioGetFScreenInfo, unsafe.Pointer(&fix)); err != nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("%s is not a readable framebuffer (FBIOGET_FSCREENINFO): %w", osdFramebuffer, err)
	}
	return &nativeOSDDevice{fd: fd}, nil
}

// blankState reads the blank state from sysfs, when the kernel provides it.
func (d *nativeOSDDevice) blankState() (int, bool) {
	b, err := os.ReadFile(osdBlankState)
	if err != nil {
		return 0, false
	}
	i, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || i < 0 || i > 4 {
		return 0, false
	}
	return i, true
}

// setBlank blanks fb1 only; level 1 is a normal blank that keeps the panel powered.
func (d *nativeOSDDevice) setBlank(level int) error {
	return fbIoctlVal(d.fd, fbioBlank, uintptr(level))
}

func (d *nativeOSDDevice) close() error { return syscall.Close(d.fd) }
