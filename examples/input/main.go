// input shows which buttons are held.
package main

import (
	"fmt"
	"os"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

const (
	colorRed   uint16 = 0xF800
	colorGreen uint16 = 0x07E0
	colorGray  uint16 = 0x7BEF
	colorWhite uint16 = 0xFFFF

	sideMargin = 40
	rowGap     = 10
)

type label struct {
	text string
	btn  mapping.InputButton
}

// Three columns of four buttons; SELECT and START are drawn apart.
var columns = [][]label{
	{{"D-PAD UP", mapping.UP}, {"D-PAD DOWN", mapping.DOWN}, {"D-PAD LEFT", mapping.LEFT}, {"D-PAD RIGHT", mapping.RIGHT}},
	{{"BTN A", mapping.A}, {"BTN B", mapping.B}, {"BTN X", mapping.X}, {"BTN Y", mapping.Y}},
	{{"L1", mapping.L1}, {"R1", mapping.R1}, {"L2", mapping.L2}, {"R2", mapping.R2}},
}

type inputScene struct {
	scene.Base
	font *text.Font
	held [mapping.ButtonCount]bool
}

func (s *inputScene) Init(mgr *scene.SceneManager) error {
	font, err := mgr.Drawer().LoadFont("", 20)
	if err != nil {
		return err
	}
	s.font = font
	return nil
}

func (s *inputScene) HandleInput(btn mapping.InputButton, pressed bool) bool {
	s.held[btn] = pressed
	return true
}

func (s *inputScene) Draw(d *gfx.Drawer) {
	w, h := d.DisplayController.LogicalSize()
	ascent, descent := s.font.GetMetrics()
	lineH := ascent + descent

	centered := func(str string, y int, color uint16) {
		sw, _ := s.font.MeasureText(str)
		d.Text.DrawText(s.font, str, max((w-sw)/2, sideMargin), y, color)
	}
	button := func(l label, x, y int) {
		color := colorGray
		if s.held[l.btn] {
			color = colorGreen
		}
		d.Text.DrawText(s.font, l.text, x, y, color)
	}

	titleY := 10 + ascent
	centered("INPUT TEST", titleY, colorWhite)
	centered("PRESS SELECT + START TO EXIT", h-10-descent, colorRed)

	// Space the columns evenly between the margins.
	widths := make([]int, len(columns))
	total := 0
	for i, col := range columns {
		for _, l := range col {
			lw, _ := s.font.MeasureText(l.text)
			widths[i] = max(widths[i], lw)
		}
		total += widths[i]
	}
	gap := max((w-2*sideMargin-total)/(len(columns)-1), 10)

	startY := titleY + lineH + 10
	x := sideMargin
	for i, col := range columns {
		for row, l := range col {
			button(l, x, startY+row*(lineH+rowGap))
		}
		x += widths[i] + gap
	}

	systemY := startY + 5*(lineH+rowGap)
	selW, _ := s.font.MeasureText("SELECT")
	button(label{"SELECT", mapping.SELECT}, w/2-selW-10, systemY)
	button(label{"START", mapping.START}, w/2+10, systemY)
}

func main() {
	opts := scene.Options{
		Display: display.Config{},
		Screenshot: scene.Screenshot{
			Dir:     "/mnt/sdcard/screenshots",
			Buttons: []mapping.InputButton{mapping.L1, mapping.R1},
		},
		LogPath: "/mnt/sdcard/test.log",
	}
	if err := scene.Run(opts, &inputScene{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
