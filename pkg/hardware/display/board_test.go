package display

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

func TestLoadBoardPolicy(t *testing.T) {
	t.Setenv(dtb.EnvVar, "")

	b, err := loadBoard(Config{DTBPath: sf3000DTB})
	if err != nil || b == nil || b.Label != "hc1600a@dbC3100v20" {
		t.Fatalf("explicit: %v %v", b, err)
	}

	t.Setenv(dtb.EnvVar, sf3000DTB)
	if b, err := loadBoard(Config{}); err != nil || b == nil {
		t.Fatalf("env: %v %v", b, err)
	}

	pre := &dtb.Board{Model: "preloaded"}
	if b, err := loadBoard(Config{Board: pre, DTBPath: "/does/not/exist"}); err != nil || b != pre {
		t.Fatalf("preloaded: %v %v", b, err)
	}

	t.Setenv(dtb.EnvVar, "")
	if _, err := loadBoard(Config{DTBPath: "/does/not/exist.bin"}); err == nil {
		t.Error("missing explicit path must fail")
	}
	bad := filepath.Join(t.TempDir(), "dtb.bin")
	if err := os.WriteFile(bad, []byte("garbage garbage garbage garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadBoard(Config{DTBPath: bad}); err == nil {
		t.Error("corrupt explicit path must fail")
	}

	if _, err := os.Stat(dtb.DefaultPath); os.IsNotExist(err) {
		if b, err := loadBoard(Config{}); b != nil || err != nil {
			t.Errorf("absent default: %v %v", b, err)
		}
	}
}

func TestPanelFromBoard(t *testing.T) {
	b := sf3000(t)
	if w, h, ok := panelNative(b); !ok || w != 480 || h != 854 {
		t.Errorf("native = %d %d %v", w, h, ok)
	}
	if w, h, ok := panelLandscape(b); !ok || w != 854 || h != 480 {
		t.Errorf("landscape = %d %d %v", w, h, ok)
	}
	if _, _, ok := panelLandscape(nil); ok {
		t.Error("no board has no panel")
	}
}

func TestVendorFilesAreFoundNextToTheDTB(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(sf3000DTB)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"dtb.bin": data, driverFile: {1}} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := dtb.ReadBoard(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("TF_DRIVER", "")
	if !fileExists(systemDriver) && !fileExists(deviceEnvFile) {
		if got := resolveDriverPath(Config{}, b); got != filepath.Join(dir, driverFile) {
			t.Errorf("driver = %q", got)
		}
	}
	if got := resolveDriverPath(Config{DriverPath: "/x/y.so"}, b); got != "/x/y.so" {
		t.Errorf("explicit driver = %q", got)
	}
	t.Setenv("TF_DRIVER", filepath.Join(dir, driverFile))
	if got := resolveDriverPath(Config{}, nil); got != filepath.Join(dir, driverFile) {
		t.Errorf("TF_DRIVER ignored: %q", got)
	}
	if dirs := vendorDirs(nil); len(dirs) != 1 || dirs[0] != stockVendorDir {
		t.Errorf("vendorDirs(nil) = %v", dirs)
	}
}

func TestFBRefusesAnOverlayThatTheTreeLacks(t *testing.T) {
	noFB1 := &dtb.Board{Path: "x", Framebuffers: []dtb.Framebuffer{{Enabled: true}}}
	if _, err := NewFBDisplayController(Config{Layer: LayerFB1, Board: noFB1}); err == nil {
		t.Error("a device tree without fb1 must be refused")
	}
}
