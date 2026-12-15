package dtb

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// testdata/sf3000.dtb is testdata/sf3000.dts compiled with
// `dtc -I dts -O dtb`: the device tree of an SF3000 (hc1600a@dbC3100v20).
const fixture = "testdata/sf3000.dtb"

func TestSF3000Board(t *testing.T) {
	b, err := ReadBoard(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if b.Model != "Hichip hc16xx" || b.Label != "hc1600a@dbC3100v20" {
		t.Errorf("identity: model=%q label=%q", b.Model, b.Label)
	}
	if len(b.Compatible) != 1 || b.Compatible[0] != "Hichip,1600" {
		t.Errorf("compatible = %q", b.Compatible)
	}

	if !b.Panel.Valid() || b.Panel.Width != 480 || b.Panel.Height != 854 {
		t.Fatalf("panel = %+v, want native 480x854", b.Panel)
	}
	if w, h := b.Panel.Landscape(); w != 854 || h != 480 {
		t.Errorf("landscape = %dx%d, want 854x480", w, h)
	}
	if b.Panel.Source != "/hcrtos/boot-fb0" {
		t.Errorf("panel source = %q, want boot-fb0", b.Panel.Source)
	}

	if r := b.Rotation; !r.Present || r.Degrees != 270 || !r.FlipSupported || r.HFlip || r.VFlip {
		t.Errorf("rotation = %+v", r)
	}

	if len(b.Framebuffers) != 2 {
		t.Fatalf("framebuffers = %d, want 2", len(b.Framebuffers))
	}
	fb0 := b.Framebuffer(0)
	if !fb0.Static || fb0.PhysAddr != 0x0af91e50 || fb0.PhysSize != 0xe11000 || fb0.HeaderSize != 0x1000 {
		t.Errorf("fb0 = %+v", fb0)
	}
	if !b.HasOSD() {
		t.Error("HasOSD = false, fb1 is enabled")
	}
	if fb1 := b.Framebuffer(1); fb1.Width != 480 || fb1.Height != 854 {
		t.Errorf("fb1 = %+v", fb1)
	}
	if b.Framebuffer(2) != nil {
		t.Error("Framebuffer(2) should be nil")
	}

	// 0x0af92000 is the smem_start the kernel reports on the device.
	boot := b.BootFramebuffer
	if boot == nil {
		t.Fatal("no boot framebuffer")
	}
	if got := boot.PageBases(); len(got) != 1 || got[0] != 0x0af92000 {
		t.Errorf("PageBases = %#x, want [0xaf92000]", got)
	}

	if b.PathPrefix != "cubegm" || b.File("dtb") != "dtb.bin" || b.File("linux") != "vmlinux.uImage" {
		t.Errorf("files: prefix=%q files=%v", b.PathPrefix, b.Files)
	}
	if b.Dir() != "testdata" {
		t.Errorf("Dir = %q", b.Dir())
	}
}

func TestFindAndAccessors(t *testing.T) {
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}

	// Base-name match and exact match.
	if n := tree.Find("/soc/usb"); n == nil || n.Name != "usb@18844000" {
		t.Errorf("/soc/usb -> %v", n)
	}
	if n := tree.Find("/soc/usb@18850000"); n == nil || n.Int("index_num", -1) != 1 {
		t.Errorf("/soc/usb@18850000 -> %v", n)
	}
	if got := tree.Find("/soc").ChildrenNamed("usb"); len(got) != 2 {
		t.Errorf("usb nodes = %d, want 2", len(got))
	}
	if tree.Find("/nope/never") != nil {
		t.Error("missing path should be nil")
	}

	// Strings, string lists, booleans, byte arrays.
	mmc := tree.Find("/soc/mmc")
	if got, _ := mmc.Strings("clock-names"); len(got) != 2 || got[0] != "biu" || got[1] != "ciu" {
		t.Errorf("clock-names = %q", got)
	}
	if !mmc.Has("broken-cd") || mmc.Has("nonexistent") {
		t.Error("Has() wrong")
	}
	if cells, _ := mmc.Cells("clock-freq-min-max"); len(cells) != 2 || cells[1] != 0x1312d00 {
		t.Errorf("clock-freq-min-max = %v", cells)
	}
	if b, ok := tree.Find("/soc/clocks/base_clk/cpu_clk").Bytes("width"); !ok || len(b) != 1 || b[0] != 3 {
		t.Errorf("width bytes = %v", b)
	}

	// Status handling.
	if !tree.Find("/hcrtos/rotate").Enabled() || tree.Find("/hcrtos/hdmi").Enabled() {
		t.Error("Enabled() wrong for rotate/hdmi")
	}
	var nilNode *Node
	if nilNode.Enabled() || nilNode.Has("x") || nilNode.Child("x") != nil {
		t.Error("nil node must be safe")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := Parse(nil); !errors.Is(err, ErrBadMagic) {
		t.Errorf("nil: %v", err)
	}
	if _, err := Parse([]byte("not a dtb at all, just text....")); !errors.Is(err, ErrBadMagic) {
		t.Errorf("text: %v", err)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}

	// No truncation of a valid blob may panic or succeed.
	for _, n := range []int{4, 20, 39, 40, 100, len(data) / 2, len(data) - 1} {
		if _, err := Parse(data[:n]); err == nil {
			t.Errorf("Parse(%d bytes) succeeded", n)
		}
	}

	// Flipping any single byte must never panic.
	for i := 0; i < len(data); i += 7 {
		c := append([]byte(nil), data...)
		c[i] ^= 0xff
		_, _ = Parse(c)
	}

	old := append([]byte(nil), data...)
	binary.BigEndian.PutUint32(old[20:], 3) // version 3
	if _, err := Parse(old); !errors.Is(err, ErrUnsupported) {
		t.Errorf("old version: %v", err)
	}
}

func TestResolvePathAndReadBoard(t *testing.T) {
	t.Setenv(EnvVar, "")
	if p, explicit := ResolvePath(""); p != DefaultPath || explicit {
		t.Errorf("default = %q, %v", p, explicit)
	}
	t.Setenv(EnvVar, "/tmp/from-env.bin")
	if p, explicit := ResolvePath(""); p != "/tmp/from-env.bin" || !explicit {
		t.Errorf("env = %q, %v", p, explicit)
	}
	if p, explicit := ResolvePath("/tmp/arg.bin"); p != "/tmp/arg.bin" || !explicit {
		t.Errorf("arg must beat env: %q, %v", p, explicit)
	}

	// A directory means dtb.bin inside it.
	dir := t.TempDir()
	data, _ := os.ReadFile(fixture)
	if err := os.WriteFile(filepath.Join(dir, DefaultFileName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := ReadBoard(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.Path != filepath.Join(dir, DefaultFileName) || b.Dir() != dir {
		t.Errorf("Path=%q Dir=%q", b.Path, b.Dir())
	}

	if _, err := ReadBoard(filepath.Join(dir, "missing.bin")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	var nilBoard *Board
	if nilBoard.Dir() != "" || nilBoard.File("dtb") != "" || nilBoard.HasOSD() {
		t.Error("nil board must be safe")
	}
}

// A tree without any of the SF3000 nodes yields an empty, usable Board.
func TestMinimalTree(t *testing.T) {
	// header(40) + struct: BEGIN "" END_NODE END
	structs := []byte{0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 9}
	blob := make([]byte, 40+len(structs))
	be := binary.BigEndian
	be.PutUint32(blob[0:], fdtMagic)
	be.PutUint32(blob[4:], uint32(len(blob)))
	be.PutUint32(blob[8:], 40)
	be.PutUint32(blob[12:], uint32(len(blob)))
	be.PutUint32(blob[20:], 17)
	be.PutUint32(blob[24:], 16)
	be.PutUint32(blob[36:], uint32(len(structs)))
	copy(blob[40:], structs)

	b, err := ParseBoard(blob)
	if err != nil {
		t.Fatal(err)
	}
	if b.Panel.Valid() || b.Rotation.Present || b.HasOSD() || b.BootFramebuffer != nil {
		t.Errorf("empty tree gave data: %+v", b)
	}
	if b.Describe() == "" {
		t.Error("Describe empty")
	}
}

// boot-fb0 decides the panel size even when the display timing says otherwise,
// and the timing is used only when there is no boot framebuffer.
func TestPanelSourcePriority(t *testing.T) {
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	timing := tree.Find("/hcrtos/de-engine/VPInitInfo/rgb-cfg/timing-para")
	for i, p := range timing.Props {
		if p.Name == "h-active-len" {
			binary.BigEndian.PutUint32(timing.Props[i].Value, 800)
		}
	}
	if p := findPanel(tree); p.Width != 480 || p.Height != 854 || p.Source != "/hcrtos/boot-fb0" {
		t.Errorf("boot-fb0 must win: %+v", p)
	}

	hcrtos := tree.Find("/hcrtos")
	for i, c := range hcrtos.Children {
		if c.Name == "boot-fb0" {
			hcrtos.Children = append(hcrtos.Children[:i], hcrtos.Children[i+1:]...)
			break
		}
	}
	if p := findPanel(tree); p.Width != 800 || p.Height != 854 {
		t.Errorf("timing fallback: %+v", p)
	}
}
