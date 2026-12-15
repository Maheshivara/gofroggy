package scene

import (
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

const (
	defaultFPS = 60

	// maxStep bounds the time passed to Update, so that a stall (a slow
	// screenshot, a suspended process) does not make animations jump.
	maxStep = 100 * time.Millisecond
)

// Options configure Run.
type Options struct {
	// Display configures the screen; the zero value is the best default.
	Display display.Config

	// FPS is the target frame rate; zero means 60.
	FPS int

	// Quit lists the buttons that end the application when held together; nil
	// means SELECT and START.
	Quit []mapping.InputButton

	// Screenshot configures taking screenshots; the zero value disables them.
	Screenshot Screenshot

	// LogPath, when set, also writes Logf lines to this file.
	LogPath string

	// Background is the color the screen is cleared with every frame.
	Background uint16

	// InputMapping remaps the buttons; nil uses the default mapping.
	InputMapping *mapping.InputMapping
}

// Screenshot configures screenshots, which the application opts into.
type Screenshot struct {
	// Dir is where screenshots are saved as numbered PNG files. Empty
	// disables screenshots. SceneManager.Screenshot saves there on demand.
	Dir string

	// Buttons, when held together, save a screenshot once per press. Empty
	// means no button shortcut, so a scene can bind the call to any event. It
	// is an error to set Buttons without Dir.
	Buttons []mapping.InputButton
}

func (o Options) validate() error {
	if len(o.Screenshot.Buttons) > 0 && o.Screenshot.Dir == "" {
		return errors.New("screenshot buttons are set but there is no screenshot directory")
	}
	return nil
}

// buttons reads the button state; *input.InputController implements it.
type buttons interface {
	Update()
	IsPressed(mapping.InputButton) bool
}

// app is a running application: a display, a button source and a manager.
type app struct {
	opts Options
	cfg  display.Config
	open func(display.Config) (display.DisplayController, error)
	log  *logger

	disp   display.DisplayController
	draw   *gfx.Drawer
	mgr    *SceneManager
	ctl    *input.InputController
	down   [mapping.ButtonCount]bool
	shot   bool
	broken error // the display could not be restored after a failed Reconfigure
}

// Run opens the display and the buttons, pushes first and runs the scenes
// until the last one is popped, the quit buttons are held, or a scene fails.
// Panics in scenes are turned into errors, so that the display is restored.
func Run(opts Options, first Scene) (err error) {
	log, logErr := newLogger(opts.LogPath)
	defer log.close()
	if logErr != nil {
		log.logf("%v", logErr)
	}

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
			log.logf("%v", err)
		}
	}()

	if err := opts.validate(); err != nil {
		return err
	}
	a := &app{opts: opts, cfg: opts.Display, open: display.NewDisplayController, log: log}
	if err := a.start(first); err != nil {
		log.logf("start: %v", err)
		return err
	}
	defer a.stop()

	if err := a.loop(); err != nil {
		log.logf("run: %v", err)
		return err
	}
	return nil
}

func (a *app) start(first Scene) error {
	d, err := a.open(a.cfg)
	if err != nil {
		return fmt.Errorf("open display: %w", err)
	}
	a.setDisplay(d)

	if a.ctl, err = input.NewInputController(a.opts.InputMapping); err != nil {
		a.disp.Close()
		return fmt.Errorf("open buttons: %w", err)
	}

	a.mgr = newManager(a)
	if err := a.mgr.Push(first); err != nil {
		_ = a.ctl.Close()
		a.disp.Close()
		return err
	}
	return nil
}

func (a *app) stop() {
	for a.mgr.Len() > 0 {
		a.mgr.Pop()
	}
	if a.ctl != nil {
		_ = a.ctl.Close()
	}
	if a.disp != nil {
		a.disp.Close()
	}
}

func (a *app) setDisplay(d display.DisplayController) {
	a.disp = d
	a.draw = gfx.NewDrawer(d)
}

// loop runs frames at the target rate until one reports that the application
// is done.
func (a *app) loop() error {
	fps := a.opts.FPS
	if fps <= 0 {
		fps = defaultFPS
	}
	tick := time.NewTicker(time.Second / time.Duration(fps))
	defer tick.Stop()

	last := time.Now()
	for range tick.C {
		now := time.Now()
		dt := min(now.Sub(last), maxStep)
		last = now

		done, err := a.frame(a.ctl, dt.Seconds())
		if err != nil || done {
			return err
		}
	}
	return nil
}

func (a *app) quitButtons() []mapping.InputButton {
	if a.opts.Quit != nil {
		return a.opts.Quit
	}
	return []mapping.InputButton{mapping.SELECT, mapping.START}
}

// frame runs one iteration: read the buttons, handle the quit and screenshot
// chords, dispatch button events, update, draw and show. It reports done when
// the application should end.
func (a *app) frame(src buttons, dt float64) (done bool, err error) {
	src.Update()

	if a.chord(src, a.quitButtons()...) {
		return true, nil
	}
	a.screenshotChord(src)

	for _, b := range mapping.Buttons() {
		if p := src.IsPressed(b); p != a.down[b] {
			a.down[b] = p
			a.mgr.HandleInput(b, p)
		}
	}

	if err := a.mgr.Update(dt, a.ctl); err != nil {
		return true, err
	}
	if a.broken != nil {
		return true, a.broken
	}
	if a.mgr.Len() == 0 {
		return true, nil
	}

	a.disp.Clear(a.opts.Background)
	a.mgr.Draw(a.draw)
	if err := a.disp.Update(); err != nil {
		return true, fmt.Errorf("show frame: %w", err)
	}
	return false, nil
}

func (a *app) chord(src buttons, bs ...mapping.InputButton) bool {
	for _, b := range bs {
		if !src.IsPressed(b) {
			return false
		}
	}
	return len(bs) > 0
}

// screenshotChord saves a screenshot once per press of the configured buttons.
func (a *app) screenshotChord(src buttons) {
	pressed := a.chord(src, a.opts.Screenshot.Buttons...)
	if pressed && !a.shot {
		_ = a.screenshot()
	}
	a.shot = pressed
}

// screenshot saves a screenshot in the background.
func (a *app) screenshot() error {
	if a.opts.Screenshot.Dir == "" {
		return ErrNoScreenshot
	}
	a.disp.SaveScreenshotAsync(a.opts.Screenshot.Dir)
	return nil
}

func (a *app) drawer() *gfx.Drawer { return a.draw }

func (a *app) logf(format string, args ...any) { a.log.logf(format, args...) }

// reconfigure reopens the display with a changed configuration, going back to
// the previous one if that fails.
func (a *app) reconfigure(update func(*display.Config)) error {
	next := a.cfg
	update(&next)

	a.disp.Close()
	d, err := a.open(next)
	if err == nil {
		a.cfg = next
		a.setDisplay(d)
		return nil
	}

	old, restoreErr := a.open(a.cfg)
	if restoreErr != nil {
		a.broken = fmt.Errorf("reopen display: %w", errors.Join(err, restoreErr))
		return a.broken
	}
	a.setDisplay(old)
	return fmt.Errorf("reconfigure display: %w", err)
}
