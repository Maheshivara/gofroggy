# How GoFroggy is put together

GoFroggy is a set of small packages. An application normally uses only
`scene` and the drawing packages; the hardware packages sit underneath and can
be used on their own.

```
examples/        programs built on the packages below
pkg/scene        stack of scenes and the loop that runs them
pkg/gfx          drawing: shapes, text, sprites
pkg/hardware/
    display      shows frames on the screen
    input        reads the buttons
    dtb          reads the device tree
```

## `dtb`

Parses the device tree of the device and extracts the panel, the rotation and
the framebuffers into a `Board`. It uses only the standard library and is used
by `display`. See [device-tree.md](device-tree.md).

## `display`

Owns the screen. Applications get a `DisplayController`: a frame buffer of
RGB565 pixels with a few drawing calls (`Clear`, `SetPixel`, `HLine`, direct
access to the buffer), `Update` to show it, and `SaveScreenshot`. Behind it are
two backends, the framebuffer one and the vendor driver one, which share the
frame buffer, the change detection and the scaling code. The package also
exposes diagnostics (the live framebuffer mode, the layer enhancement, a check
of the framebuffer memory) for tools such as `pixeltest`.
See [display.md](display.md), which also explains what was found about the
screen and why the framebuffer backend works the way it does.

Its files are grouped by job:

| Files                                                             | Job                                                                              |
| ----------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| `display.go`, `config.go`                                         | the interface, the configuration and its parsers                                 |
| `frame.go`, `damage.go`, `presentation.go`, `screenshot.go`       | the frame buffer, change detection, placing the render on the panel, screenshots |
| `fb.go`, `fb_surface.go`, `fb_mode.go`, `fb_pixel.go`, `ioctl.go` | the framebuffer backend and its kernel interface                                 |
| `drive.go`, `drive_driver.c/h`, `drive_path.go`                   | the vendor driver backend (cgo)                                                  |
| `layer.go`, `osd.go`, `enhance.go`                                | the system settings changed while the display is open                            |
| `board.go`, `rotation.go`                                         | what the device tree says, and the rotation derived from it                      |
| `diagnostics.go`                                                  | reading and checking the hardware state                                          |

## `input`

Reads the buttons. The stock `cubevol` process keeps their state in shared
memory; the controller finds that process, reads its memory through
`/proc/<pid>/mem`, and turns the raw bits into buttons with a mapping. Use
`Update` once per frame, then `IsPressed`, `IsJustPressed` or `IsJustReleased`.
It needs the just `cubevol` to be running, and no driver.

## `gfx`

Drawing helpers built on the display. `gfx.NewDrawer(display)` returns a
`Drawer` with `Primitives` (lines, rectangles, rounded rectangles, circles,
ellipses, polygons), `Text` (the built-in 8x8 font or TrueType and OpenType fonts
with shaping, including right-to-left scripts) and `Sprite` (sheets and
animations). Everything takes logical coordinates and scales them to the render
resolution, so a layout survives a different render size. `Drawer.LoadFont`
loads a font already scaled to the display.

## `scene`

Structures an application. See [scenes.md](scenes.md).

## Data flow of a frame

1. `scene.Run` reads the buttons and sends the button changes to the top scene.
2. The top scene updates; every scene draws, bottom first.
3. The display finds what changed, brings its surface up to date, copies the
   changed rectangle to a page of the framebuffer and flips to it.

## Developing

- `go test ./...` runs everything that needs no device. The framebuffer backend
  is tested over plain memory, with a fake device that records which page is
  shown, so rotation, page flipping and change detection are checked
  exactly; the vendor driver backend and the real kernel calls need the device.
- `golangci-lint run` should report nothing; the configuration is in
  `.golangci.yml`.
- To build for the device, use a MIPS cross toolchain. The
  `maheshivara/sf3000-toolchain` Docker image has one (little-endian MIPS32r2,
  hard float, glibc); `compose.yml` has builders for the pure Go build and for
  the cgo build.
