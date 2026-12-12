package display

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// FBMode is the live mode of /dev/fb0, as the kernel reports it.
type FBMode struct {
	Xres, Yres               int
	XresVirtual, YresVirtual int
	Xoffset, Yoffset         int
	BitsPerPixel             int
	Stride                   int // bytes per line
	SmemStart, SmemLen       uint32
	Rotate, Nonstd           uint32

	// Channel layout as offset/length in bits (Alpha length 0: no alpha).
	Red, Green, Blue, Alpha fbField
}

type fbField struct{ Offset, Length int }

// ReadFBMode reads the mode of /dev/fb0 without changing anything. It can be
// called while another program (or backend) is using the framebuffer.
func ReadFBMode() (FBMode, error) { return ReadFBModeOf("/dev/fb0") }

// ReadFBModeOf is ReadFBMode for another framebuffer device, such as /dev/fb1.
func ReadFBModeOf(path string) (FBMode, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY, 0)
	if err != nil {
		return FBMode{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = syscall.Close(fd) }()

	var fix fbFixScreeninfo
	var v fbVarScreeninfo
	if err := fbIoctl(fd, fbioGetFScreenInfo, unsafe.Pointer(&fix)); err != nil {
		return FBMode{}, fmt.Errorf("FBIOGET_FSCREENINFO: %w", err)
	}
	if err := fbIoctl(fd, fbioGetVScreenInfo, unsafe.Pointer(&v)); err != nil {
		return FBMode{}, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	return FBMode{
		Xres: int(v.Xres), Yres: int(v.Yres),
		XresVirtual: int(v.XresVirtual), YresVirtual: int(v.YresVirtual),
		Xoffset: int(v.Xoffset), Yoffset: int(v.Yoffset),
		BitsPerPixel: int(v.BitsPerPixel),
		Stride:       int(fix.LineLength),
		SmemStart:    uint32(fix.SmemStart), SmemLen: fix.SmemLen,
		Rotate: v.Rotate, Nonstd: v.Nonstd,
		Red:   fbField{int(v.Red.Offset), int(v.Red.Length)},
		Green: fbField{int(v.Green.Offset), int(v.Green.Length)},
		Blue:  fbField{int(v.Blue.Offset), int(v.Blue.Length)},
		Alpha: fbField{int(v.Transp.Offset), int(v.Transp.Length)},
	}, nil
}

func (m FBMode) String() string {
	return fmt.Sprintf("%dx%d virtual %dx%d offset (%d,%d) %dbpp stride %d smem 0x%08x+0x%x rotate=%d nonstd=%d R%d/%d G%d/%d B%d/%d A%d/%d",
		m.Xres, m.Yres, m.XresVirtual, m.YresVirtual, m.Xoffset, m.Yoffset,
		m.BitsPerPixel, m.Stride, m.SmemStart, m.SmemLen, m.Rotate, m.Nonstd,
		m.Red.Offset, m.Red.Length, m.Green.Offset, m.Green.Length,
		m.Blue.Offset, m.Blue.Length, m.Alpha.Offset, m.Alpha.Length)
}

// Assess compares the framebuffer mode with the panel the device tree
// describes and says whether the display hardware has to rotate or resample
// the image on its way to the LCD. Resampling there is invisible to the
// application (and to screenshots) and is the usual cause of soft text.
func (m FBMode) Assess(b *dtb.Board) []string {
	var out []string
	if b == nil || !b.Panel.Valid() {
		return append(out, "no panel in the device tree: cannot tell whether fb0 is scanned out 1:1")
	}
	pw, ph := b.Panel.Width, b.Panel.Height
	switch {
	case m.Xres == pw && m.Yres == ph:
		out = append(out, fmt.Sprintf("fb0 is %dx%d, the panel's native size: scan-out can be 1:1", m.Xres, m.Yres))
	case m.Xres == ph && m.Yres == pw:
		out = append(out, fmt.Sprintf("fb0 is %dx%d but the panel is natively %dx%d: the display engine has to rotate it", m.Xres, m.Yres, pw, ph))
		if b.Rotation.Present {
			out = append(out, fmt.Sprintf("device tree rotate=%d: if the engine's rotation filters, fine detail such as text goes soft", b.Rotation.Degrees))
		}
	default:
		out = append(out, fmt.Sprintf("fb0 is %dx%d, not related to the panel's %dx%d: the display engine has to scale it, which blurs", m.Xres, m.Yres, pw, ph))
	}
	if m.Rotate != 0 || m.Nonstd != 0 {
		out = append(out, fmt.Sprintf("fb0 reports rotate=%d nonstd=%d, the driver applies a transform", m.Rotate, m.Nonstd))
	}
	return out
}

// ScanoutReport is the result of comparing the framebuffer memory that the
// display hardware reads with the frame the application drew.
type ScanoutReport struct {
	Page, Yoffset        int
	OwnPage              bool // the displayed page is one this backend writes
	Compared, Mismatched int
	FirstX, FirstY       int // first differing framebuffer pixel
	Want, Got            uint32
}

// OK reports whether every pixel matched.
func (r ScanoutReport) OK() bool { return r.Compared > 0 && r.Mismatched == 0 }

func (r ScanoutReport) String() string {
	var s strings.Builder
	fmt.Fprintf(&s, "page %d (yoffset %d, own page=%t): %d of %d pixels differ", r.Page, r.Yoffset, r.OwnPage, r.Mismatched, r.Compared)
	if r.Mismatched > 0 {
		fmt.Fprintf(&s, "; first at fb (%d,%d) want 0x%x got 0x%x", r.FirstX, r.FirstY, r.Want, r.Got)
	}
	return s.String()
}

// VerifyScanout compares the framebuffer page being displayed with the frame
// the application drew (the one screenshots are made from), pixel by pixel,
// through the backend's own rotation mapping. Call it after Update.
//
// A clean result proves the memory the display engine reads is pixel perfect,
// so any softness on the panel comes from the hardware after that point. It
// cannot see the hardware itself.
func (d *FBDisplayController) VerifyScanout() (ScanoutReport, error) {
	var v fbVarScreeninfo
	if err := fbIoctl(d.fd, fbioGetVScreenInfo, unsafe.Pointer(&v)); err != nil {
		return ScanoutReport{}, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	if d.yres == 0 {
		return ScanoutReport{}, fmt.Errorf("framebuffer has no height")
	}
	return d.compareScanout(int(v.Yoffset))
}

// compareScanout checks the page that yoffset selects.
func (d *FBDisplayController) compareScanout(yoffset int) (ScanoutReport, error) {
	r := ScanoutReport{Yoffset: yoffset, Page: yoffset / d.yres}
	r.OwnPage = r.Page == d.pageIDs[0] || r.Page == d.pageIDs[1]
	if (r.Page+1)*d.yres*d.stride > max(len(d.pix), len(d.pix32)) {
		return r, fmt.Errorf("displayed page %d is outside the mapped framebuffer", r.Page)
	}

	base := r.Page * d.yres * d.stride
	first := true
	for y := 0; y < d.yres; y++ {
		for x := 0; x < d.xres; x++ {
			want := d.presentation.color
			if a, b := d.xmap[x], d.ystart[y]; a >= 0 && b >= 0 {
				want = d.buf[a+b]
			}
			wantPixel, gotPixel := uint32(want), uint32(0)
			if d.pix32 != nil {
				wantPixel, gotPixel = d.table[want], d.pix32[base+y*d.stride+x]
			} else {
				gotPixel = uint32(d.pix[base+y*d.stride+x])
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
