// primitives draws one shape at a time; UP and DOWN pick a setting, LEFT and
// RIGHT change it.
package main

import (
	"fmt"
	"os"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/gfx/primitives"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

type namedColor struct {
	name  string
	value uint16
}

var colors = []namedColor{
	{"Red", 0xF800}, {"Green", 0x07E0}, {"Blue", 0x001F}, {"Yellow", 0xFFE0},
	{"Cyan", 0x07FF}, {"Magenta", 0xF81F}, {"White", 0xFFFF}, {"Gray", 0x7BEF}, {"Black", 0x0000},
}

const (
	white  = 6 // index in colors
	gray   = 7
	yellow = 3
	cyan   = 4
	black  = 8
)

var (
	shapes       = []string{"Rectangle", "RoundedRec", "Circle", "Ellipse", "Triangle", "Star", "Line"}
	borderWidths = []int{1, 2, 3, 4, 6, 8, 10}
)

// setting is one row of the menu.
type setting int

const (
	settingShape setting = iota
	settingFilled
	settingFillColor
	settingBorderColor
	settingBorderWidth
	settingCount
)

type primitivesScene struct {
	scene.Base
	font *text.Font

	selected    setting
	shape       int
	filled      bool
	fillColor   int
	borderColor int
	borderWidth int
}

func (s *primitivesScene) Init(mgr *scene.SceneManager) error {
	font, err := mgr.Drawer().LoadFont("", 20)
	if err != nil {
		return err
	}
	s.font = font
	s.filled, s.fillColor, s.borderColor, s.borderWidth = true, 2, 0, 1
	return nil
}

func (s *primitivesScene) HandleInput(btn mapping.InputButton, pressed bool) bool {
	if !pressed {
		return false
	}
	switch btn {
	case mapping.UP:
		s.selected = (s.selected + settingCount - 1) % settingCount
	case mapping.DOWN:
		s.selected = (s.selected + 1) % settingCount
	case mapping.RIGHT, mapping.A:
		s.cycle(1)
	case mapping.LEFT:
		s.cycle(-1)
	default:
		return false
	}
	return true
}

func wrap(i, step, n int) int { return (i + step + n) % n }

func (s *primitivesScene) cycle(step int) {
	switch s.selected {
	case settingShape:
		s.shape = wrap(s.shape, step, len(shapes))
	case settingFilled:
		s.filled = !s.filled
	case settingFillColor:
		s.fillColor = wrap(s.fillColor, step, len(colors))
	case settingBorderColor:
		s.borderColor = wrap(s.borderColor, step, len(colors))
	case settingBorderWidth:
		s.borderWidth = wrap(s.borderWidth, step, len(borderWidths))
	}
}

func (s *primitivesScene) Draw(d *gfx.Drawer) {
	w, h := d.DisplayController.LogicalSize()
	ascent, descent := s.font.GetMetrics()
	lineH := max(ascent+descent, 18)

	title := "PRIMITIVES TEST"
	titleW, _ := s.font.MeasureText(title)
	d.Text.DrawText(s.font, title, (w-titleW)/2, 10+ascent, colors[white].value)

	s.drawShape(d, primitives.Point{X: w / 2, Y: h/2 - 25})
	s.drawMenu(d, w, h, lineH, ascent)

	footer := "PRESS SELECT + START TO EXIT"
	footerW, _ := s.font.MeasureText(footer)
	d.Text.DrawText(s.font, footer, (w-footerW)/2, h-5, colors[gray].value)
}

func (s *primitivesScene) drawShape(d *gfx.Drawer, c primitives.Point) {
	cfg := primitives.DrawConfig{
		Color:       colors[s.borderColor].value,
		FillColor:   colors[s.fillColor].value,
		IsFilled:    s.filled,
		BorderWidth: borderWidths[s.borderWidth],
	}
	at := func(dx, dy int) primitives.Point { return primitives.Point{X: c.X + dx, Y: c.Y + dy} }
	box := primitives.Point{X: c.X - 60, Y: c.Y - 40}

	switch shapes[s.shape] {
	case "Rectangle":
		d.Primitives.DrawRectangle(primitives.Rectangle{Origin: box, Width: 120, Height: 80}, cfg)
	case "RoundedRec":
		d.Primitives.DrawRoundedRect(primitives.RoundedRect{Origin: box, Width: 120, Height: 80, Radius: 20}, cfg)
	case "Circle":
		d.Primitives.DrawCircle(primitives.Circle{Center: c, Radius: 45}, cfg)
	case "Ellipse":
		d.Primitives.DrawEllipse(primitives.Ellipse{Center: c, RadiusX: 65, RadiusY: 40}, cfg)
	case "Triangle":
		d.Primitives.DrawPolygon(primitives.Polygon{Points: []primitives.Point{at(0, -55), at(60, 40), at(-60, 40)}}, cfg)
	case "Star":
		d.Primitives.DrawPolygon(primitives.Polygon{Points: []primitives.Point{
			at(0, -50), at(15, -15), at(50, -15), at(22, 10), at(35, 45),
			at(0, 25), at(-35, 45), at(-22, 10), at(-50, -15), at(-15, -15),
		}}, cfg)
	case "Line":
		d.Primitives.DrawLine(at(-70, -35), at(70, 35), cfg.Color, cfg.BorderWidth)
	}
}

func (s *primitivesScene) drawMenu(d *gfx.Drawer, w, h, lineH, ascent int) {
	rows := [settingCount][2]string{
		{"Shape", shapes[s.shape]},
		{"Filled", fmt.Sprintf("%t", s.filled)},
		{"Fill Color", colors[s.fillColor].name},
		{"Border Color", colors[s.borderColor].name},
		{"Border Width", fmt.Sprintf("%d px", borderWidths[s.borderWidth])},
	}

	top := h - int(settingCount)*(lineH+3) - 20
	for i, row := range rows {
		y := top + i*(lineH+3) + ascent
		labelColor, valueColor := colors[gray].value, colors[white].value
		value := row[1]
		if setting(i) == s.selected {
			labelColor, valueColor = colors[yellow].value, colors[cyan].value
			value = "< " + value + " >"
		}

		d.Text.DrawText(s.font, row[0], 20, y, labelColor)
		valueW, _ := s.font.MeasureText(value)
		d.Text.DrawText(s.font, value, w-valueW-20, y, valueColor)
	}
}

func main() {
	opts := scene.Options{
		Display: display.Config{},
		Screenshot: scene.Screenshot{
			Dir:     "/mnt/sdcard/screenshots",
			Buttons: []mapping.InputButton{mapping.L1, mapping.R1},
		},
		LogPath:    "/mnt/sdcard/test.log",
		Background: colors[black].value,
	}
	if err := scene.Run(opts, &primitivesScene{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
