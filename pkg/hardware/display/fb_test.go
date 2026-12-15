package display

import (
	"math/rand"
	"testing"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

const sf3000DTB = "../dtb/testdata/sf3000.dtb"

func sf3000(t *testing.T) *dtb.Board {
	t.Helper()
	b, err := dtb.ReadBoard(sf3000DTB)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type fakeOutput struct {
	pans   []uint32
	vsyncs int
}

func (f *fakeOutput) pan(v *fbVarScreeninfo) error {
	f.pans = append(f.pans, v.Yoffset)
	return nil
}

func (f *fakeOutput) waitVSync() error {
	f.vsyncs++
	return nil
}

func rgb565Var(xres, yres, pages int) fbVarScreeninfo {
	return fbVarScreeninfo{
		Xres: uint32(xres), Yres: uint32(yres),
		XresVirtual: uint32(xres), YresVirtual: uint32(yres * pages),
		BitsPerPixel: 16,
		Red:          fbBitfield{11, 5, 0}, Green: fbBitfield{5, 6, 0}, Blue: fbBitfield{0, 5, 0},
	}
}

func argbVar(xres, yres, pages int) fbVarScreeninfo {
	v := rgb565Var(xres, yres, pages)
	v.BitsPerPixel = 32
	v.Red, v.Green, v.Blue, v.Transp = fbBitfield{16, 8, 0}, fbBitfield{8, 8, 0}, fbBitfield{0, 8, 0}, fbBitfield{24, 8, 0}
	return v
}

// newTestFB builds a controller over plain memory instead of a device.
func newTestFB(t *testing.T, cfg Config, board *dtb.Board, v fbVarScreeninfo, memInit func([]byte)) (*FBDisplayController, *fakeOutput) {
	t.Helper()
	bpp := int(v.BitsPerPixel) / 8
	fix := fbFixScreeninfo{LineLength: uint32(int(v.Xres) * bpp)}
	fix.SmemLen = uint32(int(v.YresVirtual) * int(fix.LineLength))

	mem := make([]byte, fix.SmemLen)
	if memInit != nil {
		memInit(mem)
	}
	out := &fakeOutput{}
	d, err := newFBController(fbParams{cfg: cfg, board: board, fd: -1, v: v, fix: fix, mem: mem, out: out})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.mem = nil })
	return d, out
}

// shown returns the framebuffer page last panned to, or the written page for
// fb1, as RGB565 values.
func shown(d *FBDisplayController, out *fakeOutput) []uint16 {
	page := d.pageIDs[0]
	if len(out.pans) > 0 {
		page = int(out.pans[len(out.pans)-1]) / d.yres
	}
	base := d.fbPage(page)
	px := make([]uint16, d.xres*d.yres)
	for y := range d.yres {
		for x := range d.xres {
			i := base + y*d.stride + x
			if d.pix32 != nil {
				px[y*d.xres+x] = uint16(d.pix32[i]) // the blue byte identifies the test pattern
			} else {
				px[y*d.xres+x] = d.pix[i]
			}
		}
	}
	return px
}

// rotateCW90 returns src (w x h) rotated 90 degrees clockwise, h x w.
func rotateCW90(src []uint16, w, h int) []uint16 {
	dst := make([]uint16, w*h)
	for y := range w { // destination rows
		for x := range h {
			dst[y*h+x] = src[(h-1-x)*w+y]
		}
	}
	return dst
}

func pattern(w, h int) []uint16 {
	p := make([]uint16, w*h)
	for i := range p {
		p[i] = uint16(i*2654435761>>7) | 1
	}
	return p
}

func equal(a, b []uint16) (int, bool) {
	if len(a) != len(b) {
		return -1, false
	}
	for i := range a {
		if a[i] != b[i] {
			return i, false
		}
	}
	return -1, true
}

// The native portrait mode must show the landscape frame as an exact
// rotation, with nothing dropped or duplicated.
func TestNativeModeIsExactRotation(t *testing.T) {
	d, out := newTestFB(t, Config{}, sf3000(t), rgb565Var(480, 854, 15), nil)
	if d.rot != 90 {
		t.Fatalf("rotation = %d (%s), want 90", d.rot, d.rotSource)
	}
	if w, h := d.LogicalSize(); w != 854 || h != 480 {
		t.Fatalf("logical size %dx%d, want 854x480", w, h)
	}

	frame := pattern(854, 480)
	copy(d.Buffer(), frame)
	if err := d.Update(); err != nil {
		t.Fatal(err)
	}

	if i, ok := equal(shown(d, out), rotateCW90(frame, 854, 480)); !ok {
		t.Fatalf("framebuffer differs from the rotated frame at %d", i)
	}
	rep, err := d.compareScanout(int(out.pans[0]))
	if err != nil || !rep.OK() || !rep.OwnPage {
		t.Fatalf("compareScanout: %+v %v", rep, err)
	}
	if len(d.invX) != 854 || len(d.invY) != 480 {
		t.Fatalf("inverse spans %d/%d", len(d.invX), len(d.invY))
	}
}

// Every combination of damage handling must leave the shown page equal to the
// frame, through partial updates, skipped frames, Clear and raw writes.
func TestUpdatesKeepEveryPageExact(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{"compare", Config{}},
		{"tracked", Config{TrackDrawDamage: true}},
		{"unchecked", Config{DisableFrameCheck: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, out := newTestFB(t, tc.cfg, sf3000(t), rgb565Var(480, 854, 15), nil)
			rng := rand.New(rand.NewSource(1))
			w, h := d.Width(), d.Height()

			for step := range 60 {
				switch rng.Intn(6) {
				case 0:
					for range 40 {
						d.SetPixel(rng.Intn(w), rng.Intn(h), uint16(rng.Intn(1<<16)))
					}
				case 1:
					d.HLine(rng.Intn(w), rng.Intn(w), rng.Intn(h), uint16(rng.Intn(1<<16)))
				case 2:
					d.Clear(uint16(rng.Intn(4)))
				case 3:
					x, y := rng.Intn(w-8), rng.Intn(h-8)
					for r := range 8 {
						for c := range 8 {
							d.Buffer()[(y+r)*w+x+c] = uint16(rng.Intn(1 << 16))
						}
					}
					d.MarkDirtyRect(x, y, x+7, y+7)
				case 4:
					// nothing changes
				case 5:
					d.SetPixel(0, 0, uint16(step))
				}
				if err := d.Update(); err != nil {
					t.Fatal(err)
				}
				if i, ok := equal(shown(d, out), rotateCW90(d.buf, w, h)); !ok {
					t.Fatalf("step %d: shown page differs at pixel %d", step, i)
				}
			}
			if d.Stats().Skipped == 0 && !tc.cfg.DisableFrameCheck {
				t.Error("no frame was skipped although some did not change")
			}
		})
	}
}

// fb1 is written in place and converted to 32 bit; its previous content is
// kept for Close.
func TestOverlayLayerWritesInPlace(t *testing.T) {
	cfg := Config{Layer: LayerFB1}
	d, out := newTestFB(t, cfg, sf3000(t), argbVar(480, 854, 1), func(m []byte) {
		for i := range m {
			m[i] = 0xAB
		}
	})
	if !d.inPlace || d.pageIDs != [2]int{0, 0} {
		t.Fatalf("inPlace=%v pages=%v", d.inPlace, d.pageIDs)
	}
	if len(d.saved) != 480*854*4 || d.saved[0] != 0xAB {
		t.Fatalf("original content not saved: %d bytes", len(d.saved))
	}

	frame := pattern(854, 480)
	copy(d.Buffer(), frame)
	if err := d.Update(); err != nil {
		t.Fatal(err)
	}
	if len(out.pans) != 0 {
		t.Errorf("an in-place layer must not pan: %v", out.pans)
	}

	// The blue byte of every pixel carries the low bits of the RGB565 blue.
	want := rotateCW90(frame, 854, 480)
	for i, c := range want {
		px := d.pix32[i]
		if px>>24 != 0xff || px != d.table[c] {
			t.Fatalf("pixel %d = %08x, want %08x", i, px, d.table[c])
		}
	}
	if rep, err := d.compareScanout(0); err != nil || !rep.OK() {
		t.Fatalf("compareScanout: %+v %v", rep, err)
	}

	d.SetPixel(10, 10, 0x1234)
	if err := d.Update(); err != nil {
		t.Fatal(err)
	}
	if rep, _ := d.compareScanout(0); !rep.OK() {
		t.Fatalf("after a partial update: %+v", rep)
	}
}

// With KeepFBMode a landscape fb0 is not native: the frame is squeezed into it
// for the display engine to stretch back. It must still be self-consistent.
func TestLandscapeFB0KeepsWorking(t *testing.T) {
	d, out := newTestFB(t, Config{KeepFBMode: true}, sf3000(t), rgb565Var(854, 480, 15), nil)
	if d.rot != 90 || d.xres != 854 || d.yres != 480 {
		t.Fatalf("rot=%d size=%dx%d", d.rot, d.xres, d.yres)
	}
	copy(d.Buffer(), pattern(854, 480))
	if err := d.Update(); err != nil {
		t.Fatal(err)
	}
	if rep, err := d.compareScanout(int(out.pans[0])); err != nil || !rep.OK() {
		t.Fatalf("compareScanout: %+v %v", rep, err)
	}
}

func TestPageSelection(t *testing.T) {
	v := rgb565Var(480, 854, 15)
	v.Yoffset = 4 * 854
	d, out := newTestFB(t, Config{}, sf3000(t), v, nil)
	if d.pageIDs != [2]int{5, 6} {
		t.Fatalf("pages = %v, want [5 6]", d.pageIDs)
	}
	for range 3 {
		d.SetPixel(1, 1, uint16(len(out.pans)+1))
		if err := d.Update(); err != nil {
			t.Fatal(err)
		}
	}
	want := []uint32{5 * 854, 6 * 854, 5 * 854}
	for i, p := range out.pans {
		if p != want[i] {
			t.Errorf("pan %d = %d, want %d", i, p, want[i])
		}
	}

	few := rgb565Var(480, 854, 2)
	if _, err := newFBController(fbParams{cfg: Config{}, board: sf3000(t), fd: -1, v: few,
		fix: fbFixScreeninfo{LineLength: 960, SmemLen: 960 * 854 * 2}, mem: make([]byte, 960*854*2), out: &fakeOutput{}}); err == nil {
		t.Error("two pages are not enough for double buffering")
	}
}

func TestVSyncIsWaitedAfterPan(t *testing.T) {
	cfg := Config{}
	d, out := newTestFB(t, cfg, sf3000(t), rgb565Var(480, 854, 15), nil)
	d.vsyncActive = true
	d.SetPixel(0, 0, 1)
	if err := d.Update(); err != nil {
		t.Fatal(err)
	}
	if out.vsyncs != 1 || !d.Stats().VSyncActive {
		t.Errorf("vsyncs=%d stats=%+v", out.vsyncs, d.Stats())
	}
}

func TestRejectsUnsupportedModes(t *testing.T) {
	v := argbVar(480, 854, 15)
	_, err := newFBController(fbParams{cfg: Config{}, board: sf3000(t), fd: -1, v: v,
		fix: fbFixScreeninfo{LineLength: 1920, SmemLen: 1920 * 854 * 15}, mem: make([]byte, 1920*854*15), out: &fakeOutput{}})
	if err == nil {
		t.Error("fb0 must be RGB565")
	}
}

// Smaller renders, with bars or stretched, go through the same maps; every
// update must leave the framebuffer equal to what the maps say.
func TestScalingModesStayConsistent(t *testing.T) {
	for _, mode := range []ScalingMode{ScalingCenter, ScalingFit, ScalingStretch} {
		t.Run(mode.String(), func(t *testing.T) {
			cfg := Config{Width: 400, Height: 240, Scaling: mode, BackgroundColor: 0x1234, TrackDrawDamage: true}
			d, out := newTestFB(t, cfg, sf3000(t), rgb565Var(480, 854, 15), nil)
			rng := rand.New(rand.NewSource(3))

			for step := range 40 {
				switch rng.Intn(4) {
				case 0:
					for range 30 {
						d.SetPixel(rng.Intn(400), rng.Intn(240), uint16(rng.Intn(1<<16)))
					}
				case 1:
					d.HLine(rng.Intn(400), rng.Intn(400), rng.Intn(240), uint16(rng.Intn(1<<16)))
				case 2:
					d.Clear(uint16(rng.Intn(3)))
				case 3:
					d.Buffer()[rng.Intn(400*240)] = uint16(rng.Intn(1 << 16))
				}
				if err := d.Update(); err != nil {
					t.Fatal(err)
				}
				rep, err := d.compareScanout(int(out.pans[len(out.pans)-1]))
				if err != nil || !rep.OK() {
					t.Fatalf("step %d: %+v %v", step, rep, err)
				}
			}
		})
	}
}
