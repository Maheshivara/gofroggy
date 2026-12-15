package display

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

const (
	driverFile    = "driver_sf3000.so"
	systemDriver  = "/usr/lib/driver.so"
	deviceEnvFile = "/tmp/tfdevice.env"
)

// stockDriver returns the driver the stock software announces, through
// $TF_DRIVER or the TF_DRIVER= line of /tmp/tfdevice.env, or "".
func stockDriver() string {
	if p := os.Getenv("TF_DRIVER"); p != "" {
		return p
	}
	f, err := os.Open(deviceEnvFile)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "TF_DRIVER="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// resolveDriverPath finds the vendor driver library: cfg.DriverPath, the stock
// software's driver, /usr/lib/driver.so, then driver_sf3000.so in the vendor
// folders. When nothing exists it names the first vendor folder, so that the
// load error points somewhere useful.
func resolveDriverPath(cfg Config, b *dtb.Board) string {
	if cfg.DriverPath != "" {
		return cfg.DriverPath
	}

	var candidates []string
	if p := stockDriver(); p != "" {
		candidates = append(candidates, p)
	}
	candidates = append(candidates, systemDriver)
	dirs := vendorDirs(b)
	for _, d := range dirs {
		candidates = append(candidates, filepath.Join(d, driverFile))
	}

	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return filepath.Join(dirs[0], driverFile)
}
