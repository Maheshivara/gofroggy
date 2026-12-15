// Package scene_test drives scenes on an in-memory display, to test them
// without the device.
package scene_test

import (
	"slices"
	"testing"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	displaytest "github.com/Maheshivara/gofroggy/pkg/hardware/display/displaytest"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

// Harness runs scenes frame by frame.
type Harness struct {
	t       *testing.T
	Display *displaytest.Display
	Manager *scene.SceneManager
}

// New returns a harness with a black w x h display.
func New(t *testing.T, w, h int) *Harness {
	t.Helper()
	d := displaytest.New(w, h)
	return &Harness{t: t, Display: d, Manager: scene.NewSceneManager(gfx.NewDrawer(d))}
}

// Push pushes a scene and fails the test if its Init fails.
func (h *Harness) Push(s scene.Scene) {
	h.t.Helper()
	if err := h.Manager.Push(s); err != nil {
		h.t.Fatalf("push: %v", err)
	}
}

// Frame runs one frame of dt seconds as scene.Run does: update, clear, draw,
// show. It fails the test if the update fails.
func (h *Harness) Frame(dt float64) {
	h.t.Helper()
	if err := h.Manager.Update(dt, nil); err != nil {
		h.t.Fatalf("update: %v", err)
	}
	h.Display.Clear(0)
	h.Manager.Draw(h.Manager.Drawer())
	_ = h.Display.Update()
}

// Frames runs n frames of dt seconds.
func (h *Harness) Frames(n int, dt float64) {
	h.t.Helper()
	for range n {
		h.Frame(dt)
	}
}

// Press sends a button going down, runs a frame, then sends it going up.
func (h *Harness) Press(b mapping.InputButton) {
	h.t.Helper()
	h.Manager.HandleInput(b, true)
	h.Frame(1.0 / 60)
	h.Manager.HandleInput(b, false)
}

// Snapshot returns a copy of the frame.
func (h *Harness) Snapshot() []uint16 { return slices.Clone(h.Display.Buf) }
