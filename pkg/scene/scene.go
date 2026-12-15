// Package scene structures an application as a stack of scenes and runs it.
//
// A Scene is one screen: a menu, a game level, a dialog. The SceneManager keeps
// a stack of them, so a dialog can be pushed over a game and popped to return.
// Run opens the display and the buttons, drives the manager at a fixed frame
// rate and ends when the last scene is popped or the quit buttons are held.
package scene

import (
	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input"
	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

// Scene is one screen of the application, managed by a SceneManager.
type Scene interface {
	// Init is called once when the scene is pushed. mgr gives access to the
	// display, to logging, and to pushing or popping other scenes.
	Init(mgr *SceneManager) error

	// Update advances the scene by dt seconds. It is called only while the
	// scene is on top. in is nil when the scene is driven without buttons.
	Update(dt float64, in *input.InputController) error

	// Draw draws the scene, even when it is not on top. The manager is locked
	// during the call: do not push or pop from it.
	Draw(d *gfx.Drawer)

	// HandleInput receives a button going down or up and returns true if it
	// used the event. Only the top scene receives events.
	HandleInput(btn mapping.InputButton, pressed bool) bool

	// Pause is called when another scene is pushed on top. Do not call the
	// manager from it.
	Pause()

	// Resume is called when the scene becomes the top one again. Do not call
	// the manager from it.
	Resume()

	// Destroy is called when the scene is removed; release its resources here.
	Destroy()
}

// Base implements Scene with empty methods. Embed it and override what the
// scene needs.
type Base struct{}

// Init does nothing.
func (Base) Init(*SceneManager) error { return nil }

// Update does nothing.
func (Base) Update(float64, *input.InputController) error { return nil }

// Draw draws nothing.
func (Base) Draw(*gfx.Drawer) {}

// HandleInput ignores the event.
func (Base) HandleInput(mapping.InputButton, bool) bool { return false }

// Pause does nothing.
func (Base) Pause() {}

// Resume does nothing.
func (Base) Resume() {}

// Destroy does nothing.
func (Base) Destroy() {}
