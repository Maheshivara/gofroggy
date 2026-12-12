package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

const (
	white = 0xFFFF
	black = 0x0000
	red   = 0xF800
	grey  = 0x8410
)

var report *os.File

// say prints a line and appends it to the report right away.
func say(format string, a ...any) {
	if report != nil {
		line := fmt.Sprintf(format, a...)
		_, _ = report.WriteString(line + "\n")
		_ = report.Sync()
	}
}

// exeDir returns the folder containing the executable.
func exeDir() string {
	if p, err := os.Executable(); err == nil {
		return filepath.Dir(p)
	}
	return "."
}

// loadConf applies key=value lines as flag defaults.
func loadConf(path string) (applied []string, problems []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()

	sc := bufio.NewScanner(f)

	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		k, v, ok := strings.Cut(line, "=")
		if !ok {
			problems = append(problems,
				fmt.Sprintf("%s:%d: expected key=value", path, n))
			continue
		}

		k, v = strings.TrimSpace(k), strings.TrimSpace(v)

		if err := flag.Set(k, v); err != nil {
			problems = append(problems,
				fmt.Sprintf("%s:%d: %v", path, n, err))
			continue
		}

		applied = append(applied, k+"="+v)
	}

	if err := sc.Err(); err != nil {
		problems = append(problems, fmt.Sprintf("%s: %v", path, err))
	}

	return applied, problems
}

// readFBLineLength reads fb_fix_screeninfo using FBIOGET_FSCREENINFO.
func readFBLineLength(dev string) (uint32, error) {
	f, err := os.OpenFile(dev, os.O_RDONLY, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	// Linux fb_fix_screeninfo layout:
	//
	// id[16]          offset 0
	// smem_start      offset 16
	// smem_len        offset 24
	// type            offset 28
	// type_aux        offset 32
	// visual          offset 36
	// xpanstep        offset 40
	// ypanstep        offset 41
	// ywrapstep       offset 42
	// padding         offset 43
	// line_length     offset 44
	//
	// FBIOGET_FSCREENINFO = _IOR('F', 0x02, struct fb_fix_screeninfo)

	var info [256]byte

	const fbioGetFScreenInfo = uintptr(0x4602)

	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		f.Fd(),
		fbioGetFScreenInfo,
		uintptr(unsafe.Pointer(&info[0])),
	)

	if errno != 0 {
		return 0, errno
	}

	return binary.NativeEndian.Uint32(info[44:48]), nil
}

// captureFBInfo captures fbset output and line_length for both framebuffers.
func captureFBInfo() {
	for _, dev := range []string{
		"/dev/fb0",
		"/dev/fb1",
	} {
		say("")
		say("========================================")
		say("FRAMEBUFFER DIAGNOSTICS: %s", dev)
		say("========================================")

		// Capture fbset -i.
		say("-- fbset -fb %s -i", dev)

		cmd := exec.Command("fbset", "-fb", dev, "-i")
		out, err := cmd.CombinedOutput()

		if err != nil {
			say("fbset error: %v", err)
		}

		if len(out) > 0 {
			for _, line := range strings.Split(
				strings.TrimRight(string(out), "\n"),
				"\n",
			) {
				say("  %s", line)
			}
		}

		// Capture FBIOGET_FSCREENINFO.line_length.
		say("-- FBIOGET_FSCREENINFO")

		lineLength, err := readFBLineLength(dev)
		if err != nil {
			say("%s line_length error: %v", dev, err)
		} else {
			say("%s line_length: %d bytes", dev, lineLength)
		}
	}

	say("========================================")
	say("END FRAMEBUFFER DIAGNOSTICS")
	say("========================================")
}

// main runs the pixel test.
func main() {
	backendName := flag.String(
		"backend", "fb", "auto, bridge, direct, fb or ge")

	layerName := flag.String(
		"layer", "fb0", "framebuffer the fb backend draws on: fb0 or fb1")

	rotationName := flag.String(
		"rotation", "none", "none (from the device tree), c0, c90, c180 or c270")

	dtbPath := flag.String(
		"dtb", "", "device tree file")

	fontPath := flag.String(
		"font", "", "TTF/OTF font for the text lines")

	outDir := flag.String(
		"out", exeDir(), "folder for pixeltest.txt and screenshots")

	seconds := flag.Int(
		"seconds", 60, "how long to keep the card up when buttons cannot be read")

	confPath := filepath.Join(exeDir(), "pixeltest.conf")

	applied, problems := loadConf(confPath)

	flag.Parse()

	if err := os.MkdirAll(*outDir, 0o755); err == nil {
		report, _ = os.Create(filepath.Join(*outDir, "pixeltest.txt"))
	}

	if report != nil {
		defer report.Close()
	}

	if len(applied) > 0 {
		say("settings from %s: %s",
			confPath, strings.Join(applied, " "))
	}

	for _, p := range problems {
		say("settings problem: %s", p)
	}

	backend, err := display.ParseBackend(*backendName)
	if err != nil {
		say("backend: %v", err)
		os.Exit(2)
	}

	layer, err := display.ParseLayer(*layerName)
	if err != nil {
		say("layer: %v", err)
		os.Exit(2)
	}

	rotation, err := display.ParseRotation(*rotationName)
	if err != nil {
		say("rotation: %v", err)
		os.Exit(2)
	}

	say("== before the display is opened")

	for _, dev := range []string{
		"/dev/fb0",
		"/dev/fb1",
	} {
		if m, err := display.ReadFBModeOf(dev); err != nil {
			say("%s: %v", filepath.Base(dev), err)
		} else {
			say("%s: %s", filepath.Base(dev), m)
		}
	}

	cfg := display.Config{
		Backend:  backend,
		Layer:    layer,
		Rotation: rotation,
		DTBPath:  *dtbPath,
	}

	disp, err := start(cfg, *fontPath, *outDir)
	if err != nil {
		say("%v", err)
		os.Exit(1)
	}

	defer func() {
		disp.Close()
	}()

	say("== buttons: A switch layer, Y re-check, SELECT+START exit")

	in, err := input.NewInputController(nil)
	if err != nil {
		say("buttons unavailable (%v); exiting in %d s", err, *seconds)
		time.Sleep(time.Duration(*seconds) * time.Second)
		return
	}

	defer in.Close()

	for {
		in.Update()

		switch {
		case in.IsPressed(mapping.SELECT) &&
			in.IsPressed(mapping.START):

			say("exit")
			return

		case in.IsJustPressed(mapping.A):

			next := cfg
			next.Layer = otherLayer(cfg.Layer)

			disp.Close()

			d, err := start(next, *fontPath, *outDir)

			if err != nil {
				say("switch to %s failed: %v", next.Layer, err)

				if d, err = start(cfg, *fontPath, *outDir); err != nil {
					say("cannot go back to %s: %v", cfg.Layer, err)
					os.Exit(1)
				}
			} else {
				cfg = next
			}

			disp = d

		case in.IsJustPressed(mapping.Y):

			checkMemory(disp, *outDir)
		}

		time.Sleep(time.Second / 30)
	}
}

// otherLayer returns the layer that is not l.
func otherLayer(l display.Layer) display.Layer {
	if l == display.LayerFB0 {
		return display.LayerFB1
	}
	return display.LayerFB0
}

// start opens the display on cfg.Layer and shows the test card.
func start(
	cfg display.Config,
	fontPath string,
	outDir string,
) (display.DisplayController, error) {

	say("== layer %s", cfg.Layer)

	disp, err := display.NewDisplayController(cfg)
	if err != nil {
		return nil, fmt.Errorf("NewDisplayController: %w", err)
	}

	board := disp.Board()

	if board == nil {
		say("device tree: none found (put the path in pixeltest.conf as dtb=...)")
	} else {
		say("%s", board.Describe())
	}

	lw, lh := disp.LogicalSize()

	say(
		"backend=%s render=%dx%d logical=%dx%d",
		disp.Stats().Backend,
		disp.Width(),
		disp.Height(),
		lw,
		lh,
	)

	if di, ok := disp.(interface{ DebugInfo() string }); ok {
		say("%s", di.DebugInfo())
	}

	drawCard(disp, fontPath, cfg.Layer)

	if err := disp.Update(); err != nil {
		disp.Close()
		return nil, fmt.Errorf("Update: %w", err)
	}

	time.Sleep(500 * time.Millisecond)

	// Capture both framebuffer configurations while the test card is visible.
	captureFBInfo()

	// Report framebuffer modes and assessments.
	for _, dev := range []string{
		"/dev/fb0",
		"/dev/fb1",
	} {
		m, err := display.ReadFBModeOf(dev)
		if err != nil {
			say("%s: %v", filepath.Base(dev), err)
			continue
		}

		say("%s: %s", filepath.Base(dev), m)

		if dev == "/dev/"+cfg.Layer.String() {
			for _, note := range m.Assess(board) {
				say("  - %s", note)
			}
		}
	}

	checkMemory(disp, outDir)

	return disp, nil
}

// checkMemory saves a screenshot and compares framebuffer memory when possible.
func checkMemory(
	disp display.DisplayController,
	outDir string,
) {
	say("== memory against screenshot")

	if err := disp.SaveScreenshot(outDir); err != nil {
		say("screenshot: %v", err)
	} else {
		say(
			"screenshot saved in %s (the frame as drawn: render %dx%d)",
			outDir,
			disp.Width(),
			disp.Height(),
		)
	}

	v, ok := disp.(interface {
		VerifyScanout() (display.ScanoutReport, error)
	})

	if !ok {
		say(
			"only the fb backend can read its framebuffer back (backend=fb); %s keeps its pixels inside the driver",
			disp.Stats().Backend,
		)
		return
	}

	rep, err := v.VerifyScanout()

	switch {
	case err != nil:
		say("verify: %v", err)

	case rep.OK():
		say("MATCH: %s", rep)
		say("The framebuffer is pixel perfect. If the panel still looks soft, the display engine resamples after this point.")

	default:
		say("DIFFERENT: %s", rep)
		say("The framebuffer itself does not hold the drawn frame: the softness starts in this program or the kernel, not the panel.")
	}
}

// drawCard paints the test card in render pixels.
func drawCard(
	disp display.DisplayController,
	fontPath string,
	layer display.Layer,
) {
	w, h := disp.Width(), disp.Height()

	disp.Clear(black)

	patternH := h / 2
	third := w / 3

	for y := 0; y < patternH; y++ {
		for x := 0; x < w; x++ {
			var on bool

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

	// One-pixel red border.
	disp.HLine(0, w-1, 0, red)
	disp.HLine(0, w-1, h-1, red)

	for y := 0; y < h; y++ {
		disp.SetPixel(0, y, red)
		disp.SetPixel(w-1, y, red)
	}

	drawer := gfx.NewDrawer(disp)

	_, sy := disp.Scale()

	y := patternH + 8

	for _, size := range []float64{12, 16, 24} {
		font, _ := text.LoadFont(fontPath, size)
		font.SetScale(sy)

		ascent, descent := font.GetMetrics()

		drawer.Text.DrawText(
			font,
			fmt.Sprintf("%.0fpx: The quick brown fox 0123456", size),
			8,
			y+ascent,
			white,
		)

		y += ascent + descent + 6
	}

	font, _ := text.LoadFont(fontPath, 12)
	font.SetScale(sy)

	_, descent := font.GetMetrics()

	drawer.Text.DrawText(
		font,
		fmt.Sprintf(
			"layer %s   A: switch  Y: re-check  SELECT+START: exit",
			layer,
		),
		8,
		h-12-descent,
		grey,
	)
}
