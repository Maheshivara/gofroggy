// pixeltest checks how sharp the screen is and writes down what it finds.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

const (
	white uint16 = 0xFFFF
	red   uint16 = 0xF800
	grey  uint16 = 0x8410
)

// cardScene shows the test card and reports on the display.
type cardScene struct {
	scene.Base
	mgr      *scene.SceneManager
	cfg      display.Config
	fontPath string
	outDir   string

	card []uint16 // the finished card, copied to the screen every frame
	disp display.DisplayController
}

func (s *cardScene) Init(mgr *scene.SceneManager) error {
	s.mgr = mgr
	s.report("start")
	return nil
}

func (s *cardScene) HandleInput(btn mapping.InputButton, pressed bool) bool {
	if !pressed {
		return false
	}
	switch btn {
	case mapping.A:
		s.reconfigure("switch layer", func(c *display.Config) {
			c.Layer = display.LayerFB0
			if s.cfg.Layer == display.LayerFB0 {
				c.Layer = display.LayerFB1
			}
		})
	case mapping.B:
		s.reconfigure("toggle native mode", func(c *display.Config) { c.KeepFBMode = !c.KeepFBMode })
	case mapping.X:
		s.changeEnhance(func(display.FBEnhance) display.FBEnhance { return *display.NeutralFBEnhance() })
	case mapping.L1:
		s.changeEnhance(func(e display.FBEnhance) display.FBEnhance { return e.WithSharpness(int(e.Sharpness) - 1) })
	case mapping.R1:
		s.changeEnhance(func(e display.FBEnhance) display.FBEnhance { return e.WithSharpness(int(e.Sharpness) + 1) })
	case mapping.Y:
		s.checkMemory()
	default:
		return false
	}
	return true
}

func (s *cardScene) reconfigure(what string, update func(*display.Config)) {
	next := s.cfg
	update(&next)
	if err := s.mgr.Reconfigure(func(c *display.Config) { *c = next }); err != nil {
		s.mgr.Logf("%s failed: %v", what, err)
		return
	}
	s.cfg = next
	s.report(what)
}

func (s *cardScene) current() display.DisplayController { return s.mgr.Drawer().DisplayController }

// report writes what is known about the display and the layers.
func (s *cardScene) report(why string) {
	d := s.current()
	log := s.mgr.Logf
	log("== %s: layer %s, keepfbmode=%v, keepenhance=%v", why, s.cfg.Layer, s.cfg.KeepFBMode, s.cfg.KeepEnhance)

	if b := d.Board(); b != nil {
		log("%s", strings.TrimRight(b.Describe(), "\n"))
	} else {
		log("device tree: none found (set dtb= in pixeltest.conf)")
	}

	lw, lh := d.LogicalSize()
	log("backend=%s render=%dx%d logical=%dx%d", d.Stats().Backend, d.Width(), d.Height(), lw, lh)
	if di, ok := d.(interface{ DebugInfo() string }); ok {
		log("%s", di.DebugInfo())
	}

	for _, dev := range []string{"fb0", "fb1"} {
		m, err := display.ReadFBModeOf("/dev/" + dev)
		if err != nil {
			log("%s: %v", dev, err)
			continue
		}
		log("%s: %s", dev, m)
		if dev == s.cfg.Layer.String() {
			for _, note := range m.Assess(dev, d.Board()) {
				log("  - %s", note)
			}
		}
	}

	if e, err := display.ReadFBEnhance("/dev/" + s.cfg.Layer.String()); err != nil {
		log("%s enhance: %v", s.cfg.Layer, err)
	} else {
		log("%s enhance: %s", s.cfg.Layer, e)
	}
	if screens, err := display.ReadDisScreens(); err != nil {
		log("/dev/dis: %v", err)
	} else {
		for _, sc := range screens {
			if sc.Err != nil {
				log("dis screen type %d: %v", sc.Type, sc.Err)
			} else {
				log("dis screen type %d: %dx%d at (%d,%d)", sc.Type, sc.W, sc.H, sc.X, sc.Y)
			}
		}
	}
}

// checkMemory saves a screenshot and compares the framebuffer memory with the
// frame it was made from.
func (s *cardScene) checkMemory() {
	d := s.current()
	log := s.mgr.Logf
	log("== memory against screenshot")

	if err := d.SaveScreenshot(s.outDir); err != nil {
		log("screenshot: %v", err)
	} else {
		log("screenshot saved in %s (render %dx%d)", s.outDir, d.Width(), d.Height())
	}

	v, ok := d.(interface {
		VerifyScanout() (display.ScanoutReport, error)
	})
	if !ok {
		log("only the fb backend can read its framebuffer back; %s keeps its pixels in the driver", d.Stats().Backend)
		return
	}
	rep, err := v.VerifyScanout()
	switch {
	case err != nil:
		log("verify: %v", err)
	case rep.OK():
		log("MATCH: %s", rep)
		log("The framebuffer is exact. If the panel still looks soft, the display hardware resamples after this point.")
	default:
		log("DIFFERENT: %s", rep)
		log("The framebuffer does not hold the drawn frame: the softness starts before the hardware.")
	}
}

func (s *cardScene) changeEnhance(f func(display.FBEnhance) display.FBEnhance) {
	dev := "/dev/" + s.cfg.Layer.String()
	log := s.mgr.Logf

	cur, err := display.ReadFBEnhance(dev)
	if err != nil {
		log("%v", err)
		return
	}
	next := f(cur)
	if err := display.WriteFBEnhance(dev, next); err != nil {
		log("%v", err)
		return
	}
	after, err := display.ReadFBEnhance(dev)
	if err != nil {
		log("%v", err)
		return
	}
	log("== %s enhance changed\n  before: %s\n  wrote:  %s\n  after:  %s", s.cfg.Layer, cur, next, after)
}

func (s *cardScene) Draw(d *gfx.Drawer) {
	buf := d.DisplayController.Buffer()
	if s.disp != d.DisplayController || len(s.card) != len(buf) {
		s.disp = d.DisplayController
		if err := s.render(d); err != nil {
			s.mgr.Logf("card: %v", err)
			return
		}
		s.card = append(s.card[:0], d.DisplayController.Buffer()...)
		return
	}
	copy(buf, s.card)
}

// render draws the card on the display's frame.
func (s *cardScene) render(d *gfx.Drawer) error {
	disp := d.DisplayController
	w, h := disp.Width(), disp.Height()
	disp.Clear(0)

	third := w / 3
	for y := range h / 2 {
		for x := range w {
			on := false
			switch {
			case x < third:
				on = x%2 == 0
			case x < 2*third:
				on = y%2 == 0
			default:
				on = (x+y)%2 == 0
			}
			if on {
				disp.SetPixel(x, y, white)
			}
		}
	}

	// A 1-pixel border: scaling or cropping shows at the edges first.
	disp.HLine(0, w-1, 0, red)
	disp.HLine(0, w-1, h-1, red)
	for y := range h {
		disp.SetPixel(0, y, red)
		disp.SetPixel(w-1, y, red)
	}

	y := h/2 + 8
	for _, size := range []float64{12, 16, 24} {
		font, err := d.LoadFont(s.fontPath, size)
		if err != nil {
			return err
		}
		ascent, descent := font.GetMetrics()
		d.Text.DrawText(font, fmt.Sprintf("%.0fpx: The quick brown fox 0123456", size), 8, y+ascent, white)
		y += ascent + descent + 6
	}

	font, err := d.LoadFont(s.fontPath, 12)
	if err != nil {
		return err
	}
	_, descent := font.GetMetrics()
	status := fmt.Sprintf("%s native=%v  A:layer B:native X/L1/R1:enhance Y:check", s.cfg.Layer, !s.cfg.KeepFBMode)
	d.Text.DrawText(font, status, 8, h-12-descent, grey)
	return nil
}

// loadConf applies "key=value" lines as the default of the flag of that name
// in fs.
func loadConf(fs *flag.FlagSet, path string) (applied, problems []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			problems = append(problems, fmt.Sprintf("%s:%d: expected key=value", path, n))
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if err := fs.Set(k, v); err != nil {
			problems = append(problems, fmt.Sprintf("%s:%d: %v", path, n, err))
			continue
		}
		applied = append(applied, k+"="+v)
	}
	return applied, problems
}

func exeDir() string {
	if p, err := os.Executable(); err == nil {
		return filepath.Dir(p)
	}
	return "."
}

func main() {
	backendName := flag.String("backend", "fb", "auto, fb or drive")
	layerName := flag.String("layer", "fb0", "framebuffer the fb backend draws on: fb0 or fb1")
	rotationName := flag.String("rotation", "none", "none (from the device tree), c0, c90, c180 or c270")
	keepFBMode := flag.Bool("keepfbmode", false, "do not switch fb0 to the panel's native size")
	keepEnhance := flag.Bool("keepenhance", false, "leave the layer's enhancement as found")
	sharpness := flag.Int("sharpness", -1, "layer sharpness 0..10 (5 is neutral) while running; -1 uses the default")
	dtbPath := flag.String("dtb", "", "device tree file (default $GOFROGGY_DTB, then /mnt/sdcard/cubegm/dtb.bin)")
	fontPath := flag.String("font", "", "TTF/OTF font for the text lines (default: built-in)")
	outDir := flag.String("out", exeDir(), "folder for pixeltest.txt and the screenshots")

	confPath := filepath.Join(exeDir(), "pixeltest.conf")
	applied, problems := loadConf(flag.CommandLine, confPath)
	flag.Parse()

	fail := func(what string, err error) {
		fmt.Fprintf(os.Stderr, "pixeltest: %s: %v\n", what, err)
		os.Exit(2)
	}
	backend, err := display.ParseBackend(*backendName)
	if err != nil {
		fail("backend", err)
	}
	layer, err := display.ParseLayer(*layerName)
	if err != nil {
		fail("layer", err)
	}
	rotation, err := display.ParseRotation(*rotationName)
	if err != nil {
		fail("rotation", err)
	}

	cfg := display.Config{
		Backend: backend, Layer: layer, Rotation: rotation, DTBPath: *dtbPath,
		KeepFBMode: *keepFBMode, KeepEnhance: *keepEnhance,
	}
	if *sharpness >= 0 {
		cfg.Enhance = new(display.FBEnhance)
		*cfg.Enhance = display.NeutralFBEnhance().WithSharpness(*sharpness)
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fail("out", err)
	}
	opts := scene.Options{Display: cfg, LogPath: filepath.Join(*outDir, "pixeltest.txt")}

	first := &cardScene{cfg: cfg, fontPath: *fontPath, outDir: *outDir}
	if len(applied) > 0 {
		fmt.Fprintf(os.Stderr, "settings from %s: %s\n", confPath, strings.Join(applied, " "))
	}
	for _, p := range problems {
		fmt.Fprintf(os.Stderr, "settings problem: %s\n", p)
	}
	if err := scene.Run(opts, first); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
