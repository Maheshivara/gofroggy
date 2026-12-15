// Package gfx groups the drawing helpers: shapes, text and sprites.
package gfx

import (
	"github.com/Maheshivara/gofroggy/pkg/gfx/primitives"
	"github.com/Maheshivara/gofroggy/pkg/gfx/sprite"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
)

// Drawer groups the drawing helpers for one display.
type Drawer struct {
	DisplayController display.DisplayController

	// Text draws text; positions are in logical pixels.
	Text *text.TextDrawer

	// Primitives draws shapes; coordinates are in logical pixels.
	Primitives *primitives.PrimitivesDrawer

	// Sprite draw sprites from images.
	Sprite *sprite.SpriteDrawer
}

// NewDrawer returns a Drawer that draws on d.
func NewDrawer(d display.DisplayController) *Drawer {
	textDrawer := text.NewTextDrawer(d)
	primitivesDrawer := primitives.NewPrimitivesDrawer(d)
	spriteDrawer := sprite.NewSpriteDrawer(d)

	return &Drawer{
		Text:              textDrawer,
		Primitives:        primitivesDrawer,
		Sprite:            spriteDrawer,
		DisplayController: d,
	}
}

// LoadFont loads the font at path (empty for the built-in one) at size
// logical pixels, already scaled to the display's render resolution. Like
// text.LoadFont it never returns a nil font: when the file cannot be loaded the
// error comes with a usable built-in font.
func (d *Drawer) LoadFont(path string, size float64) (*text.Font, error) {
	f, err := text.LoadFont(path, size)
	_, sy := d.DisplayController.Scale()
	f.SetScale(sy)
	return f, err
}
