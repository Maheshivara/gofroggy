package display

import (
	"strings"
	"testing"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

func boardRotating(deg int) *dtb.Board {
	return &dtb.Board{Path: "x", Rotation: dtb.Rotation{Present: true, Degrees: deg}}
}

// The tree states a clockwise angle; the frame is turned back by the rest of
// the full circle.
func TestContentRotationFromDeviceTree(t *testing.T) {
	for treeDeg, want := range map[int]int{0: 0, 90: 270, 180: 180, 270: 90} {
		got, src := contentRotation(Config{}, boardRotating(treeDeg), 480, 854)
		if got != want || !strings.Contains(src, "rotate=") {
			t.Errorf("rotate=%d -> %d (%s), want %d", treeDeg, got, src, want)
		}
	}
}

func TestContentRotationPrecedence(t *testing.T) {
	cfg := Config{Rotation: RotationC180}
	if got, _ := contentRotation(cfg, boardRotating(270), 480, 854); got != 180 {
		t.Errorf("Config.Rotation must win, got %d", got)
	}
	cfg = Config{Rotation: RotationC0}
	if got, _ := contentRotation(cfg, boardRotating(270), 480, 854); got != 0 {
		t.Errorf("RotationC0 forces no rotation, got %d", got)
	}
	if got, _ := contentRotation(Config{}, nil, 480, 854); got != 90 {
		t.Errorf("portrait framebuffer without a tree = %d, want 90", got)
	}
	if got, _ := contentRotation(Config{}, nil, 854, 480); got != 0 {
		t.Errorf("landscape framebuffer without a tree = %d, want 0", got)
	}
	if got, _ := contentRotation(Config{}, &dtb.Board{}, 854, 480); got != 0 {
		t.Errorf("a tree without rotate = %d, want 0", got)
	}
}

func TestSF3000TreeRotatesNinety(t *testing.T) {
	if got, _ := contentRotation(Config{}, sf3000(t), 480, 854); got != 90 {
		t.Errorf("SF3000 = %d, want 90", got)
	}
}
