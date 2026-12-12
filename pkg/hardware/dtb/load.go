package dtb

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// DefaultPath is where the firmware keeps its device tree on the SD card.
	DefaultPath = "/mnt/sdcard/cubegm/dtb.bin"

	// DefaultFileName is the device tree's file name inside its folder.
	DefaultFileName = "dtb.bin"

	// EnvVar overrides the location when Config.DTBPath is empty.
	EnvVar = "GOFROGGY_DTB"
)

// ResolvePath returns the device tree location to use: the override if given,
// else $GOFROGGY_DTB, else DefaultPath. explicit is true when the location
// was asked for, which callers should treat as "fail loudly if unusable".
func ResolvePath(override string) (path string, explicit bool) {
	if override != "" {
		return override, true
	}
	if env := os.Getenv(EnvVar); env != "" {
		return env, true
	}
	return DefaultPath, false
}

// ReadBoard loads and decodes a device tree file. A directory is accepted and
// means "dtb.bin inside it". The error wraps the os error, so
// errors.Is(err, fs.ErrNotExist) works.
func ReadBoard(path string) (*Board, error) {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		path = filepath.Join(path, DefaultFileName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read device tree: %w", err)
	}
	b, err := ParseBoard(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	b.Path = path
	return b, nil
}

// Dir returns the folder the tree was loaded from, which is where the vendor
// driver and helper executables sit. It is empty when the board was not read
// from a file.
func (b *Board) Dir() string {
	if b == nil || b.Path == "" {
		return ""
	}
	return filepath.Dir(b.Path)
}
