package display

import (
	"fmt"
	"strings"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// Backend selects how frames reach the screen.
type Backend int

const (
	// BackendAuto picks BackendFB.
	BackendAuto Backend = iota

	// BackendFB writes straight to the framebuffer. It needs no cgo and no
	// vendor driver.
	BackendFB

	// BackendDrive loads the vendor display driver into the process. It needs
	// cgo and the driver library on the device.
	BackendDrive
)

// String returns the backend name.
func (b Backend) String() string {
	switch b {
	case BackendFB:
		return "fb"
	case BackendDrive:
		return "drive"
	default:
		return "auto"
	}
}

// ParseBackend parses "auto", "fb" or "drive"; empty means auto.
func ParseBackend(s string) (Backend, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return BackendAuto, nil
	case "fb":
		return BackendFB, nil
	case "drive":
		return BackendDrive, nil
	}
	return BackendAuto, fmt.Errorf("unknown display backend %q (want auto, fb or drive)", s)
}

// Layer selects the framebuffer the fb backend draws on.
type Layer uint8

const (
	// LayerFB0 is the main graphics layer.
	LayerFB0 Layer = iota

	// LayerFB1 is the overlay layer. It already has the panel's native
	// portrait size, is written in place and covers fb0 completely.
	LayerFB1
)

// String returns the layer name.
func (l Layer) String() string {
	switch l {
	case LayerFB0:
		return "fb0"
	case LayerFB1:
		return "fb1"
	default:
		return fmt.Sprintf("layer(%d)", uint8(l))
	}
}

// ParseLayer parses "fb0" or "fb1"; empty means fb0.
func ParseLayer(s string) (Layer, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "fb0":
		return LayerFB0, nil
	case "fb1":
		return LayerFB1, nil
	}
	return LayerFB0, fmt.Errorf("unknown layer %q (want fb0 or fb1)", s)
}

func (l Layer) device() string { return "/dev/" + l.String() }

// ScalingMode chooses how render pixels occupy the physical display.
type ScalingMode uint8

const (
	// ScalingCenter keeps the render size and surrounds it with bars.
	ScalingCenter ScalingMode = iota

	// ScalingStretch resamples the image to cover the whole display.
	ScalingStretch

	// ScalingFit enlarges the image as much as the aspect ratio allows and
	// fills the rest with BackgroundColor.
	ScalingFit
)

// String returns the mode name.
func (m ScalingMode) String() string {
	switch m {
	case ScalingCenter:
		return "center"
	case ScalingStretch:
		return "stretch"
	case ScalingFit:
		return "fit"
	default:
		return fmt.Sprintf("unknown(%d)", m)
	}
}

// ParseScalingMode parses "center", "stretch" or "fit" (also "fill",
// "contain" and "letterbox"); empty means center.
func ParseScalingMode(s string) (ScalingMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "center", "fill":
		return ScalingCenter, nil
	case "stretch":
		return ScalingStretch, nil
	case "fit", "contain", "letterbox":
		return ScalingFit, nil
	}
	return 0, fmt.Errorf("unknown scaling mode %q (want center, fit or stretch)", s)
}

// Rotation is a clockwise rotation applied to the frame in software.
type Rotation int

const (
	// RotationNone derives the rotation from the device tree.
	RotationNone Rotation = iota

	// RotationC90 rotates 90 degrees clockwise.
	RotationC90

	// RotationC180 rotates 180 degrees.
	RotationC180

	// RotationC270 rotates 270 degrees clockwise.
	RotationC270

	// RotationC0 forces no rotation, unlike RotationNone which derives it.
	RotationC0
)

// String returns "c0", "c90", "c180", "c270", or "none" when derived.
func (r Rotation) String() string {
	switch r {
	case RotationC0:
		return "c0"
	case RotationC90:
		return "c90"
	case RotationC180:
		return "c180"
	case RotationC270:
		return "c270"
	default:
		return "none"
	}
}

// Degrees returns the clockwise angle: 0, 90, 180 or 270.
func (r Rotation) Degrees() int {
	switch r {
	case RotationC90:
		return 90
	case RotationC180:
		return 180
	case RotationC270:
		return 270
	default:
		return 0
	}
}

// ParseRotation parses "none" (or "auto"), "c0", "c90", "c180" or "c270"; the
// "c" is optional for the angles.
func ParseRotation(s string) (Rotation, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none", "auto":
		return RotationNone, nil
	case "c0", "0":
		return RotationC0, nil
	case "c90", "90":
		return RotationC90, nil
	case "c180", "180":
		return RotationC180, nil
	case "c270", "270":
		return RotationC270, nil
	}
	return RotationNone, fmt.Errorf("unknown rotation %q (want none, c0, c90, c180 or c270)", s)
}

// Config controls how the display is driven. The zero value is valid and
// gives the best quality the device supports.
type Config struct {
	// Backend selects how frames reach the screen; zero is BackendFB.
	Backend Backend

	// Layer is the framebuffer the fb backend draws on; zero is LayerFB0.
	// LayerFB1 needs the fb backend and cannot be combined with HideSystemOSD.
	Layer Layer

	// Width and Height set the drawing resolution; both zero uses the panel
	// size.
	Width, Height int

	// Scaling places a render smaller or different from the panel.
	Scaling ScalingMode

	// BackgroundColor fills the bars of ScalingCenter and ScalingFit.
	BackgroundColor uint16

	// Rotation overrides the rotation derived from the device tree (fb
	// backend only; the vendor driver rotates by itself).
	Rotation Rotation

	// VSync waits for the vertical blank after each frame when supported.
	VSync bool

	// HideSystemOSD blanks the system overlay (battery and volume) while the
	// display is open and restores it on Close.
	HideSystemOSD bool

	// KeepFBMode stops the fb backend from switching fb0 to the panel's
	// native size. By default it does, so the frame is rotated exactly in
	// software and the display engine does not resample it. Close restores
	// the previous mode.
	KeepFBMode bool

	// Enhance is written to the layer's picture enhancement block while the
	// display is open; Close restores the previous block. Nil means
	// NeutralFBEnhance, because fb0 may be left soft by other software.
	Enhance *FBEnhance

	// KeepEnhance leaves the enhancement block as found.
	KeepEnhance bool

	// TrackDrawDamage lets the drawing helpers record what they change, which
	// avoids comparing whole frames. Writes through Buffer still get compared.
	TrackDrawDamage bool

	// DisableFrameCheck shows every frame even when nothing changed.
	DisableFrameCheck bool

	// DriverPath overrides where the vendor driver library is looked for.
	DriverPath string

	// UpdateScreen also calls the vendor driver's update-screen function.
	UpdateScreen bool

	// DTBPath is the device tree to read: a file, or a folder holding
	// dtb.bin. Empty uses $GOFROGGY_DTB, then /mnt/sdcard/cubegm/dtb.bin. A
	// path given here or in the environment must be readable; the default
	// location may be missing.
	DTBPath string

	// Board supplies an already parsed device tree and skips reading one.
	Board *dtb.Board
}

func (c Config) validate() error {
	if c.Layer > LayerFB1 {
		return fmt.Errorf("invalid layer %d", c.Layer)
	}
	if c.Backend < BackendAuto || c.Backend > BackendDrive {
		return fmt.Errorf("invalid backend %d", c.Backend)
	}
	if c.Layer == LayerFB1 {
		if c.Backend == BackendDrive {
			return fmt.Errorf("layer %s needs the fb backend, not %s", c.Layer, c.Backend)
		}
		if c.HideSystemOSD {
			return fmt.Errorf("HideSystemOSD blanks /dev/fb1 and cannot be combined with layer fb1")
		}
	}
	if c.Enhance != nil {
		return c.Enhance.validate()
	}
	return nil
}
