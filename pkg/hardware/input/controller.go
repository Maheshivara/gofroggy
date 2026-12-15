// Package input reads the device buttons.
//
// The buttons are handled by the stock "cubevol" process, which keeps their
// state in shared memory. The controller reads that memory through
// /proc/<pid>/mem, so it needs no driver and no root-only device, only the
// stock software running.
package input

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

const cubevolProcess = "cubevol"

// InputController reads the device buttons from the cubevol process.
type InputController struct {
	mem   *os.File
	addrs []int64

	masks [mapping.ButtonCount]uint16 // raw state bit of each button
	state uint16
	last  uint16
}

// NewInputController attaches to cubevol. A nil or invalid m selects
// mapping.DefaultInputMapping.
func NewInputController(m *mapping.InputMapping) (*InputController, error) {
	pid, err := findProcess(cubevolProcess)
	if err != nil {
		return nil, err
	}
	addrs, err := sharedRegions(pid)
	if err != nil {
		return nil, err
	}
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		return nil, fmt.Errorf("open memory of %s: %w", cubevolProcess, err)
	}

	in := &InputController{mem: mem, addrs: addrs}
	if m == nil || m.Validate() != nil {
		m = mapping.DefaultInputMapping
	}
	in.setMapping(m)
	return in, nil
}

func (in *InputController) setMapping(m *mapping.InputMapping) {
	for b, mask := range m.GetButtonMap() {
		in.masks[b] = uint16(mask)
	}
}

// Remap replaces the button mapping. It returns an error if m is nil or
// invalid.
func (in *InputController) Remap(m *mapping.InputMapping) error {
	if m == nil {
		return fmt.Errorf("input mapping is nil")
	}
	if err := m.Validate(); err != nil {
		return err
	}
	in.setMapping(m)
	return nil
}

// Update reads the button state. Call it once per frame.
func (in *InputController) Update() {
	in.last = in.state
	if in.mem == nil {
		return
	}

	var state uint16
	var raw [2]byte
	for _, addr := range in.addrs {
		if _, err := in.mem.ReadAt(raw[:], addr); err == nil {
			state |= binary.LittleEndian.Uint16(raw[:])
		}
	}
	in.state = state
}

func (in *InputController) mask(b mapping.InputButton) uint16 {
	if int(b) >= mapping.ButtonCount {
		return 0
	}
	return in.masks[b]
}

// IsPressed reports whether b is held, as of the last Update.
func (in *InputController) IsPressed(b mapping.InputButton) bool {
	return in.state&in.mask(b) != 0
}

// IsJustPressed reports whether b went down since the previous Update.
func (in *InputController) IsJustPressed(b mapping.InputButton) bool {
	m := in.mask(b)
	return in.state&m != 0 && in.last&m == 0
}

// IsJustReleased reports whether b went up since the previous Update.
func (in *InputController) IsJustReleased(b mapping.InputButton) bool {
	m := in.mask(b)
	return in.state&m == 0 && in.last&m != 0
}

// Close releases the handle. Calling it twice is safe.
func (in *InputController) Close() error {
	if in.mem == nil {
		return nil
	}
	err := in.mem.Close()
	in.mem = nil
	return err
}

// findProcess returns the PID of the first process whose command line
// contains name.
func findProcess(name string) (int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err == nil && strings.Contains(string(cmdline), name) {
			return pid, nil
		}
	}
	return 0, fmt.Errorf("%s process not found", name)
}

// sharedRegions returns the start of every shared read-write ("rw-s") memory
// region of pid. One of them holds the button state; the controller combines
// them all.
func sharedRegions(pid int) ([]int64, error) {
	f, err := os.Open(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return parseSharedRegions(f)
}

func parseSharedRegions(r io.Reader) ([]int64, error) {
	var addrs []int64
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		// Line format: "start-end perms offset dev inode path".
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || fields[1] != "rw-s" {
			continue
		}
		start, _, ok := strings.Cut(fields[0], "-")
		if !ok {
			continue
		}
		if a, err := strconv.ParseUint(start, 16, 32); err == nil {
			addrs = append(addrs, int64(a))
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read memory map: %w", err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("no shared memory regions found in %s", cubevolProcess)
	}
	return addrs, nil
}
