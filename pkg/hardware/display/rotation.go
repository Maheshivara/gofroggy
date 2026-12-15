package display

import (
	"fmt"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// contentRotation returns the clockwise rotation, in degrees, to apply to the
// frame so that it shows upright, and where that was decided.
//
// The device tree's /hcrtos/rotate/rotate is the clockwise angle the panel is
// turned by relative to the picture, so the picture is turned back by the rest
// of the full circle: 270 on the SF3000 means the frame is rotated 90 degrees
// clockwise.
func contentRotation(cfg Config, board *dtb.Board, xres, yres int) (deg int, source string) {
	switch {
	case cfg.Rotation != RotationNone:
		return cfg.Rotation.Degrees(), "Config.Rotation=" + cfg.Rotation.String()
	case board != nil && board.Rotation.Present:
		return (360 - board.Rotation.Degrees) % 360,
			fmt.Sprintf("%s rotate=%d", board.Path, board.Rotation.Degrees)
	case yres > xres:
		// A portrait framebuffer is the SF3000 panel, whose rotate is 270.
		return 90, "portrait framebuffer"
	default:
		return 0, "landscape framebuffer"
	}
}
