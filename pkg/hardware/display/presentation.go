package display

import "fmt"

// presentation places the render inside the panel: it is centered, fitted or
// stretched, and the coordinates of every panel column and row are worked out
// once so that partial updates never divide per pixel.
type presentation struct {
	mode             ScalingMode
	width, height    int
	x, y             int
	activeW, activeH int
	centered         bool
	scaled           bool
	color            uint16
	xmap, ymap       []int // panel column or row -> render column or row, -1 on a bar
}

// newPresentation places a sw x sh render in a panelW x panelH panel.
func newPresentation(cfg Config, sw, sh, panelW, panelH int) presentation {
	p := presentation{width: panelW, height: panelH, color: cfg.BackgroundColor, mode: cfg.Scaling}
	p.activeW, p.activeH = panelW, panelH
	switch cfg.Scaling {
	case ScalingCenter:
		p.activeW, p.activeH = sw, sh
	case ScalingFit:
		// Integer arithmetic keeps the aspect ratio free of rounding drift.
		if int64(sw)*int64(panelH) > int64(sh)*int64(panelW) {
			p.activeH = max(1, int(int64(panelW)*int64(sh)/int64(sw)))
		} else {
			p.activeW = max(1, int(int64(panelH)*int64(sw)/int64(sh)))
		}
	}
	p.x = (panelW - p.activeW) / 2
	p.y = (panelH - p.activeH) / 2
	p.centered = p.activeW != panelW || p.activeH != panelH
	p.scaled = sw != p.activeW || sh != p.activeH
	p.xmap = make([]int, panelW)
	p.ymap = make([]int, panelH)
	for x := range p.xmap {
		p.xmap[x] = -1
		if x >= p.x && x < p.x+p.activeW {
			p.xmap[x] = (x - p.x) * sw / p.activeW
		}
	}
	for y := range p.ymap {
		p.ymap[y] = -1
		if y >= p.y && y < p.y+p.activeH {
			p.ymap[y] = (y - p.y) * sh / p.activeH
		}
	}
	return p
}

// compose copies the damaged part of src (sw x sh) into dst, the panel-sized
// image, with nearest-neighbor scaling. The first call also paints the bars.
func (p presentation) compose(dst, src []uint16, sw, sh int, dm damage, first bool) (damage, error) {
	if len(src) != sw*sh || len(dst) != p.width*p.height {
		return noDamage, fmt.Errorf("invalid presentation buffers: source %d/%d, output %d/%d", len(src), sw*sh, len(dst), p.width*p.height)
	}
	if !first && dm.empty() {
		return noDamage, nil
	}
	if first {
		dm = damage{0, sh - 1, 0, sw - 1}
		if p.centered {
			fillPixels(dst, p.color)
		}
	}
	if !p.scaled {
		width := dm.c1 - dm.c0 + 1
		for y := dm.r0; y <= dm.r1; y++ {
			from := y*sw + dm.c0
			to := (y+p.y)*p.width + p.x + dm.c0
			copy(dst[to:to+width], src[from:from+width])
		}
		if first {
			return damage{0, p.height - 1, 0, p.width - 1}, nil
		}
		return damage{dm.r0 + p.y, dm.r1 + p.y, dm.c0 + p.x, dm.c1 + p.x}, nil
	}

	// Bound the changed destination region without repainting bars.
	x0, x1 := p.width, -1
	for x, sx := range p.xmap {
		if sx >= dm.c0 && sx <= dm.c1 {
			x0 = min(x0, x)
			x1 = x
		}
	}
	y0, y1 := p.height, -1
	for y, sy := range p.ymap {
		if sy >= dm.r0 && sy <= dm.r1 {
			y0 = min(y0, y)
			y1 = y
		}
	}
	if x1 < 0 || y1 < 0 {
		return noDamage, nil
	}
	for y := y0; y <= y1; y++ {
		from := p.ymap[y] * sw
		out := dst[y*p.width:]
		for x := x0; x <= x1; x++ {
			out[x] = src[from+p.xmap[x]]
		}
	}
	if first {
		return damage{0, p.height - 1, 0, p.width - 1}, nil
	}
	return damage{y0, y1, x0, x1}, nil
}

// native reports whether a w x h render is the panel itself.
func (p presentation) native(w, h int) bool {
	return !p.centered && !p.scaled && w == p.width && h == p.height
}
