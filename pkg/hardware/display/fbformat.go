package display

import "fmt"

// fbPixelTable returns the RGB565 to framebuffer pixel table of a 32 bit mode
// with 8 bit channels, or nil when the mode is RGB565 itself.
func fbPixelTable(v *fbVarScreeninfo) ([]uint32, error) {
	if v.BitsPerPixel == 16 &&
		v.Red.Offset == 11 && v.Red.Length == 5 &&
		v.Green.Offset == 5 && v.Green.Length == 6 &&
		v.Blue.Offset == 0 && v.Blue.Length == 5 &&
		v.Transp.Length == 0 {
		return nil, nil
	}

	unsupported := fmt.Errorf("unsupported framebuffer mode: bpp=%d R=%v G=%v B=%v A=%v",
		v.BitsPerPixel, v.Red, v.Green, v.Blue, v.Transp)
	if v.BitsPerPixel != 32 {
		return nil, unsupported
	}
	mask := func(f fbBitfield, length uint32) (uint32, bool) {
		if f.Length != length || f.Offset+length > 32 {
			return 0, false
		}
		return (1<<length - 1) << f.Offset, true
	}
	r, okR := mask(v.Red, 8)
	g, okG := mask(v.Green, 8)
	b, okB := mask(v.Blue, 8)
	if !okR || !okG || !okB || r&g != 0 || r&b != 0 || g&b != 0 {
		return nil, unsupported
	}
	var a uint32
	if v.Transp.Length > 0 {
		var ok bool
		if a, ok = mask(v.Transp, v.Transp.Length); !ok || a&(r|g|b) != 0 {
			return nil, unsupported
		}
	}

	table := make([]uint32, 1<<16)
	for c := range table {
		r5, g6, b5 := uint32(c>>11)&31, uint32(c>>5)&63, uint32(c)&31
		table[c] = (r5<<3|r5>>2)<<v.Red.Offset |
			(g6<<2|g6>>4)<<v.Green.Offset |
			(b5<<3|b5>>2)<<v.Blue.Offset |
			a
	}
	return table, nil
}
