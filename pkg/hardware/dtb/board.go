package dtb

import (
	"fmt"
	"sort"
	"strings"
)

// Board is what the framework knows about the device it runs on, as read from
// its device tree. Every field is optional: a device whose tree does not carry
// a piece of information leaves the zero value, and callers fall back to
// probing the hardware. Use the Valid/Present helpers to tell.
type Board struct {
	// Path is the file the tree was read from (empty when parsed from memory).
	Path string

	Model      string   // root "model", e.g. "Hichip hc16xx"
	Compatible []string // root "compatible"
	Label      string   // board label, e.g. "hc1600a@dbC3100v20"

	// Panel is the LCD as wired, before any rotation.
	Panel Panel

	// Rotation is the rotation the firmware applies to the screen.
	Rotation Rotation

	// Framebuffers are the /soc fbN nodes in order: fb0 is the main
	// graphics layer and fb1 the OSD layer on the SF3000.
	Framebuffers []Framebuffer

	// BootFramebuffer is the framebuffer the boot loader sets up, if any.
	BootFramebuffer *Framebuffer

	// PathPrefix is the folder (on the SD card) holding the firmware files,
	// and Files maps a role ("dtb", "avp", "linux", "logo") to its file name.
	PathPrefix string
	Files      map[string]string
}

// Panel is the physical LCD scan-out size.
type Panel struct {
	// Width and Height are the native scan-out size. On the SF3000 it is
	// portrait (480x854) and the firmware rotates it to landscape.
	Width, Height int

	// Source is the device tree path the size came from.
	Source string
}

// Valid reports whether a size was found.
func (p Panel) Valid() bool { return p.Width > 0 && p.Height > 0 }

// Landscape returns the panel as the application sees it: wider than tall.
func (p Panel) Landscape() (w, h int) {
	if p.Width >= p.Height {
		return p.Width, p.Height
	}
	return p.Height, p.Width
}

// Rotation is the screen rotation requested by the device tree.
type Rotation struct {
	// Present is true when the tree has an enabled rotate node with a valid
	// angle. Degrees is that angle (0, 90, 180 or 270) as the tree states it.
	Present bool
	Degrees int

	FlipSupported bool
	HFlip, VFlip  bool
}

// Framebuffer describes one fbN node.
type Framebuffer struct {
	Name          string // node name, e.g. "fb0@18808000"
	Enabled       bool
	Width, Height int
	VirtualWidth  int
	VirtualHeight int
	BitsPerPixel  int

	// Static buffers live at a fixed physical address.
	Static     bool
	PhysAddr   uint32
	PhysSize   uint32
	HeaderSize uint32
}

// PageBases returns the page-aligned physical addresses the first pixel
// of a static framebuffer is expected at: the start of the buffer plus its
// header, rounded to a 4 KiB page. Both roundings are returned because the
// kernel's rule has only been checked on one device, where they agree.
// It is a sanity check for callers, not a source of truth: prefer the value
// the kernel reports (FBIOGET_FSCREENINFO smem_start).
func (f Framebuffer) PageBases() []uint32 {
	if !f.Static || f.PhysAddr == 0 {
		return nil
	}
	const page = 0x1000
	up := (f.PhysAddr + page - 1) &^ (page - 1)
	down := (f.PhysAddr + f.HeaderSize) &^ (page - 1)
	if up == down {
		return []uint32{up}
	}
	return []uint32{up, down}
}

// Framebuffer returns the /soc fbN node with the given index, or nil.
func (b *Board) Framebuffer(index int) *Framebuffer {
	if b == nil || index < 0 || index >= len(b.Framebuffers) {
		return nil
	}
	return &b.Framebuffers[index]
}

// HasOSD reports whether the tree describes an enabled second framebuffer,
// the overlay (battery, volume) the framework can blank with HideSystemOSD.
func (b *Board) HasOSD() bool {
	fb := b.Framebuffer(1)
	return fb != nil && fb.Enabled
}

// File returns the file name registered for a role such as "dtb" or "linux".
func (b *Board) File(role string) string {
	if b == nil {
		return ""
	}
	return b.Files[role]
}

// ParseBoard decodes a blob and extracts the board information.
func ParseBoard(data []byte) (*Board, error) {
	t, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return boardFromTree(t), nil
}

func boardFromTree(t *Tree) *Board {
	b := &Board{Files: map[string]string{}}
	root := t.Root

	b.Model, _ = root.String("model")
	b.Compatible, _ = root.Strings("compatible")

	// Both /board and /hcrtos/board carry the label on the SF3000.
	for _, p := range []string{"/board", "/hcrtos/board"} {
		if s, ok := t.Find(p).String("label"); ok && s != "" {
			b.Label = s
			break
		}
	}

	b.Panel = findPanel(t)
	b.Rotation = findRotation(t)

	if soc := t.Find("/soc"); soc != nil {
		for i := 0; ; i++ {
			nodes := soc.ChildrenNamed(fmt.Sprintf("fb%d", i))
			if len(nodes) == 0 {
				break
			}
			b.Framebuffers = append(b.Framebuffers, readFramebuffer(nodes[0]))
		}
	}
	if n := t.Find("/hcrtos/boot-fb0"); n != nil {
		fb := readFramebuffer(n)
		b.BootFramebuffer = &fb
	}

	if n := t.Find("/hcrtos/external_files"); n != nil {
		b.PathPrefix, _ = n.String("path-prefix")
		count := n.Int("part-num", 0)
		for i := 1; i <= count && i <= 64; i++ {
			label, ok1 := n.String(fmt.Sprintf("part%d-label", i))
			file, ok2 := n.String(fmt.Sprintf("part%d-filename", i))
			if ok1 && ok2 {
				b.Files[label] = file
			}
		}
	}
	return b
}

// findPanel looks for the LCD scan-out size. The boot framebuffer is the
// authority: it is sized for the panel the boot loader drives. The display
// engine's RGB timing and the OSD framebuffer are fallbacks for trees without
// one. The main /soc/fb0 is deliberately skipped: on the SF3000 it is sized
// for the HDMI output (720x1280 scaled to 1920x1080), not the LCD.
func findPanel(t *Tree) Panel {
	if n := t.Find("/hcrtos/boot-fb0"); n != nil {
		w, h := n.Int("xres", 0), n.Int("yres", 0)
		if w > 0 && h > 0 {
			return Panel{Width: w, Height: h, Source: "/hcrtos/boot-fb0"}
		}
	}
	const timing = "/hcrtos/de-engine/VPInitInfo/rgb-cfg/timing-para"
	if n := t.Find(timing); n != nil && n.Int("b-enable", 1) != 0 {
		w, h := n.Int("h-active-len", 0), n.Int("v-active-len", 0)
		if w > 0 && h > 0 {
			return Panel{Width: w, Height: h, Source: timing}
		}
	}
	if soc := t.Find("/soc"); soc != nil {
		if nodes := soc.ChildrenNamed("fb1"); len(nodes) > 0 {
			w, h := nodes[0].Int("xres", 0), nodes[0].Int("yres", 0)
			if w > 0 && h > 0 {
				return Panel{Width: w, Height: h, Source: "/soc/" + nodes[0].Name}
			}
		}
	}
	return Panel{}
}

func findRotation(t *Tree) Rotation {
	n := t.Find("/hcrtos/rotate")
	if n == nil || !n.Enabled() {
		return Rotation{}
	}
	r := Rotation{
		FlipSupported: n.Int("flip_support", 0) != 0,
		HFlip:         n.Int("h_flip", 0) != 0,
		VFlip:         n.Int("v_flip", 0) != 0,
	}
	if v, ok := n.Uint32("rotate"); ok && v < 360 && v%90 == 0 {
		r.Present, r.Degrees = true, int(v)
	}
	return r
}

func readFramebuffer(n *Node) Framebuffer {
	fb := Framebuffer{
		Name:          n.Name,
		Enabled:       n.Enabled(),
		Width:         n.Int("xres", 0),
		Height:        n.Int("yres", 0),
		VirtualWidth:  n.Int("xres_virtual", 0),
		VirtualHeight: n.Int("yres_virtual", 0),
		BitsPerPixel:  n.Int("bits_per_pixel", 0),
		HeaderSize:    uint32(n.Int("buffer-header-size", 0)),
	}
	if src, _ := n.String("buffer-source"); src == "static" {
		if c, ok := n.Cells("buffer-phy-static"); ok && len(c) >= 2 {
			fb.Static, fb.PhysAddr, fb.PhysSize = true, c[0], c[1]
		}
	}
	return fb
}

// Describe renders the board as a short human readable report.
func (b *Board) Describe() string {
	if b == nil {
		return "no device tree\n"
	}
	var s strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&s, f, a...) }

	if b.Path != "" {
		p("dtb:         %s\n", b.Path)
	}
	p("model:       %s\n", b.Model)
	p("compatible:  %s\n", strings.Join(b.Compatible, ", "))
	p("board:       %s\n", b.Label)
	if b.Panel.Valid() {
		lw, lh := b.Panel.Landscape()
		p("panel:       %dx%d native, %dx%d landscape (from %s)\n",
			b.Panel.Width, b.Panel.Height, lw, lh, b.Panel.Source)
	} else {
		p("panel:       not described\n")
	}
	if b.Rotation.Present {
		p("rotation:    %d (flip supported=%t h=%t v=%t)\n",
			b.Rotation.Degrees, b.Rotation.FlipSupported, b.Rotation.HFlip, b.Rotation.VFlip)
	} else {
		p("rotation:    not described\n")
	}
	for i, fb := range b.Framebuffers {
		p("fb%d:         %s %dx%d virt %dx%d %dbpp enabled=%t", i, fb.Name,
			fb.Width, fb.Height, fb.VirtualWidth, fb.VirtualHeight, fb.BitsPerPixel, fb.Enabled)
		if fb.Static {
			p(" static@0x%08x+0x%x", fb.PhysAddr, fb.PhysSize)
		}
		p("\n")
	}
	if fb := b.BootFramebuffer; fb != nil {
		p("boot-fb0:    %dx%d %dbpp", fb.Width, fb.Height, fb.BitsPerPixel)
		if fb.Static {
			p(" static@0x%08x+0x%x header 0x%x", fb.PhysAddr, fb.PhysSize, fb.HeaderSize)
		}
		p("\n")
	}
	if b.PathPrefix != "" {
		p("files:       %s/", b.PathPrefix)
		roles := make([]string, 0, len(b.Files))
		for r := range b.Files {
			roles = append(roles, r)
		}
		sort.Strings(roles)
		for _, r := range roles {
			p(" %s=%s", r, b.Files[r])
		}
		p("\n")
	}
	return s.String()
}
