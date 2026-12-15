package display

import "testing"

func TestPresentationPlacement(t *testing.T) {
	native := newPresentation(Config{}, 854, 480, 854, 480)
	if !native.native(854, 480) {
		t.Error("a panel-sized render is native")
	}

	center := newPresentation(Config{Scaling: ScalingCenter}, 400, 240, 854, 480)
	if center.native(400, 240) || center.x != (854-400)/2 || center.y != (480-240)/2 {
		t.Errorf("center: %+v", center)
	}
	if center.xmap[0] != -1 || center.xmap[center.x] != 0 || center.xmap[center.x+399] != 399 {
		t.Error("center map wrong at the bar edge")
	}

	fit := newPresentation(Config{Scaling: ScalingFit}, 400, 240, 854, 480)
	if fit.activeH != 480 || fit.activeW != 800 {
		t.Errorf("fit keeps the aspect ratio: %dx%d", fit.activeW, fit.activeH)
	}

	stretch := newPresentation(Config{Scaling: ScalingStretch}, 400, 240, 854, 480)
	if stretch.activeW != 854 || stretch.activeH != 480 {
		t.Errorf("stretch covers the panel: %dx%d", stretch.activeW, stretch.activeH)
	}
	if stretch.xmap[853] != 399 || stretch.ymap[479] != 239 {
		t.Error("stretch maps the last pixel to the last source pixel")
	}
}

func TestComposeCopiesOnlyDamage(t *testing.T) {
	p := newPresentation(Config{Scaling: ScalingCenter, BackgroundColor: 7}, 4, 2, 8, 4)
	src := []uint16{1, 2, 3, 4, 5, 6, 7, 8}
	dst := make([]uint16, 8*4)

	if _, err := p.compose(dst, src, 4, 2, damage{0, 1, 0, 3}, true); err != nil {
		t.Fatal(err)
	}
	if dst[0] != 7 || dst[2*8+2] != 5 || dst[1*8+2] != 1 {
		t.Fatalf("first compose: %v", dst)
	}

	src[0] = 99
	if _, err := p.compose(dst, src, 4, 2, damage{0, 0, 0, 0}, false); err != nil {
		t.Fatal(err)
	}
	if dst[1*8+2] != 99 {
		t.Errorf("damaged pixel not copied: %d", dst[1*8+2])
	}
}
