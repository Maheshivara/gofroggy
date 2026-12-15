package text

import "testing"

func TestLoadFontBuiltIn(t *testing.T) {
	f, err := LoadFont("", 16)
	if err != nil || f == nil {
		t.Fatalf("built-in font: %v %v", f, err)
	}
	if w, h := f.MeasureText("AB"); w <= 0 || h <= 0 {
		t.Errorf("MeasureText = %d x %d", w, h)
	}
	if a, d := f.GetMetrics(); a+d <= 0 {
		t.Errorf("GetMetrics = %d %d", a, d)
	}
}

func TestLoadFontMissingFileStillGivesAFont(t *testing.T) {
	f, err := LoadFont("/does/not/exist.ttf", 16)
	if err == nil {
		t.Error("a missing file is an error")
	}
	if f == nil {
		t.Fatal("the fallback font must not be nil")
	}
	if w, _ := f.MeasureText("A"); w <= 0 {
		t.Error("the fallback font must measure text")
	}
}
