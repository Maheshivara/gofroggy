package display

import (
	"math/rand"
	"testing"
)

func newTestFrame(t *testing.T, cfg Config, w, h int) *frame {
	t.Helper()
	f := &frame{}
	cfg.Width, cfg.Height = w, h
	if err := f.configure(cfg, 854, 480); err != nil {
		t.Fatal(err)
	}
	return f
}

func contains(outer, inner damage) bool {
	return inner.empty() || (!outer.empty() &&
		outer.r0 <= inner.r0 && outer.r1 >= inner.r1 && outer.c0 <= inner.c0 && outer.c1 >= inner.c1)
}

// The reported area must always cover every pixel that differs from the frame
// shown last, whichever way damage is tracked.
func TestChangedCoversEveryDifference(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{"compare", Config{}},
		{"tracked", Config{TrackDrawDamage: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const w, h = 64, 32
			f := newTestFrame(t, tc.cfg, w, h)
			shown := make([]uint16, w*h)
			f.changed(true) // first frame: everything
			rng := rand.New(rand.NewSource(7))

			for step := range 200 {
				switch rng.Intn(5) {
				case 0:
					f.SetPixel(rng.Intn(w), rng.Intn(h), uint16(rng.Intn(3)))
				case 1:
					f.HLine(rng.Intn(w), rng.Intn(w), rng.Intn(h), uint16(rng.Intn(3)))
				case 2:
					f.Clear(uint16(rng.Intn(2)))
				case 3:
					f.Buffer()[rng.Intn(w*h)] = uint16(rng.Intn(3))
				}

				dm := f.changed(true)
				for i := range shown {
					if shown[i] != f.buf[i] {
						r, c := i/w, i%w
						if !contains(dm, damage{r, r, c, c}) {
							t.Fatalf("step %d: pixel (%d,%d) changed but the area is %+v", step, c, r, dm)
						}
					}
				}
				copy(shown, f.buf)
			}
		})
	}
}

func TestChangedWithoutCheckIsWholeFrame(t *testing.T) {
	f := newTestFrame(t, Config{}, 64, 32)
	for range 3 {
		if dm := f.changed(false); dm != f.fullDamage() {
			t.Fatalf("got %+v", dm)
		}
	}
}

func TestIdenticalFramesReportNothing(t *testing.T) {
	f := newTestFrame(t, Config{}, 64, 32)
	f.changed(true)
	if dm := f.changed(true); !dm.empty() {
		t.Errorf("unchanged frame reported %+v", dm)
	}
	f.SetPixel(10, 5, 9)
	if dm := f.changed(true); dm != (damage{5, 5, 10, 10}) && !contains(dm, damage{5, 5, 10, 10}) {
		t.Errorf("one pixel reported %+v", dm)
	}
}

func TestHelpersClip(t *testing.T) {
	f := newTestFrame(t, Config{}, 64, 32)
	f.SetPixel(-1, 0, 1)
	f.SetPixel(64, 0, 1)
	f.HLine(-10, 200, 5, 7)
	f.HLine(0, 5, 99, 7)
	if f.GetPixel(0, 5) != 7 || f.GetPixel(63, 5) != 7 || f.GetPixel(-1, -1) != 0 || f.GetPixel(64, 0) != 0 {
		t.Error("clipping or GetPixel wrong")
	}
	f.Clear(0xabcd)
	for i, c := range f.buf {
		if c != 0xabcd {
			t.Fatalf("pixel %d = %#x after Clear", i, c)
		}
	}
}

func TestResolveSize(t *testing.T) {
	if w, h, err := resolveSize(Config{}, 854, 480); err != nil || w != 854 || h != 480 {
		t.Errorf("default: %d %d %v", w, h, err)
	}
	for name, c := range map[string]Config{
		"only width":      {Width: 100},
		"odd":             {Width: 101, Height: 100},
		"too big":         {Width: 5000, Height: 100},
		"too small":       {Width: 0, Height: 0, Scaling: ScalingMode(9)},
		"larger centered": {Width: 1000, Height: 480},
	} {
		if _, _, err := resolveSize(c, 854, 480); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, _, err := resolveSize(Config{Width: 1000, Height: 480, Scaling: ScalingFit}, 854, 480); err != nil {
		t.Errorf("fit may be larger than the panel: %v", err)
	}
}
