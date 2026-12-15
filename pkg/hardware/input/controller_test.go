package input

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Maheshivara/gofroggy/pkg/hardware/input/mapping"
)

// fakeController reads its state from a file instead of cubevol memory.
func fakeController(t *testing.T, regions ...uint16) (*InputController, func(i int, v uint16)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mem")
	data := make([]byte, 16*len(regions))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := &InputController{mem: f}
	for i := range regions {
		in.addrs = append(in.addrs, int64(i*16))
	}
	in.setMapping(mapping.DefaultInputMapping)
	set := func(i int, v uint16) {
		if _, err := f.WriteAt([]byte{byte(v), byte(v >> 8)}, int64(i*16)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = in.Close() })
	return in, set
}

func TestButtonsFollowTheSharedMemory(t *testing.T) {
	in, set := fakeController(t, 0, 0)

	in.Update()
	if in.IsPressed(mapping.A) {
		t.Fatal("nothing is pressed yet")
	}

	set(1, uint16(mapping.FOURTEEN)) // A, in the second region
	in.Update()
	if !in.IsPressed(mapping.A) || !in.IsJustPressed(mapping.A) || in.IsPressed(mapping.B) {
		t.Fatal("A must be down, and only A")
	}

	in.Update()
	if !in.IsPressed(mapping.A) || in.IsJustPressed(mapping.A) {
		t.Fatal("held is not just pressed")
	}

	set(1, 0)
	in.Update()
	if in.IsPressed(mapping.A) || !in.IsJustReleased(mapping.A) {
		t.Fatal("A was released")
	}
}

func TestRegionsAreCombined(t *testing.T) {
	in, set := fakeController(t, 0, 0)
	set(0, uint16(mapping.ONE))
	set(1, uint16(mapping.FOUR))
	in.Update()
	if !in.IsPressed(mapping.SELECT) || !in.IsPressed(mapping.START) {
		t.Fatal("SELECT in one region and START in another must both register")
	}
}

func TestRemap(t *testing.T) {
	in, set := fakeController(t, 0)
	if err := in.Remap(nil); err == nil {
		t.Error("nil mapping accepted")
	}
	if err := in.Remap(&mapping.InputMapping{}); err == nil {
		t.Error("empty mapping accepted")
	}

	custom := *mapping.DefaultInputMapping
	custom.BtnA = mapping.TWO
	if err := in.Remap(&custom); err != nil {
		t.Fatal(err)
	}
	set(0, uint16(mapping.TWO))
	in.Update()
	if !in.IsPressed(mapping.A) {
		t.Error("remapped A must follow bit TWO")
	}
	if in.IsPressed(mapping.InputButton(200)) {
		t.Error("an unknown button is never pressed")
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	in, _ := fakeController(t, 0)
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	in.Update() // must not panic after Close
}

func TestButtonNames(t *testing.T) {
	if mapping.A.String() != "A" || mapping.SELECT.String() != "SELECT" || mapping.InputButton(99).String() != "UNKNOWN" {
		t.Error("names wrong")
	}
	if len(mapping.Buttons()) != mapping.ButtonCount {
		t.Error("Buttons() incomplete")
	}
}

func TestParseSharedRegions(t *testing.T) {
	maps := `00400000-00401000 r-xp 00000000 08:01 1 /usr/bin/cubevol
2aaa8000-2aaa9000 rw-s 00000000 00:05 2 /dev/shm/rw-s-looks-like-flags
2aaaa000-2aaab000 rw-s 00000000 00:05 3 /dev/shm/state
7fff0000-7fff8000 rw-p 00000000 00:00 0 [stack]
`
	got, err := parseSharedRegions(strings.NewReader(maps))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 0x2aaa8000 || got[1] != 0x2aaaa000 {
		t.Errorf("regions = %#x", got)
	}
	if _, err := parseSharedRegions(strings.NewReader("00400000-00401000 r-xp 0 0 0\n")); err == nil {
		t.Error("no shared region must be an error")
	}
}
