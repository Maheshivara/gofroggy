package display

import (
	"fmt"
	"syscall"
	"unsafe"
)

// The SF3000 kernel is MIPS, whose ioctl numbers carry the direction in bits
// 29-31 (none 1, read 2, write 4), the size in bits 16-28, the type in bits
// 8-15 and the number in bits 0-7.
const (
	ioctlNone  = 1
	ioctlRead  = 2
	ioctlWrite = 4
)

func mipsIoctl(dir, typ, nr, size uintptr) uintptr {
	return dir<<29 | size<<16 | typ<<8 | nr
}

// Standard framebuffer ioctls.
const (
	fbioGetVScreenInfo = 0x4600
	fbioPutVScreenInfo = 0x4601
	fbioGetFScreenInfo = 0x4602
	fbioPanDisplay     = 0x4606
	fbioBlank          = 0x4611
	fbioWaitForVSync   = 0x80044620 // _IOW('F', 0x20, uint32)
)

// Vendor ioctls of the HiChip drivers.
const (
	hcfbIocBase = 13 // hcfb, the framebuffer layers
	disIocBase  = 14 // dis, the display engine

	fbEnhanceSize = 24 // hcfb_enhance_t: six 32 bit values
	fbScaleSize   = 8  // hcfb_scale_t: four uint16
	disScreenSize = 12 // dis_screen_info_t: a type and four uint16
)

var (
	hcfbioSetScale   = mipsIoctl(ioctlWrite, hcfbIocBase, 0, fbScaleSize)
	hcfbioSetEnhance = mipsIoctl(ioctlWrite, hcfbIocBase, 1, fbEnhanceSize)
	hcfbioGetEnhance = mipsIoctl(ioctlRead, hcfbIocBase, 2, fbEnhanceSize)
	disGetScreenInfo = mipsIoctl(ioctlRead|ioctlWrite, disIocBase, 12, disScreenSize)
)

type fbBitfield struct {
	Offset, Length, MsbRight uint32
}

// fbVarScreeninfo mirrors struct fb_var_screeninfo.
type fbVarScreeninfo struct {
	Xres, Yres                 uint32
	XresVirtual, YresVirtual   uint32
	Xoffset, Yoffset           uint32
	BitsPerPixel, Grayscale    uint32
	Red, Green, Blue, Transp   fbBitfield
	Nonstd, Activate           uint32
	Height, Width              uint32
	AccelFlags                 uint32
	Pixclock                   uint32
	LeftMargin, RightMargin    uint32
	UpperMargin, LowerMargin   uint32
	HsyncLen, VsyncLen         uint32
	Sync, Vmode, Rotate, Color uint32
	Reserved                   [4]uint32
}

// fbFixScreeninfo mirrors struct fb_fix_screeninfo on a 32 bit kernel.
type fbFixScreeninfo struct {
	ID           [16]byte
	SmemStart    uintptr
	SmemLen      uint32
	Type         uint32
	TypeAux      uint32
	Visual       uint32
	Xpanstep     uint16
	Ypanstep     uint16
	Ywrapstep    uint16
	LineLength   uint32
	MmioStart    uintptr
	MmioLen      uint32
	Accel        uint32
	Capabilities uint16
	Reserved     [2]uint16
}

func fbIoctl(fd int, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

// fbIoctlVal is for ioctls that take a plain value instead of a pointer.
func fbIoctlVal(fd int, req, val uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, val); e != 0 {
		return e
	}
	return nil
}

// fbInfo reads both screen info structures of an open framebuffer.
func fbInfo(fd int) (v fbVarScreeninfo, fix fbFixScreeninfo, err error) {
	if err = fbIoctl(fd, fbioGetFScreenInfo, unsafe.Pointer(&fix)); err != nil {
		return v, fix, fmt.Errorf("FBIOGET_FSCREENINFO: %w", err)
	}
	if err = fbIoctl(fd, fbioGetVScreenInfo, unsafe.Pointer(&v)); err != nil {
		return v, fix, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	return v, fix, nil
}
