// fps shows a bar bouncing across the screen with the frame rate and the
// display timings, to check how fast the display path is.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/gfx/primitives"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

const (
	colorWhite uint16 = 0xFFFF
	colorGreen uint16 = 0x07E0
	colorCyan  uint16 = 0x07FF
	colorRed   uint16 = 0xF800

	barWidth      = 20
	barSpeed      = 240.0 // logical pixels per second
	logEveryFrame = 60
)

type fpsScene struct {
	scene.Base
	mgr  *scene.SceneManager
	font *text.Font

	barX, barDir float64

	fps    float64
	frames int
	timer  float64

	drawTime time.Duration
}

func (s *fpsScene) Init(mgr *scene.SceneManager) error {
	s.mgr = mgr
	s.barDir = 1

	d := mgr.Drawer()
	font, err := d.LoadFont("", 20)
	if err != nil {
		return err
	}
	s.font = font

	st := d.DisplayController.Stats()
	lw, lh := d.DisplayController.LogicalSize()
	mgr.Logf("display: backend=%s render=%dx%d logical=%dx%d vsync=%v",
		st.Backend, d.DisplayController.Width(), d.DisplayController.Height(), lw, lh, st.VSyncActive)
	return nil
}

func (s *fpsScene) Update(dt float64, _ *input.InputController) error {
	s.frames++
	s.timer += dt
	if s.timer >= 1 {
		s.fps = float64(s.frames) / s.timer
		s.frames, s.timer = 0, 0
	}

	w, _ := s.mgr.Drawer().DisplayController.LogicalSize()
	maxX := float64(w - barWidth)
	s.barX += s.barDir * barSpeed * dt
	if s.barX >= maxX || s.barX <= 0 {
		s.barX = min(max(s.barX, 0), maxX)
		s.barDir = -s.barDir
	}
	return nil
}

func (s *fpsScene) Draw(d *gfx.Drawer) {
	start := time.Now()
	w, h := d.DisplayController.LogicalSize()

	d.Primitives.DrawRectangle(
		primitives.Rectangle{Origin: primitives.Point{X: int(s.barX), Y: 40}, Width: barWidth, Height: h - 80},
		primitives.DrawConfig{Color: colorCyan, FillColor: colorCyan, IsFilled: true},
	)

	ascent, _ := s.font.GetMetrics()
	color := colorGreen
	if s.fps < 30 {
		color = colorRed
	}
	d.Text.DrawText(s.font, fmt.Sprintf("FPS: %.1f", s.fps), 10, 10+ascent, color)

	hint := "SELECT+START: EXIT"
	hintW, _ := s.font.MeasureText(hint)
	d.Text.DrawText(s.font, hint, (w-hintW)/2, h-10, colorWhite)

	if s.frames == 0 {
		st := d.DisplayController.Stats()
		s.mgr.Logf("draw=%v copy=%v wait=%v show=%v fps=%.1f", s.drawTime, st.Copy, st.Wait, st.Show, s.fps)
	}
	s.drawTime = time.Since(start)
}

// backend is set at build time to compare backends:
// go build -ldflags "-X main.backend=drive" (needs cgo).
var backend = "auto"

func main() {
	be, err := display.ParseBackend(backend)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	opts := scene.Options{
		Display: display.Config{Backend: be, HideSystemOSD: true, TrackDrawDamage: true},
		Screenshot: scene.Screenshot{
			Dir:     "/mnt/sdcard/screenshots",
			Buttons: []mapping.InputButton{mapping.L1, mapping.R1},
		},
		LogPath: "/mnt/sdcard/test.log",
	}
	if err := scene.Run(opts, &fpsScene{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
