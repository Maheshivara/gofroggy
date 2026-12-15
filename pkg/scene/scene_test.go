package scene

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	displaytest "github.com/Maheshivara/gofroggy/pkg/hardware/display/displaytest"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

// fakeDisplay is an in-memory display that remembers the configuration it was
// opened with.
type fakeDisplay struct {
	*displaytest.Display
	cfg    display.Config
	clears []uint16
}

func newFakeDisplay(cfg display.Config) *fakeDisplay {
	return &fakeDisplay{Display: displaytest.New(8, 4), cfg: cfg}
}

func (f *fakeDisplay) Clear(c uint16) { f.clears = append(f.clears, c) }

// fakeButtons is a scripted button source.
type fakeButtons struct{ held map[mapping.InputButton]bool }

func (fakeButtons) Update()                                {}
func (b fakeButtons) IsPressed(x mapping.InputButton) bool { return b.held[x] }

// recorder is a scene that notes what happens to it.
type recorder struct {
	Base
	name    string
	log     *[]string
	initErr error
	updErr  error
	events  []string
}

func (r *recorder) note(what string) { *r.log = append(*r.log, r.name+":"+what) }

func (r *recorder) Init(*SceneManager) error { r.note("init"); return r.initErr }
func (r *recorder) Update(float64, *input.InputController) error {
	r.note("update")
	return r.updErr
}
func (r *recorder) Draw(*gfx.Drawer) { r.note("draw") }
func (r *recorder) HandleInput(b mapping.InputButton, p bool) bool {
	r.events = append(r.events, b.String()+map[bool]string{true: "+", false: "-"}[p])
	return true
}
func (r *recorder) Pause()   { r.note("pause") }
func (r *recorder) Resume()  { r.note("resume") }
func (r *recorder) Destroy() { r.note("destroy") }

func newTestManager() *SceneManager {
	return NewSceneManager(gfx.NewDrawer(newFakeDisplay(display.Config{})))
}

func TestStackLifecycle(t *testing.T) {
	var log []string
	a, b := &recorder{name: "a", log: &log}, &recorder{name: "b", log: &log}
	m := newTestManager()

	if err := m.Push(a); err != nil {
		t.Fatal(err)
	}
	if err := m.Push(b); err != nil {
		t.Fatal(err)
	}
	m.Draw(m.Drawer())
	if err := m.Update(0.1, nil); err != nil {
		t.Fatal(err)
	}
	m.HandleInput(mapping.A, true)
	if got := m.Pop(); got != Scene(b) {
		t.Fatalf("popped %v", got)
	}
	if m.Pop() != Scene(a) || m.Pop() != nil || m.Len() != 0 {
		t.Fatal("stack must empty out")
	}

	want := "a:init a:pause b:init a:draw b:draw b:update a:resume b:destroy a:destroy"
	if got := strings.Join(log, " "); got != want {
		t.Errorf("order\n got %s\nwant %s", got, want)
	}
	if !slices.Equal(b.events, []string{"A+"}) || len(a.events) != 0 {
		t.Errorf("only the top scene gets events: a=%v b=%v", a.events, b.events)
	}
}

func TestFailedInitLeavesTheStackAsItWas(t *testing.T) {
	var log []string
	a := &recorder{name: "a", log: &log}
	bad := &recorder{name: "bad", log: &log, initErr: errors.New("nope")}
	m := newTestManager()
	if err := m.Push(a); err != nil {
		t.Fatal(err)
	}
	if err := m.Push(bad); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("error = %v", err)
	}
	if m.Len() != 1 || m.top() != Scene(a) {
		t.Fatalf("stack has %d scenes", m.Len())
	}
	if got := strings.Join(log, " "); got != "a:init a:pause bad:init a:resume bad:destroy" {
		t.Errorf("order: %s", got)
	}
}

func TestSwitchReplacesEverything(t *testing.T) {
	var log []string
	m := newTestManager()
	for _, n := range []string{"a", "b"} {
		if err := m.Push(&recorder{name: n, log: &log}); err != nil {
			t.Fatal(err)
		}
	}
	log = nil
	if err := m.Switch(&recorder{name: "c", log: &log}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(log, " "); got != "b:destroy a:destroy c:init" || m.Len() != 1 {
		t.Errorf("order: %s (len %d)", got, m.Len())
	}
}

func TestEmptyManagerIsSafe(t *testing.T) {
	m := newTestManager()
	if m.Pop() != nil || m.Update(0, nil) != nil || m.HandleInput(mapping.A, true) {
		t.Error("an empty manager does nothing")
	}
	m.Draw(m.Drawer())
	if err := m.Reconfigure(func(*display.Config) {}); !errors.Is(err, ErrNoReconfigure) {
		t.Errorf("Reconfigure = %v", err)
	}
}

// testApp builds an app over fakes.
func testApp(t *testing.T, opts Options, first Scene) (*app, *fakeDisplay, *[]*fakeDisplay) {
	t.Helper()
	var opened []*fakeDisplay
	a := &app{opts: opts, cfg: opts.Display}
	a.log, _ = newLogger("")
	a.open = func(c display.Config) (display.DisplayController, error) {
		d := newFakeDisplay(c)
		opened = append(opened, d)
		return d, nil
	}
	d, _ := a.open(a.cfg)
	a.setDisplay(d)
	a.mgr = newManager(a)
	if err := a.mgr.Push(first); err != nil {
		t.Fatal(err)
	}
	return a, d.(*fakeDisplay), &opened
}

func TestFrameDispatchesButtonEdges(t *testing.T) {
	var log []string
	r := &recorder{name: "r", log: &log}
	a, d, _ := testApp(t, Options{Background: 0x1234}, r)

	b := fakeButtons{held: map[mapping.InputButton]bool{}}
	b.held[mapping.A] = true
	for range 3 { // held: one event only
		if done, err := a.frame(b, 0.016); done || err != nil {
			t.Fatalf("done=%v err=%v", done, err)
		}
	}
	b.held[mapping.A] = false
	if _, err := a.frame(b, 0.016); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(r.events, []string{"A+", "A-"}) {
		t.Errorf("events = %v", r.events)
	}
	if d.Updates != 4 || len(d.clears) != 4 || d.clears[0] != 0x1234 {
		t.Errorf("updates=%d clears=%v", d.Updates, d.clears)
	}
}

func TestQuitChord(t *testing.T) {
	var log []string
	a, d, _ := testApp(t, Options{}, &recorder{name: "r", log: &log})

	b := fakeButtons{held: map[mapping.InputButton]bool{mapping.SELECT: true}}
	if done, _ := a.frame(b, 0.01); done {
		t.Fatal("SELECT alone must not quit")
	}
	b.held[mapping.START] = true
	if done, err := a.frame(b, 0.01); !done || err != nil {
		t.Fatalf("done=%v err=%v", done, err)
	}
	if d.Updates != 1 {
		t.Errorf("the quit frame must not be shown, updates=%d", d.Updates)
	}

	custom, _, _ := testApp(t, Options{Quit: []mapping.InputButton{mapping.B}}, &recorder{name: "r", log: &log})
	if done, _ := custom.frame(fakeButtons{held: map[mapping.InputButton]bool{mapping.B: true}}, 0.01); !done {
		t.Error("custom quit button ignored")
	}
}

func TestScreenshotChordFiresOncePerPress(t *testing.T) {
	var log []string
	opts := Options{Screenshot: Screenshot{Dir: "/shots", Buttons: []mapping.InputButton{mapping.L1, mapping.R1}}}
	a, d, _ := testApp(t, opts, &recorder{name: "r", log: &log})
	b := fakeButtons{held: map[mapping.InputButton]bool{mapping.L1: true, mapping.R1: true}}
	for range 3 {
		if _, err := a.frame(b, 0.01); err != nil {
			t.Fatal(err)
		}
	}
	b.held[mapping.R1] = false
	_, _ = a.frame(b, 0.01)
	b.held[mapping.R1] = true
	_, _ = a.frame(b, 0.01)
	if d.Screenshots != 2 {
		t.Errorf("screenshots = %d, want 2", d.Screenshots)
	}
}

// The combination belongs to the application: any buttons work, and without
// buttons or a directory no button takes a screenshot.
func TestScreenshotButtonsAreConfigurable(t *testing.T) {
	var log []string
	custom := Options{Screenshot: Screenshot{Dir: "/shots", Buttons: []mapping.InputButton{mapping.X}}}
	a, d, _ := testApp(t, custom, &recorder{name: "r", log: &log})
	_, _ = a.frame(fakeButtons{held: map[mapping.InputButton]bool{mapping.L1: true, mapping.R1: true}}, 0.01)
	if d.Screenshots != 0 {
		t.Error("L1+R1 must do nothing when the application chose X")
	}
	_, _ = a.frame(fakeButtons{held: map[mapping.InputButton]bool{mapping.X: true}}, 0.01)
	if d.Screenshots != 1 {
		t.Errorf("screenshots = %d, want 1", d.Screenshots)
	}

	for name, opts := range map[string]Options{
		"disabled":       {},
		"directory only": {Screenshot: Screenshot{Dir: "/shots"}},
	} {
		off, od, _ := testApp(t, opts, &recorder{name: "r", log: &log})
		_, _ = off.frame(fakeButtons{held: map[mapping.InputButton]bool{mapping.L1: true, mapping.R1: true, mapping.X: true}}, 0.01)
		if od.Screenshots != 0 {
			t.Errorf("%s: a button took a screenshot", name)
		}
	}
}

func TestScreenshotOnDemand(t *testing.T) {
	var log []string
	a, d, _ := testApp(t, Options{Screenshot: Screenshot{Dir: "/shots"}}, &recorder{name: "r", log: &log})
	if err := a.mgr.Screenshot(); err != nil || d.Screenshots != 1 {
		t.Errorf("Screenshot = %v, taken %d", err, d.Screenshots)
	}

	none, _, _ := testApp(t, Options{}, &recorder{name: "r", log: &log})
	if err := none.mgr.Screenshot(); !errors.Is(err, ErrNoScreenshot) {
		t.Errorf("without a directory: %v", err)
	}
	if err := newTestManager().Screenshot(); !errors.Is(err, ErrNoScreenshot) {
		t.Errorf("a manager outside Run: %v", err)
	}
}

func TestOptionsValidate(t *testing.T) {
	bad := Options{Screenshot: Screenshot{Buttons: []mapping.InputButton{mapping.L1}}}
	if bad.validate() == nil {
		t.Error("buttons without a directory must be refused")
	}
	if err := Run(bad, Base{}); err == nil {
		t.Error("Run must refuse invalid options before opening anything")
	}
	for _, ok := range []Options{{}, {Screenshot: Screenshot{Dir: "/x"}}, {Screenshot: Screenshot{Dir: "/x", Buttons: []mapping.InputButton{mapping.A}}}} {
		if err := ok.validate(); err != nil {
			t.Errorf("%+v: %v", ok, err)
		}
	}
}

func TestFrameEndsWhenScenesEndOrFail(t *testing.T) {
	var log []string
	r := &recorder{name: "r", log: &log}
	a, _, _ := testApp(t, Options{}, r)
	a.mgr.Pop()
	if done, err := a.frame(fakeButtons{}, 0.01); !done || err != nil {
		t.Errorf("an empty stack ends the app: done=%v err=%v", done, err)
	}

	boom := errors.New("boom")
	f := &recorder{name: "f", log: &log, updErr: boom}
	a, _, _ = testApp(t, Options{}, f)
	if done, err := a.frame(fakeButtons{}, 0.01); !done || !errors.Is(err, boom) {
		t.Errorf("a scene error ends the app: done=%v err=%v", done, err)
	}
}

func TestReconfigureSwapsTheDisplay(t *testing.T) {
	var log []string
	a, first, opened := testApp(t, Options{Display: display.Config{Layer: display.LayerFB0}}, &recorder{name: "r", log: &log})
	before := a.mgr.Drawer()

	err := a.mgr.Reconfigure(func(c *display.Config) { c.Layer = display.LayerFB1 })
	if err != nil {
		t.Fatal(err)
	}
	if !first.Closed || len(*opened) != 2 || (*opened)[1].cfg.Layer != display.LayerFB1 {
		t.Fatalf("closed=%v opened=%d", first.Closed, len(*opened))
	}
	if a.mgr.Drawer() == before || a.cfg.Layer != display.LayerFB1 {
		t.Error("the drawer and config must follow the new display")
	}
}

func TestReconfigureRestoresOnFailure(t *testing.T) {
	var log []string
	a, _, opened := testApp(t, Options{}, &recorder{name: "r", log: &log})
	firstOpen := a.open
	a.open = func(c display.Config) (display.DisplayController, error) {
		if c.Layer == display.LayerFB1 {
			return nil, errors.New("no fb1")
		}
		return firstOpen(c)
	}

	err := a.mgr.Reconfigure(func(c *display.Config) { c.Layer = display.LayerFB1 })
	if err == nil || !strings.Contains(err.Error(), "no fb1") {
		t.Fatalf("error = %v", err)
	}
	if a.cfg.Layer != display.LayerFB0 || len(*opened) != 2 || a.broken != nil {
		t.Errorf("the previous display must be back: cfg=%v opened=%d broken=%v", a.cfg.Layer, len(*opened), a.broken)
	}

	// If even the old configuration fails, the application must stop.
	a.open = func(display.Config) (display.DisplayController, error) { return nil, errors.New("gone") }
	if err := a.mgr.Reconfigure(func(*display.Config) {}); err == nil || a.broken == nil {
		t.Fatal("an unrecoverable display must be reported")
	}
	if done, err := a.frame(fakeButtons{}, 0.01); !done || err == nil {
		t.Errorf("the loop must end: done=%v err=%v", done, err)
	}
}

func TestBaseSceneIsAScene(t *testing.T) {
	var s Scene = Base{}
	m := newTestManager()
	if err := m.Push(s); err != nil {
		t.Fatal(err)
	}
	if s.HandleInput(mapping.A, true) {
		t.Error("Base ignores events")
	}
}

func TestLoggerWritesFile(t *testing.T) {
	path := t.TempDir() + "/app.log"
	l, err := newLogger(path)
	if err != nil {
		t.Fatal(err)
	}
	l.logf("hello %d", 42)
	l.close()
	l.close()
	if _, err := newLogger("/does/not/exist/app.log"); err == nil {
		t.Error("an unwritable log path is an error")
	}
}
