package display

import "testing"

func TestParsers(t *testing.T) {
	backends := map[string]Backend{"": BackendAuto, "AUTO": BackendAuto, "fb": BackendFB, "Drive": BackendDrive}
	for in, want := range backends {
		if got, err := ParseBackend(in); err != nil || got != want {
			t.Errorf("ParseBackend(%q) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"bridge", "ge", "direct"} {
		if _, err := ParseBackend(bad); err == nil {
			t.Errorf("backend %q must be rejected", bad)
		}
	}

	for in, want := range map[string]Layer{"": LayerFB0, "fb0": LayerFB0, "FB1": LayerFB1} {
		if got, err := ParseLayer(in); err != nil || got != want {
			t.Errorf("ParseLayer(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseLayer("fb2"); err == nil {
		t.Error("fb2 must be rejected")
	}

	for in, want := range map[string]ScalingMode{"": ScalingCenter, "fit": ScalingFit, "Stretch": ScalingStretch, "letterbox": ScalingFit} {
		if got, err := ParseScalingMode(in); err != nil || got != want {
			t.Errorf("ParseScalingMode(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseScalingMode("zoom"); err == nil {
		t.Error("zoom must be rejected")
	}

	for in, want := range map[string]Rotation{"": RotationNone, "auto": RotationNone, "c0": RotationC0, "90": RotationC90, "C270": RotationC270} {
		got, err := ParseRotation(in)
		if err != nil || got != want {
			t.Errorf("ParseRotation(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseRotation("45"); err == nil {
		t.Error("45 must be rejected")
	}
	for r, deg := range map[Rotation]int{RotationNone: 0, RotationC0: 0, RotationC90: 90, RotationC180: 180, RotationC270: 270} {
		if r.Degrees() != deg {
			t.Errorf("%v.Degrees() = %d, want %d", r, r.Degrees(), deg)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	ok := []Config{
		{},
		{Backend: BackendFB, Layer: LayerFB1},
		{Layer: LayerFB1, Enhance: NeutralFBEnhance()},
		{HideSystemOSD: true},
	}
	for i, c := range ok {
		if err := c.validate(); err != nil {
			t.Errorf("config %d: %v", i, err)
		}
	}

	bad := map[string]Config{
		"layer out of range":   {Layer: 5},
		"backend out of range": {Backend: 9},
		"drive on fb1":         {Backend: BackendDrive, Layer: LayerFB1},
		"osd on fb1":           {Layer: LayerFB1, HideSystemOSD: true},
		"enhance out of range": {Enhance: &FBEnhance{Sharpness: 11}},
	}
	for name, c := range bad {
		if c.validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestNewDisplayControllerRejectsBadConfig(t *testing.T) {
	if _, err := NewDisplayController(Config{Layer: LayerFB1, HideSystemOSD: true}); err == nil {
		t.Error("invalid config must fail before touching the device")
	}
}
