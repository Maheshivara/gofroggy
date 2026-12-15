# GoFroggy

<div align="center">
  <img src="docs/images/gofroggy_logo_scaled.png" alt="GoFroggy logo">
</div>

A (very) basic framework to build applications in Go for Data Frog SF3000 devices that are running [TreeFrogUI](https://github.com/tzubertowski/TreeFrogUI).

> [!IMPORTANT]
> [TreeFrogUI](https://github.com/tzubertowski/TreeFrogUI) supports multiple devices, but this framework was tested only on the SF3000.
> It **MAY** work with the others that use similar hardware, but modifications can be needed.

## What it does

GoFroggy gives your Go program basic interaction with the system:

- **Display:** frames are drawn straight into the Linux framebuffer, in the panel's native shape so that every pixel reaches the screen untouched, or through the vendor driver.
- **Input:** buttons are read from the shared memory of the `cubevol` process (the one TreeFrogUI runs).
- **Device tree:** the panel, its rotation and the framebuffers are read from the device's own `dtb.bin`, so nothing is hardcoded for one model.

On top of that it offers:

- A scene stack and a ready-made application loop (`scene.Run`)
- A built-in 8x8 bitmap font (adapted from https://github.com/dhepper/font8x8)
- TTF/OTF fonts with text shaping, including right-to-left scripts (powered by https://github.com/go-text/typesetting)
- A drawer for primitives (circle, ellipse, line, rectangle, rounded rectangle and polygon)
- Very basic sprite control
- Render scaling: draw small and let the frame be centered, fitted or stretched to the panel, plus optional vSync
- PNG screenshots

## Documentation

- [Architecture](docs/architecture.md): the packages and how a frame travels.
- [The display](docs/display.md): how the screen works, why text used to look soft and how that was fixed, and how the display package is built.
- [The device tree](docs/device-tree.md): what is read from `dtb.bin` and how it is used.
- [Scenes](docs/scenes.md): structuring an application and running it.

## Requirements

- Go 1.27 or newer.
- An SF3000 running TreeFrogUI. The `cubevol` process must be running while your program runs, because input is read from it.
- `dtb.bin` in `/mnt/sdcard/cubegm`, which is already there on a TreeFrogUI card.
- `driver_sf3000.so` on the device, only for the `drive` backend. It is looked for through `Config.DriverPath`, `TF_DRIVER`, `/usr/lib/driver.so`, then next to `dtb.bin`.
- To build for the device use a MIPS cross toolchain. The `maheshivara/sf3000-toolchain` Docker image has one (little-endian MIPS32r2, hard float, glibc).

## Quick start

A minimal program, one scene:

```go
package main

import (
	"fmt"
	"os"

	"github.com/Maheshivara/gofroggy/pkg/gfx"
	"github.com/Maheshivara/gofroggy/pkg/gfx/text"
	"github.com/Maheshivara/gofroggy/pkg/hardware/display"
	"github.com/Maheshivara/gofroggy/pkg/scene"
)

type hello struct {
	scene.Base
	font *text.Font
}

func (h *hello) Init(mgr *scene.SceneManager) error {
	font, err := mgr.Drawer().LoadFont("", 20)
	h.font = font
	return err
}

func (h *hello) Draw(d *gfx.Drawer) {
	ascent, _ := h.font.GetMetrics()
	d.Text.DrawText(h.font, "Hello, Frog!", 20, 20+ascent, 0xFFFF)
}

func main() {
	if err := scene.Run(scene.Options{Display: display.Config{}}, &hello{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

Hold SELECT and START to quit. Build and run:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=hardfloat go build -o app .
```

Then configure `app` on ports following the instructions on https://github.com/tzubertowski/TreeFrogUI_PortsCollection#for-port-developers .

The `drive` backend needs cgo: build with `CGO_ENABLED=1` and the toolchain's gcc as `CC`, and set `Backend: display.BackendDrive`.

## Display configuration

The zero `display.Config` is the best the device can do, so most programs need no options. The ones worth knowing:

| Option                                 | Effect                                                                                         |
| -------------------------------------- | ---------------------------------------------------------------------------------------------- |
| `Backend`                              | `BackendFB` (default, no cgo) or `BackendDrive` (vendor driver, needs cgo)                     |
| `Width`, `Height`                      | drawing resolution; both zero is the panel size, 854x480                                       |
| `Scaling`                              | how a smaller render is placed: `ScalingCenter`, `ScalingFit` or `ScalingStretch`              |
| `VSync`                                | wait for the vertical blank after each frame                                                   |
| `HideSystemOSD`                        | hide the battery and volume icons while running                                                |
| `Rotation`                             | override the rotation derived from the device tree                                             |
| `Layer`                                | `LayerFB0` (default) or `LayerFB1`                                                             |
| `KeepFBMode`, `KeepEnhance`, `Enhance` | opt out of, or change, the native mode and the neutral picture enhancement that make fb0 sharp |
| `DTBPath`, `Board`                     | which device tree to use                                                                       |
| `TrackDrawDamage`, `DisableFrameCheck` | trade change detection against its cost                                                        |

Two sizes are involved: the **render size** is the size of the frame buffer (`Width()`, `Height()`), and the **logical size** is what you lay a screen out in (`LogicalSize()`). The drawing helpers take logical coordinates and scale them to the render size, while `SetPixel`, `HLine` and the raw buffer are in render pixels. `Stats()` returns the active backend and the latest timings.

## Examples

There are some examples in the [./examples](./examples) dir; each one is a scene run by `scene.Run`:

| Example    | Screenshot                                          | Description                                                                                                   |
| ---------- | --------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| Font       | ![Font example](./docs/images/font.png)             | A bunch of text with various origins and a font loader (from the TreeFrogUI fonts)                            |
| FPS        | ![FPS example](./docs/images/fps.png)               | Just a blue bar running on screen with a FPS meter                                                            |
| Input      | ![Input example](./docs/images/input.png)           | Screen where every button pressed is indicated                                                                |
| Primitives | ![Primitives example](./docs/images/primitives.png) | Small playground with some options to test the framework primitives                                           |
| Sprites    | ![Sprites example](./docs/images/sprites.png)       | Animating Luiz Melo [Evil Wizard](https://luizmelo.itch.io/evil-wizard) sprite sheet                          |
| Pixeltest  |                                                     | Test card and report to check how sharp the screen is, see [the display](docs/display.md#checking-the-screen) |

## Drawing and text

- **Primitives:** `gfx.NewDrawer(disp)` gives you `drawer.Primitives` (`DrawRectangle`, `DrawRoundedRect`, `DrawCircle`, `DrawEllipse`, `DrawLine`, `DrawPolygon`) and `drawer.Text`. Inside a scene the manager hands you the drawer.
- **Sprites:** the drawer also gives you a sprite loader for easy sheet animation.
- **Fonts:** `drawer.LoadFont(path, size)` loads a TTF or OTF file at a logical size, already scaled to the display. An empty path gives the built-in 8x8 font, which only scales in whole-pixel steps; if a file cannot be loaded the error comes with a usable built-in font.
- **Layout:** `MeasureText` and `GetMetrics` return logical pixels.
- **Screenshots:** `disp.SaveScreenshot(dir)` and `SaveScreenshotAsync(dir)` write numbered PNG files; with `scene.Run` the application chooses the button combination (`Options.Screenshot`) or calls `mgr.Screenshot()` itself.

## Input

`input.NewInputController(mapping)` reads the buttons from `cubevol`. Call `Update()` once per frame, then use `IsPressed`, `IsJustPressed` or `IsJustReleased` with a mapped button. Inside a scene, `HandleInput` already receives every change. Pass `nil` for the default mapping, or build your own with `mapping.NewInputMappingBuilder()` and change it later with `Remap`.

## Troubleshooting

| Problem                                                                | Likely cause                                                                                                                                                                                                                     |
| ---------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `display driver ... dlopen` or `driver has no video_driver_disp_frame` | `driver_sf3000.so` is missing or is the wrong file. Check the lookup folders or set `DriverPath`. Only the `drive` backend needs it.                                                                                             |
| Soft text or wide bars on fine patterns                                | Something kept the old display mode: check `KeepFBMode`, and run `pixeltest` to see the report. See [the display](docs/display.md).                                                                                              |
| `native mode skipped` on stderr                                        | The device tree does not describe the panel, or the kernel refused the mode. The display still works in the mode it found, but softer.                                                                                           |
| Tearing or low fps                                                     | See the performance notes in [the display](docs/display.md).                                                                                                                                                                     |
| cgo build says `stdint.h: No such file`                                | Go adds its own `-march` flag, which conflicts with the toolchain. Point `CC` at a small wrapper script that drops Go's `-march`, `-mabi` and float flags and passes `-march=mips32r2` once (see [mips-gcc](./docker/mips-gcc)). |

## Credits

- [TreeFrogUI](https://github.com/tzubertowski/TreeFrogUI) project family, for allowing those small devices to fly higher than anyone has imagined.
- [NocturnalRTOS](https://github.com/Data-Frog-Central/NocturnalRTOS) project, from where I got the how-to of the framebuffer manipulation.
- [font8x8](https://github.com/dhepper/font8x8), for the built-in bitmap font.
- [Luiz Melo](https://luizmelo.itch.io) for the [Evil Wizard](https://luizmelo.itch.io/evil-wizard) sprite sheets used on the sprites example.
- The contributors of the open source libs used in this project.
