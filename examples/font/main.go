// font shows sample text in the built-in font and in every TTF or OTF font
// found in the font folder; LEFT and RIGHT change the font.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

const (
	fontDir  = "/mnt/sdcard/frogui/fonts"
	fontSize = 20

	colorRed    uint16 = 0xF800
	colorGreen  uint16 = 0x07E0
	colorBlue   uint16 = 0x001F
	colorYellow uint16 = 0xFFE0
	colorCyan   uint16 = 0x07FF
	colorGray   uint16 = 0x7BEF
	colorWhite  uint16 = 0xFFFF

	sideMargin   = 20
	verticalEdge = 10
)

type fontFile struct {
	name string
	path string // empty is the built-in font
}

// samples are the lines drawn with each font.
var samples = []struct {
	text  string
	color uint16
}{
	{"ABCDEFGHIJKLMNOPQRSTUVWXYZ", colorWhite},
	{"abcdefghijklmnopqrstuvwxyz", colorBlue},
	{"0123456789", colorYellow},
	{`!@#$%^&*()_+-=[]{}\|;:'",.<>/?` + "`~", colorCyan},
	{"مرحبا بك في إطار العمل", colorYellow},
	{"こんにちは 世界 漢字 測試", colorCyan},
}

type fontScene struct {
	scene.Base
	mgr   *scene.SceneManager
	files []fontFile
	index int
	cache map[string]*text.Font
}

func (s *fontScene) Init(mgr *scene.SceneManager) error {
	s.mgr = mgr
	s.cache = make(map[string]*text.Font)
	s.files = []fontFile{{name: "Built-in Basic (8x8)"}}

	entries, err := os.ReadDir(fontDir)
	if err != nil {
		mgr.Logf("fonts: cannot read %s: %v", fontDir, err)
	}
	for _, e := range entries {
		if ext := strings.ToLower(filepath.Ext(e.Name())); !e.IsDir() && (ext == ".ttf" || ext == ".otf") {
			s.files = append(s.files, fontFile{name: e.Name(), path: filepath.Join(fontDir, e.Name())})
			mgr.Logf("fonts: found %s", e.Name())
		}
	}
	_, err = s.font()
	return err
}

// font returns the selected font, loading it on first use.
func (s *fontScene) font() (*text.Font, error) {
	f := s.files[s.index]
	if cached, ok := s.cache[f.path]; ok {
		return cached, nil
	}
	s.mgr.Logf("fonts: loading [%d/%d] %s", s.index+1, len(s.files), f.name)
	loaded, err := s.mgr.Drawer().LoadFont(f.path, fontSize)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", f.name, err)
	}
	s.cache[f.path] = loaded
	return loaded, nil
}

func (s *fontScene) HandleInput(btn mapping.InputButton, pressed bool) bool {
	if !pressed {
		return false
	}
	switch btn {
	case mapping.LEFT:
		s.index = (s.index - 1 + len(s.files)) % len(s.files)
	case mapping.RIGHT:
		s.index = (s.index + 1) % len(s.files)
	default:
		return false
	}
	if _, err := s.font(); err != nil {
		// Fall back to the built-in font and forget the broken one.
		s.mgr.Logf("%v", err)
		s.files = append(s.files[:s.index], s.files[s.index+1:]...)
		s.index = 0
	}
	return true
}

func (s *fontScene) Draw(d *gfx.Drawer) {
	font, err := s.font()
	if err != nil {
		return
	}
	w, h := d.DisplayController.LogicalSize()
	ascent, descent := font.GetMetrics()
	lineH := ascent + descent
	gap := max(lineH/5, 2)

	centered := func(str string, top int, color uint16) {
		sw, _ := font.MeasureText(str)
		d.Text.DrawText(font, str, max((w-sw)/2, sideMargin), top+ascent, color)
	}

	y := verticalEdge
	centered("FONT TEST", y, colorWhite)
	y += lineH + gap
	centered(fmt.Sprintf("[%d/%d] %s", s.index+1, len(s.files), s.files[s.index].name), y, colorGreen)
	y += lineH + gap + 2

	for _, line := range samples {
		d.Text.DrawText(font, line.text, sideMargin, y+ascent, line.color)
		y += lineH + gap
	}

	exitY := h - verticalEdge - lineH
	centered("PRESS SELECT + START TO EXIT", exitY, colorRed)
	centered("< D-LEFT | D-RIGHT > CHANGE FONT", exitY-lineH-gap, colorGray)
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
	if err := scene.Run(opts, &fontScene{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
