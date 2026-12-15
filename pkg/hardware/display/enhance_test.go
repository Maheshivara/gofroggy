package display

import (
	"strings"
	"testing"
)

func TestIoctlNumbers(t *testing.T) {
	for name, c := range map[string][2]uintptr{
		"set scale":   {hcfbioSetScale, 0x80080d00},
		"set enhance": {hcfbioSetEnhance, 0x80180d01},
		"get enhance": {hcfbioGetEnhance, 0x40180d02},
		"screen info": {disGetScreenInfo, 0xc00c0e0c},
		"vsync":       {mipsIoctl(ioctlWrite, 'F', 0x20, 4), fbioWaitForVSync},
	} {
		if c[0] != c[1] {
			t.Errorf("%s = %#x, want %#x", name, c[0], c[1])
		}
	}
}

func TestEnhanceValues(t *testing.T) {
	if err := NeutralFBEnhance().validate(); err != nil {
		t.Errorf("neutral: %v", err)
	}
	if got := NeutralFBEnhance().WithSharpness(-3).Sharpness; got != 0 {
		t.Errorf("clamped low = %d", got)
	}
	if got := NeutralFBEnhance().WithSharpness(99).Sharpness; got != 10 {
		t.Errorf("clamped high = %d", got)
	}
	for _, bad := range []FBEnhance{
		{Brightness: 101, Contrast: 50, Saturation: 50, Hue: 50, Sharpness: 5},
		{Brightness: 50, Contrast: -1, Saturation: 50, Hue: 50, Sharpness: 5},
		{Brightness: 50, Contrast: 50, Saturation: 50, Hue: 50, Sharpness: 11},
		{Brightness: 50, Contrast: 50, Saturation: 50, Hue: 50, Sharpness: 5, CSCMode: 2},
	} {
		if bad.validate() == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestEnhanceNeedsAValidDevice(t *testing.T) {
	if _, err := acquireEnhance("/dev/does-not-exist", *NeutralFBEnhance()); err == nil {
		t.Error("missing device must fail")
	}
	if err := WriteFBEnhance("/dev/does-not-exist", FBEnhance{Sharpness: 50}); err == nil {
		t.Error("invalid values must fail before touching the device")
	}
}

func TestNativeModeHelpers(t *testing.T) {
	for _, c := range [][4]int{{0, 480, 480, 854}, {480, 854, 70000, 854}, {480, -1, 480, 854}} {
		if err := setFBScale(-1, c[0], c[1], c[2], c[3]); err == nil {
			t.Errorf("scale %v accepted", c)
		}
	}
	if _, _, ok := panelNative(nil); ok {
		t.Error("no board has no native size")
	}
}

func TestFBPixelTable(t *testing.T) {
	rgb565 := rgb565Var(1, 1, 1)
	if table, err := fbPixelTable(&rgb565); table != nil || err != nil {
		t.Errorf("RGB565: %v %v", table != nil, err)
	}

	argb := argbVar(1, 1, 1)
	table, err := fbPixelTable(&argb)
	if err != nil || len(table) != 1<<16 {
		t.Fatalf("ARGB8888: %d entries, %v", len(table), err)
	}
	for in, want := range map[uint16]uint32{
		0x0000: 0xff000000, 0xffff: 0xffffffff, 0xf800: 0xffff0000,
		0x07e0: 0xff00ff00, 0x001f: 0xff0000ff,
	} {
		if table[in] != want {
			t.Errorf("table[%#04x] = %#08x, want %#08x", in, table[in], want)
		}
	}

	xrgb := argb
	xrgb.Transp = fbBitfield{}
	if table, _ := fbPixelTable(&xrgb); table[0xffff] != 0x00ffffff {
		t.Errorf("no alpha channel: %#08x", table[0xffff])
	}

	bad := []fbVarScreeninfo{
		{BitsPerPixel: 24},
		{BitsPerPixel: 32, Red: fbBitfield{16, 8, 0}, Green: fbBitfield{16, 8, 0}, Blue: fbBitfield{0, 8, 0}},
		{BitsPerPixel: 32, Red: fbBitfield{28, 8, 0}, Green: fbBitfield{8, 8, 0}, Blue: fbBitfield{0, 8, 0}},
		{BitsPerPixel: 32, Red: fbBitfield{16, 6, 0}, Green: fbBitfield{8, 8, 0}, Blue: fbBitfield{0, 8, 0}},
	}
	for i, v := range bad {
		if _, err := fbPixelTable(&v); err == nil {
			t.Errorf("bad mode %d accepted", i)
		}
	}
}

func TestAssess(t *testing.T) {
	b := sf3000(t) // native panel 480x854
	cases := []struct {
		m    FBMode
		want string
	}{
		{FBMode{Xres: 480, Yres: 854}, "scan-out can be 1:1"},
		{FBMode{Xres: 854, Yres: 480}, "has to rotate"},
		{FBMode{Xres: 720, Yres: 1280}, "has to scale"},
	}
	for _, c := range cases {
		notes := c.m.Assess("fb0", b)
		if len(notes) == 0 || !strings.Contains(notes[0], c.want) {
			t.Errorf("%dx%d: %q, want %q", c.m.Xres, c.m.Yres, notes, c.want)
		}
	}
	if notes := (FBMode{Xres: 1, Yres: 1}).Assess("fb1", nil); len(notes) != 1 {
		t.Errorf("no board: %q", notes)
	}
}
