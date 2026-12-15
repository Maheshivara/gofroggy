package display

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Expansion of 5 and 6 bit color channels to 8 bits.
var (
	expand5 = expandTable(31)
	expand6 = expandTable(63)
)

func expandTable(top int) []uint8 {
	t := make([]uint8, top+1)
	for i := range t {
		t[i] = uint8(i * 255 / top)
	}
	return t
}

// saveScreenshot writes buf (w x h RGB565) as the next NNNN.png in dir.
func saveScreenshot(buf []uint16, w, h int, dir string) (err error) {
	if len(buf) != w*h {
		return fmt.Errorf("screenshot: buffer has %d pixels, want %dx%d", len(buf), w, h)
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, p := range buf {
		o := i * 4
		img.Pix[o+0] = expand5[p>>11&0x1f]
		img.Pix[o+1] = expand6[p>>5&0x3f]
		img.Pix[o+2] = expand5[p&0x1f]
		img.Pix[o+3] = 0xff
	}

	file, err := createNumbered(dir)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := file.Close(); err == nil {
			err = cerr
		}
	}()

	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(file, img); err != nil {
		return fmt.Errorf("encode png: %w", err)
	}
	return nil
}

// createNumbered creates the next free NNNN.png in dir. The file is created
// exclusively, so two screenshots taken together never share a name.
func createNumbered(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create screenshot directory: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read screenshot directory: %w", err)
	}

	count := 0
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			count++
		}
	}
	for i := count + 1; ; i++ {
		path := filepath.Join(dir, fmt.Sprintf("%04d.png", i))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("create screenshot: %w", err)
		}
	}
}
