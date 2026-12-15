# The display

This page explains how the screen of the SF3000 works, what was found about
why text looked soft, and how the `display` package deals with it. For the API
itself see the doc comments of the package, for the device tree see
[device-tree.md](device-tree.md).

## How the screen works

The LCD is a 480x854 panel in portrait. The device is held in landscape, so
your program draws a 854x480 picture and something has to turn it by a quarter
turn on its way to the glass.

The screen is built from layers that the display engine mixes:

- **fb0** is the main graphics layer, `/dev/fb0`. The stock software leaves it
  in 854x480 landscape, 16 bits per pixel (RGB565), with room for 15 pages so
  that a program can flip between them.
- **fb1** is the overlay layer, `/dev/fb1`. It is 480x854 portrait with 32 bits
  per pixel and an alpha channel, and it has a single page. The stock software
  draws the battery and volume icons on it.
- The **display engine** reads the layers, can scale each one with its own
  filter, applies a picture enhancement block (brightness, contrast,
  saturation, hue and sharpness) and sends the result to the panel.

The kernel framebuffer driver (`hcfb`) only places layers, sets their scaler and
their enhancement block. It has no rotation code at all: nothing between your
pixels and the panel rotates them for you unless the layer is set up to be
stretched. So rotating is the job of whoever fills the framebuffer, which is
what the vendor's own LVGL driver does, in software, on a portrait framebuffer.

## What was wrong

A screenshot looked perfect, and the screen did not: fine detail such as text
was soft, and one-pixel stripes showed up as wide bars. Two separate causes were
found.

### The frame was resampled twice

With fb0 left in landscape, the `fb` backend had to fit a rotated frame into a
buffer of the wrong shape. It rotated the frame by 90 degrees, which gives a
480x854 image, and then squeezed it into the 854x480 buffer with nearest
neighbour sampling: along one axis about every 1.78th pixel was kept and the
others were dropped, along the other axis pixels were repeated. Then the layer
scaler of the display engine stretched the buffer back to 480x854, through a
smoothing filter.

A pattern of one-pixel stripes shows what this does. Keeping every ~2th
pixel of an alternating pattern gives runs of four or five pixels of the same
color, about 9 buffer rows per period, and stretching that back out makes
bars of about 16 pixels where 2 were drawn.

None of this is visible to the program. The frame buffer is exactly what the
program drew, and so is every screenshot, and even the memory of the
framebuffer matched what the backend meant to write: the damage was done by the
shape of that buffer and by the scaler after it.

The fix is to give the framebuffer the shape of the panel. The `fb` backend now
switches fb0 to the panel's native size, 480x854, keeping its 15 pages, and sets
the layer scaler as the vendor driver does, from the layer size to the display
area. Both are 480x854, so the scaler is off. The frame is then rotated in
software, which is an exact copy of every pixel: nothing is dropped, repeated or
filtered. This is also why fb1, which is already 480x854, always looked right.

### fb0 had its sharpness at zero

The enhancement block of fb0 was found with the sharpness at 0, the softest
setting, while fb1 had the neutral 5. Something else on the device sets it, and
because the setting belongs to the layer while someone keeps it open, it stays
that way. Sharpness appears to filter in one direction only: changing it
altered the horizontal lines and the checkerboard on the test card but never the
vertical bars. That is why it could not explain the bars, and why fixing the mode
alone still left a slight softness behind. Setting it to the
neutral value finished the job.

When the display opens, the backend now writes the neutral enhancement to its
layer and puts the previous values back when it closes, so the stock software
finds the screen as it left it.

## How the display package works

### Backends

`NewDisplayController` returns one of two backends:

- **fb** (the default) draws into the Linux framebuffer. It is pure Go.
- **drive** loads the vendor driver library into the process with cgo and hands
  it finished frames. It needs cgo and `driver_sf3000.so`, and the vendor driver
  chooses the screen mode by itself, so the native mode and rotation settings
  below do not apply to it.

### The frame

Applications draw in logical pixels: by default the landscape panel,
854x480. The frame buffer is `Width() x Height()` RGB565 pixels, which is the
same size unless you ask for another resolution with `Config.Width` and
`Config.Height`. In that case `Config.Scaling` decides how it is placed on the
panel: centered with bars, fitted keeping the aspect ratio, or stretched. The
placement is worked out once, so partial updates never divide per pixel.

### Finding what changed

Showing a frame costs time, so the display works out which part changed and
copies only that. There are three ways, from cheapest to most thorough:

- with `DisableFrameCheck` every frame is shown whole;
- with `TrackDrawDamage` the drawing helpers (`SetPixel`, `HLine` and the shapes
  and text built on them) report what they touch, and that is trusted until the
  program takes the raw `Buffer`, which could change anything;
- otherwise each frame is compared with the previous one, two pixels at a time.

If nothing changed, the frame is skipped and counted in `Stats().Skipped`.

### The fb backend

The backend keeps a **surface**: the frame already rotated and placed, in the
shape of the framebuffer. Showing a frame is then a plain copy of the changed
rectangle from the surface to the framebuffer. For every framebuffer pixel a
table says which pixel of the frame it shows, and for every row and column of
the frame another table says which framebuffer pixels show it, so a damaged
rectangle of the frame becomes a damaged rectangle of the framebuffer without
any per-pixel arithmetic.

On fb0 the backend writes to two pages other than the one on screen and flips
between them with a pan, which avoids tearing. Each page remembers what it is
missing, so a page that skipped some frames catches up with all the changes it
missed. With `VSync` it also waits for the vertical blank after each flip.
Nothing else may use the framebuffer while the backend runs, because it
chooses pages the kernel does not track.

On fb1, which has one page, the backend writes in place, after the vertical
blank when `VSync` is on. It converts RGB565 to the 32-bit pixel format of the
layer with a lookup table, writes opaque pixels so fb1 covers fb0, and remembers
what the layer held so that `Close` can put it back. If the program dies
without closing, the last frame stays on top of the stock UI until something
writes to fb1 again.

### Rotation

The device tree has `/hcrtos/rotate/rotate`, the clockwise angle the panel is
turned by relative to the picture: 270 on the SF3000. The picture has to be
turned back by the rest of the full circle, so the frame is rotated by
`360 - angle` degrees clockwise: 90 on the SF3000. `Config.Rotation` overrides
it. Without a device tree, a portrait framebuffer is assumed to be the SF3000
panel and gets 90, and a landscape one gets no rotation.

### Native mode

Unless `Config.KeepFBMode` is set, the backend switches fb0 to the panel's
native size before drawing, as described above, and restores the previous mode
when it closes. If the switch is not possible, because the device tree does not
describe the panel or the kernel refuses, the display still works: it keeps the
mode it found and prints a warning. The old behaviour, a landscape fb0 with a
rotated and squeezed frame, remains available that way, but it is the soft one.

The previous scaler setting cannot be read back from the kernel, so on `Close`
the scaler is set as the vendor driver would set it for the previous mode.

### System settings

Two settings of the system are changed while the display is open and put back
when it closes:

- `HideSystemOSD` blanks the overlay (fb1) so the battery and volume icons are
  not drawn. The stock software switches it back on when something changes, so
  it is blanked again every two seconds. It cannot be used together with
  drawing on fb1.
- The picture enhancement of the layer is set to `Config.Enhance`, which is the
  neutral block by default. `KeepEnhance` leaves it alone.

Layers are switched off and reset by the driver when their last user closes
them, so these changes hold the layer open for as long as the display lives.

### Drawing on fb1 instead

`Config.Layer = LayerFB1` makes the backend draw on the overlay. Since fb1 is
already in the native shape this needs no mode switch, and it is the same
quality as fb0 in native mode. It covers fb0 completely, so it is mostly useful
for checking one layer against the other. The stock software may still draw its
icons over the frame, and `HideSystemOSD` cannot be combined with it, because
both use fb1.

### Screenshots

Screenshots are taken from the frame buffer, before any of the above, so they
show what the program drew and cannot show what the hardware did to it. They
are saved as the next free `NNNN.png`; the file is created exclusively, so two
screenshots at once never share a name.

## Checking the screen

When the screen looks different from the screenshot, `examples/pixeltest` finds
out where. It draws a card of one-pixel stripes, a checkerboard, a border and
text, takes a screenshot, and writes `pixeltest.txt` with:

- the panel and rotation from the device tree;
- the live mode of fb0 and fb1, and whether the display hardware has to rotate
  or scale each one;
- the enhancement block of the layer and the screen areas the display engine
  reports;
- a comparison, pixel by pixel, of the framebuffer memory with the frame the
  screenshot was made from.

If the comparison matches and the screen still looks soft, the hardware is
resampling after the framebuffer. There is no terminal on the device, so
settings go in `pixeltest.conf` next to the executable and the buttons change
things while it runs (see the comment at the top of the example).

## Performance notes

Measured before the native mode existed, on one SF3000 with continuous
presentation (the FPS example), no vSync and a 854x480 screen: the `fb` backend
reached about 35 frames per second and `drive` about 25.

- Frames that did not change are skipped, at the price of comparing them. If
  every frame changes anyway, `DisableFrameCheck` saves that work.
- Tearing at large sizes goes away with `VSync`, with a lower frame rate.
- Choose the render size once at startup; changing it while running can make
  the vendor driver misbehave.
- Write the buffer directly for heavy drawing. Calling `SetPixel` for every
  pixel is slow.

Thanks to the contributors of
[hwdisp.c](https://github.com/tzubertowski/TreeFrogUI_picoarch/blob/2331945330b7881f80790fdc0bd089bb117a185c/hwdisp.c)
for testing the driver behaviour the hard way.
