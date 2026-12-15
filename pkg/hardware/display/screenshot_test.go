package display

import (
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestScreenshotContent(t *testing.T) {
	dir := t.TempDir()
	buf := []uint16{0xF800, 0x07E0, 0x001F, 0xFFFF}
	if err := saveScreenshot(buf, 2, 2, dir); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "0001.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][3]uint32{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {255, 255, 255}} {
		r, g, b, a := img.At(i%2, i/2).RGBA()
		if r>>8 != want[0] || g>>8 != want[1] || b>>8 != want[2] || a>>8 != 255 {
			t.Errorf("pixel %d = %d %d %d %d", i, r>>8, g>>8, b>>8, a>>8)
		}
	}
	if err := saveScreenshot(buf, 3, 3, dir); err == nil {
		t.Error("a buffer of the wrong size must be refused")
	}
}

// Screenshots taken together must never overwrite each other.
func TestScreenshotNamesAreUnique(t *testing.T) {
	dir := t.TempDir()
	buf := make([]uint16, 16)
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := saveScreenshot(buf, 4, 4, dir); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	if len(files) != 12 {
		t.Errorf("%d screenshots saved, want 12", len(files))
	}
}
