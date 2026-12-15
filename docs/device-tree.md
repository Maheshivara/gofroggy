# The device tree

Devices of this family differ in panel, rotation and memory layout, so GoFroggy
reads those from the device tree the firmware ships instead of assuming an
SF3000. On a TreeFrogUI or stock card it is `/mnt/sdcard/cubegm/dtb.bin`.

## Reading it

The `dtb` package parses the flattened device tree format in pure Go: no `dtc`
and no cgo, so it works the same on the device and on a development machine. It
checks every offset, so a damaged file gives an error and never a crash.

`dtb.ReadBoard` turns the tree into a `Board`, which holds only what the
framework needs:

- the model, compatible string and board label;
- the **panel**: its native size, which is 480x854 portrait on the SF3000, and
  its landscape form, 854x480, which is what applications see;
- the **rotation**: the clockwise angle in `/hcrtos/rotate/rotate`, and whether
  the tree enables it;
- the **framebuffers**: size, depth and, for static ones, where they sit in
  memory;
- where the firmware files are, from `/hcrtos/external_files`.

Every field is optional. A tree that lacks a piece of information leaves it
empty, and the framework falls back to asking the hardware.

The panel size comes from the boot framebuffer first (`/hcrtos/boot-fb0`),
because that is sized for the panel the boot loader drives. If there is none,
the display timing (`rgb-cfg/timing-para`) is used, then `fb1`. The main
`/soc/fb0` is deliberately ignored: on the SF3000 it is sized for the HDMI
output, 720x1280 scaled to 1920x1080, not for the LCD.

## Choosing the file

In this order:

1. `Config.DTBPath`, a file or a folder holding `dtb.bin`;
2. the `GOFROGGY_DTB` environment variable;
3. `/mnt/sdcard/cubegm/dtb.bin`.

A path that was asked for, in the first two ways, must be readable, otherwise
creating the display fails. The default location may be missing, as on a
development machine, and then the framework falls back to the live framebuffer
and the built-in SF3000 values. A default file that exists but cannot be parsed
is an error.

`Config.Board` takes a tree that was already parsed, and `Board()` on the display
returns the one in use, or nil.

## What uses it

| Information        | Used for                                                                                     |
| ------------------ | -------------------------------------------------------------------------------------------- |
| Panel size         | the logical size of the screen, the native size of fb0, a check against the live framebuffer |
| Rotation           | the rotation applied to the frame                                                            |
| Framebuffers       | refusing `LayerFB1` when the device has no overlay, ignoring `HideSystemOSD` the same way    |
| Folder of the file | where `driver_sf3000.so` is looked for, next to the tree, as it ships                        |

## Tests

`pkg/hardware/dtb/testdata` holds the device tree of an SF3000 as text
(`sf3000.dts`) and compiled (`sf3000.dtb`). The tests parse the compiled file
and check the values above, truncate and corrupt it to check that the parser
never panics, and use hand-made trees for the edge cases. The same file is used
by the display tests.
