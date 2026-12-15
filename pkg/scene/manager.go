package scene

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

// ErrNoReconfigure is returned by Reconfigure on a manager that Run does not
// own.
var ErrNoReconfigure = errors.New("this scene manager cannot change the display configuration")

// ErrNoScreenshot is returned by Screenshot when no screenshot directory is
// configured.
var ErrNoScreenshot = errors.New("no screenshot directory is configured")

// host is what the manager needs from whatever runs it.
type host interface {
	drawer() *gfx.Drawer
	logf(format string, args ...any)
	reconfigure(update func(*display.Config)) error
	screenshot() error
}

// SceneManager runs a stack of scenes; the top one is the active scene.
type SceneManager struct {
	mu    sync.RWMutex
	stack []Scene
	host  host
}

// NewSceneManager returns an empty manager that draws with d. Use Run instead
// to get a complete application loop.
func NewSceneManager(d *gfx.Drawer) *SceneManager {
	return newManager(&plainHost{d: d})
}

func newManager(h host) *SceneManager {
	return &SceneManager{stack: make([]Scene, 0, 4), host: h}
}

// plainHost serves a manager created outside Run.
type plainHost struct{ d *gfx.Drawer }

func (h *plainHost) drawer() *gfx.Drawer { return h.d }

func (h *plainHost) logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}

func (h *plainHost) reconfigure(func(*display.Config)) error { return ErrNoReconfigure }

func (h *plainHost) screenshot() error { return ErrNoScreenshot }

// Drawer returns the drawing helpers of the current display. Scenes should ask
// for it again instead of keeping it, since Reconfigure replaces it.
func (sm *SceneManager) Drawer() *gfx.Drawer { return sm.host.drawer() }

// Logf writes a line to the application log.
func (sm *SceneManager) Logf(format string, args ...any) { sm.host.logf(format, args...) }

// Reconfigure changes the display configuration while running: it applies
// update to a copy of the current Config, closes the display and opens it
// again. If the new configuration fails, the previous one is restored and the
// error returned. Call it from Update or HandleInput, not from Draw.
func (sm *SceneManager) Reconfigure(update func(*display.Config)) error {
	return sm.host.reconfigure(update)
}

// Screenshot saves the current frame in the background, in the directory of
// Options.Screenshot. Bind it to whatever event suits the application; the
// Buttons option does it for a button combination. It returns ErrNoScreenshot
// when no directory is configured.
func (sm *SceneManager) Screenshot() error { return sm.host.screenshot() }

// Len returns the number of scenes on the stack.
func (sm *SceneManager) Len() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.stack)
}

// Push pauses the current scene and puts s on top. If s.Init fails, s is
// destroyed and removed, and the error is returned.
func (sm *SceneManager) Push(s Scene) error {
	sm.mu.Lock()
	if n := len(sm.stack); n > 0 {
		sm.stack[n-1].Pause()
	}
	sm.stack = append(sm.stack, s)
	sm.mu.Unlock()

	if err := s.Init(sm); err != nil {
		sm.remove(s)
		return fmt.Errorf("initialize scene: %w", err)
	}
	return nil
}

// remove takes s off the stack wherever it is, destroys it and resumes the
// scene that becomes the top one.
func (sm *SceneManager) remove(s Scene) {
	sm.mu.Lock()
	for i := len(sm.stack) - 1; i >= 0; i-- {
		if sm.stack[i] != s {
			continue
		}
		wasTop := i == len(sm.stack)-1
		sm.stack = append(sm.stack[:i], sm.stack[i+1:]...)
		if wasTop && len(sm.stack) > 0 {
			sm.stack[len(sm.stack)-1].Resume()
		}
		break
	}
	sm.mu.Unlock()
	s.Destroy()
}

// Pop removes and destroys the top scene, resumes the one below and returns
// the removed scene (nil if the stack was empty).
func (sm *SceneManager) Pop() Scene {
	sm.mu.RLock()
	n := len(sm.stack)
	var top Scene
	if n > 0 {
		top = sm.stack[n-1]
	}
	sm.mu.RUnlock()

	if top != nil {
		sm.remove(top)
	}
	return top
}

// Switch destroys all scenes, top first, and pushes s as the only scene.
func (sm *SceneManager) Switch(s Scene) error {
	sm.mu.Lock()
	old := sm.stack
	sm.stack = make([]Scene, 0, 4)
	sm.mu.Unlock()

	for i := len(old) - 1; i >= 0; i-- {
		old[i].Destroy()
	}
	return sm.Push(s)
}

// top returns the active scene, or nil.
func (sm *SceneManager) top() Scene {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if n := len(sm.stack); n > 0 {
		return sm.stack[n-1]
	}
	return nil
}

// Update updates the top scene only and returns its error.
func (sm *SceneManager) Update(dt float64, in *input.InputController) error {
	if s := sm.top(); s != nil {
		return s.Update(dt, in)
	}
	return nil
}

// Draw draws all scenes, bottom first, so upper scenes cover lower ones.
func (sm *SceneManager) Draw(d *gfx.Drawer) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	for _, s := range sm.stack {
		s.Draw(d)
	}
}

// HandleInput passes a button event to the top scene and reports whether it
// was used.
func (sm *SceneManager) HandleInput(btn mapping.InputButton, pressed bool) bool {
	if s := sm.top(); s != nil {
		return s.HandleInput(btn, pressed)
	}
	return false
}
