package display

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// Output types of the display engine, as dis_type_e numbers them.
const (
	disTypeSD  = 0
	disTypeHD  = 1 // the panel on the SF3000
	disTypeUHD = 2
)

// FBChannel is where a color channel sits in a framebuffer pixel, in bits.
type FBChannel struct{ Offset, Length int }

// FBMode is the live mode of a framebuffer device, as the kernel reports it.
type FBMode struct {
	Xres, Yres               int
	XresVirtual, YresVirtual int
	Xoffset, Yoffset         int
	BitsPerPixel             int
	Stride                   int // bytes per line
	SmemStart, SmemLen       uint32
	Rotate, Nonstd           uint32

	Red, Green, Blue, Alpha FBChannel // Alpha.Length is 0 without an alpha channel
}

// ReadFBMode reads the mode of /dev/fb0 without changing anything. It can be
// called while another program is using the framebuffer.
func ReadFBMode() (FBMode, error) { return ReadFBModeOf("/dev/fb0") }

// ReadFBModeOf is ReadFBMode for another framebuffer device, such as /dev/fb1.
func ReadFBModeOf(path string) (FBMode, error) {
	var m FBMode
	err := withDevice(path, syscall.O_RDONLY, func(fd int) error {
		v, fix, err := fbInfo(fd)
		if err != nil {
			return err
		}
		m = FBMode{
			Xres: int(v.Xres), Yres: int(v.Yres),
			XresVirtual: int(v.XresVirtual), YresVirtual: int(v.YresVirtual),
			Xoffset: int(v.Xoffset), Yoffset: int(v.Yoffset),
			BitsPerPixel: int(v.BitsPerPixel),
			Stride:       int(fix.LineLength),
			SmemStart:    uint32(fix.SmemStart), SmemLen: fix.SmemLen,
			Rotate: v.Rotate, Nonstd: v.Nonstd,
			Red:   FBChannel{int(v.Red.Offset), int(v.Red.Length)},
			Green: FBChannel{int(v.Green.Offset), int(v.Green.Length)},
			Blue:  FBChannel{int(v.Blue.Offset), int(v.Blue.Length)},
			Alpha: FBChannel{int(v.Transp.Offset), int(v.Transp.Length)},
		}
		return nil
	})
	return m, err
}

func (m FBMode) String() string {
	return fmt.Sprintf("%dx%d virtual %dx%d offset (%d,%d) %dbpp stride %d smem 0x%08x+0x%x rotate=%d nonstd=%d R%d/%d G%d/%d B%d/%d A%d/%d",
		m.Xres, m.Yres, m.XresVirtual, m.YresVirtual, m.Xoffset, m.Yoffset,
		m.BitsPerPixel, m.Stride, m.SmemStart, m.SmemLen, m.Rotate, m.Nonstd,
		m.Red.Offset, m.Red.Length, m.Green.Offset, m.Green.Length,
		m.Blue.Offset, m.Blue.Length, m.Alpha.Offset, m.Alpha.Length)
}

// Assess compares the mode of the framebuffer called name with the panel the
// device tree describes and says whether the display engine has to rotate or
// resample the image on its way to the LCD. Resampling there is invisible to
// the application and to screenshots, and is what makes text soft.
func (m FBMode) Assess(name string, b *dtb.Board) []string {
	pw, ph, ok := panelNative(b)
	if !ok {
		return []string{"no panel in the device tree: cannot tell whether " + name + " is scanned out 1:1"}
	}

	var out []string
	switch {
	case m.Xres == pw && m.Yres == ph:
		out = append(out, fmt.Sprintf("%s is %dx%d, the panel's native size: scan-out can be 1:1", name, m.Xres, m.Yres))
	case m.Xres == ph && m.Yres == pw:
		out = append(out, fmt.Sprintf("%s is %dx%d but the panel is natively %dx%d: the display engine has to rotate it", name, m.Xres, m.Yres, pw, ph))
	default:
		out = append(out, fmt.Sprintf("%s is %dx%d, not related to the panel's %dx%d: the display engine has to scale it, which blurs", name, m.Xres, m.Yres, pw, ph))
	}
	if m.Rotate != 0 || m.Nonstd != 0 {
		out = append(out, fmt.Sprintf("%s reports rotate=%d nonstd=%d, the driver applies a transform", name, m.Rotate, m.Nonstd))
	}
	return out
}

// DisScreen is the area the display engine reports for one output.
type DisScreen struct {
	Type       int // 0 SD, 1 HD (the panel), 2 UHD
	X, Y, W, H int
	Err        error // set when the firmware does not drive this output
}

// ReadDisScreens asks /dev/dis for the screen area of each output type.
func ReadDisScreens() ([]DisScreen, error) {
	var out []DisScreen
	err := withDevice("/dev/dis", syscall.O_RDONLY, func(fd int) error {
		for t := disTypeSD; t <= disTypeUHD; t++ {
			req := struct {
				Type       int32
				X, Y, W, H uint16
			}{Type: int32(t)}

			s := DisScreen{Type: t}
			if err := fbIoctl(fd, disGetScreenInfo, unsafe.Pointer(&req)); err != nil {
				s.Err = err
			} else {
				s.X, s.Y, s.W, s.H = int(req.X), int(req.Y), int(req.W), int(req.H)
			}
			out = append(out, s)
		}
		return nil
	})
	return out, err
}

// ScanoutReport is the result of comparing the framebuffer memory that the
// display hardware reads with the frame the application drew.
type ScanoutReport struct {
	Page, Yoffset        int
	OwnPage              bool // the page shown is one this controller writes
	Compared, Mismatched int
	FirstX, FirstY       int // first differing framebuffer pixel
	Want, Got            uint32
}

// OK reports whether every pixel matched.
func (r ScanoutReport) OK() bool { return r.Compared > 0 && r.Mismatched == 0 }

func (r ScanoutReport) String() string {
	s := fmt.Sprintf("page %d (yoffset %d, own page=%t): %d of %d pixels differ",
		r.Page, r.Yoffset, r.OwnPage, r.Mismatched, r.Compared)
	if r.Mismatched > 0 {
		s += fmt.Sprintf("; first at fb (%d,%d) want 0x%x got 0x%x", r.FirstX, r.FirstY, r.Want, r.Got)
	}
	return s
}

// VerifyScanout compares the framebuffer page being shown with the frame the
// application drew (the one screenshots are made from), pixel by pixel,
// through the controller's own rotation. Call it after Update.
//
// A clean result proves the memory the display engine reads is exact, so any
// softness on the panel comes from the hardware after that point.
func (d *FBDisplayController) VerifyScanout() (ScanoutReport, error) {
	var v fbVarScreeninfo
	if err := fbIoctl(d.fd, fbioGetVScreenInfo, unsafe.Pointer(&v)); err != nil {
		return ScanoutReport{}, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	return d.compareScanout(int(v.Yoffset))
}

// compareScanout checks the page that the pan offset yoffset selects.
func (d *FBDisplayController) compareScanout(yoffset int) (ScanoutReport, error) {
	if d.yres == 0 {
		return ScanoutReport{}, fmt.Errorf("framebuffer has no height")
	}
	r := ScanoutReport{Yoffset: yoffset, Page: yoffset / d.yres}
	r.OwnPage = r.Page == d.pageIDs[0] || r.Page == d.pageIDs[1]

	base := d.fbPage(r.Page)
	if base+d.stride*d.yres > max(len(d.pix), len(d.pix32)) {
		return r, fmt.Errorf("page %d is outside the mapped framebuffer", r.Page)
	}

	first := true
	for y := range d.yres {
		for x := range d.xres {
			want := d.presentation.color
			if a, b := d.xmap[x], d.ystart[y]; a >= 0 && b >= 0 {
				want = d.buf[a+b]
			}

			var wantPixel, gotPixel uint32
			if d.pix32 != nil {
				wantPixel, gotPixel = d.table[want], d.pix32[base+y*d.stride+x]
			} else {
				wantPixel, gotPixel = uint32(want), uint32(d.pix[base+y*d.stride+x])
			}

			r.Compared++
			if gotPixel != wantPixel {
				r.Mismatched++
				if first {
					first = false
					r.FirstX, r.FirstY, r.Want, r.Got = x, y, wantPixel, gotPixel
				}
			}
		}
	}
	return r, nil
}
