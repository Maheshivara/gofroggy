// sprites plays the animations of a sprite sheet; LEFT and RIGHT change the
// animation, UP and DOWN the scale.
package main

import (
	"embed"
	"fmt"
	"os"

	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

//go:embed img/*.png
var imgFS embed.FS

func main() {
	opts := scene.Options{
		Display: display.Config{},
		Screenshot: scene.Screenshot{
			Dir:     "/mnt/sdcard/screenshots",
			Buttons: []mapping.InputButton{mapping.L1, mapping.R1},
		},
		LogPath: "/mnt/sdcard/test.log",
	}
	if err := scene.Run(opts, NewSpriteDemo(imgFS)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
