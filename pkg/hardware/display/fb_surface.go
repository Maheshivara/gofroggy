package display

// raster turns the logical frame into the physical framebuffer image: it
// rotates it, places it on the panel and keeps the result in surface, so that
// showing a frame is a plain copy.
//
// For every physical pixel the maps give the logical pixel it shows, so no
// rotation or division happens per frame. The inverse spans give, for every
// logical row and column, the physical pixels that show it, which turns a
// damaged logical rectangle into a physical one.
type raster struct {
	xres, yres int // physical size
	rot        int // clockwise degrees: 0, 90, 180 or 270

	xmap   []int32 // physical x -> offset of its source pixel inside a row, or of its source row
	ystart []int32 // physical y -> start of its source row, or its source column
	invX   []fbSpan
	invY   []fbSpan

	surface []uint16 // the rotated image, xres x yres

	surfaceReady   bool
	surfaceSync    bool   // Clear or raw writes need the final pixels reconciled
	rawAccess      bool   // Buffer or SetBuffer were used
	surfaceTouched damage // helper writes since the last Update
}

// fbSpan is the inclusive range of physical pixels a logical row or column
// covers. It is empty when nothing shows it, which happens when the render is
// larger than the physical size.
type fbSpan struct{ lo, hi int }

var noSpan = fbSpan{0, -1}

func (s fbSpan) empty() bool { return s.hi < s.lo }

func (s fbSpan) extend(v int) fbSpan {
	if s.empty() {
		return fbSpan{v, v}
	}
	return fbSpan{min(s.lo, v), max(s.hi, v)}
}

// rotated reports whether physical x runs along the logical y axis.
func (r *raster) rotated() bool { return r.rot == 90 || r.rot == 270 }

// fbSampleCenter maps the center of destination pixel i to a source pixel,
// which avoids the one-sided bias of mapping the pixel's edge.
func fbSampleCenter(i, source, destination int) int {
	return int((int64(2*i+1) * int64(source)) / (2 * int64(destination)))
}

// initMaps builds the maps from the rotation and the presentation. A source of
// -1 is a bar.
func (d *FBDisplayController) initMaps() {
	p := d.presentation
	d.xmap = make([]int32, d.xres)
	d.ystart = make([]int32, d.yres)
	srcX := make([]int32, d.xres)
	srcY := make([]int32, d.yres)

	// panelPos is the panel coordinate that physical pixel i shows along an
	// axis of the given panel size.
	panelPos := func(i, panelSize, physSize int, flip bool) int {
		c := fbSampleCenter(i, panelSize, physSize)
		if flip {
			c = panelSize - 1 - c
		}
		return c
	}

	for x := range d.xres {
		var s int32
		if d.rotated() {
			s = int32(p.ymap[panelPos(x, p.height, d.xres, d.rot == 90)])
			d.xmap[x] = s
			if s >= 0 {
				d.xmap[x] = s * int32(d.w)
			}
		} else {
			s = int32(p.xmap[panelPos(x, p.width, d.xres, d.rot == 180)])
			d.xmap[x] = s
		}
		srcX[x] = s
	}
	for y := range d.yres {
		var s int32
		if d.rotated() {
			s = int32(p.xmap[panelPos(y, p.width, d.yres, d.rot == 270)])
			d.ystart[y] = s
		} else {
			s = int32(p.ymap[panelPos(y, p.height, d.yres, d.rot == 180)])
			d.ystart[y] = s
			if s >= 0 {
				d.ystart[y] = s * int32(d.w)
			}
		}
		srcY[y] = s
	}

	d.initInverse(srcX, srcY)
}

// initInverse builds the spans from the logical pixel each physical column and
// row shows, and allocates the surface.
func (d *FBDisplayController) initInverse(srcX, srcY []int32) {
	d.surface = make([]uint16, d.xres*d.yres)
	d.invX = make([]fbSpan, d.w)
	d.invY = make([]fbSpan, d.h)
	for i := range d.invX {
		d.invX[i] = noSpan
	}
	for i := range d.invY {
		d.invY[i] = noSpan
	}

	// Physical x shows a logical row when rotated, a logical column otherwise.
	xAxis, yAxis := d.invX, d.invY
	if d.rotated() {
		xAxis, yAxis = d.invY, d.invX
	}
	for x, v := range srcX {
		if v >= 0 {
			xAxis[v] = xAxis[v].extend(x)
		}
	}
	for y, v := range srcY {
		if v >= 0 {
			yAxis[v] = yAxis[v].extend(y)
		}
	}
	d.surfaceTouched = noDamage
}

// spanOf joins the spans of logical indices first..last.
func spanOf(spans []fbSpan, first, last int) fbSpan {
	out := noSpan
	for i := max(first, 0); i <= min(last, len(spans)-1); i++ {
		if !spans[i].empty() {
			out = out.extend(spans[i].lo).extend(spans[i].hi)
		}
	}
	return out
}

// physicalDamage maps a damaged logical rectangle to the physical rectangle
// that shows it. It is empty when every pixel of it was dropped by scaling.
func (d *FBDisplayController) physicalDamage(dm damage) damage {
	if dm.empty() {
		return noDamage
	}
	px, py := spanOf(d.invX, dm.c0, dm.c1), spanOf(d.invY, dm.r0, dm.r1)
	if px.empty() || py.empty() {
		return noDamage
	}
	if d.rotated() {
		return damage{px.lo, px.hi, py.lo, py.hi}
	}
	return damage{py.lo, py.hi, px.lo, px.hi}
}

// paintPhysical redraws the physical pixels that show the logical rectangle dm.
func (d *FBDisplayController) paintPhysical(dm damage) {
	phys := d.physicalDamage(dm)
	if phys.empty() {
		return
	}
	for y := phys.r0; y <= phys.r1; y++ {
		row := y * d.xres
		b := d.ystart[y]
		for x := phys.c0; x <= phys.c1; x++ {
			if a := d.xmap[x]; a >= 0 && b >= 0 {
				d.surface[row+x] = d.buf[a+b]
			} else {
				d.surface[row+x] = d.presentation.color
			}
		}
	}
}

// syncSurface brings the surface up to date with the logical frame. The first
// call paints everything; later calls repaint what Clear, raw writes or helper
// writes since the last Update may have changed.
func (d *FBDisplayController) syncSurface(dm damage) {
	if !d.surfaceReady {
		fillPixels(d.surface, d.presentation.color)
		d.paintPhysical(d.fullDamage())
		d.surfaceReady = true
	} else if d.surfaceSync {
		d.paintPhysical(dm.union(d.surfaceTouched))
	}
	d.surfaceSync = false
	d.surfaceTouched = noDamage
}

// SetPixel sets a pixel and updates the surface right away when it is current.
func (d *FBDisplayController) SetPixel(x, y int, color uint16) {
	if x < 0 || y < 0 || x >= d.w || y >= d.h || d.buf[y*d.w+x] == color {
		return
	}
	d.frame.SetPixel(x, y, color)
	d.touch(damage{y, y, x, x})
}

// HLine fills a row segment and updates the surface right away when current.
func (d *FBDisplayController) HLine(x0, x1, y int, color uint16) {
	x0, x1 = max(0, x0), min(d.w-1, x1)
	if y < 0 || y >= d.h || x0 > x1 {
		return
	}
	d.frame.HLine(x0, x1, y, color)
	d.touch(damage{y, y, x0, x1})
}

func (d *FBDisplayController) touch(dm damage) {
	if d.surfaceReady && !d.surfaceSync {
		d.paintPhysical(dm)
		d.surfaceTouched = d.surfaceTouched.union(dm)
	}
}

// Clear fills the frame; the surface is repainted once, at Update.
func (d *FBDisplayController) Clear(color uint16) {
	d.frame.Clear(color)
	d.surfaceSync = true
}

// Buffer returns the frame and starts reconciling raw writes at every Update.
func (d *FBDisplayController) Buffer() []uint16 {
	d.rawAccess = true
	return d.frame.Buffer()
}

// SetBuffer replaces the frame and invalidates the surface.
func (d *FBDisplayController) SetBuffer(b []uint16) {
	d.frame.SetBuffer(b)
	d.rawAccess = true
	d.surfaceSync = true
}

// MarkDirtyRect reports raw writes so that the surface is reconciled.
func (d *FBDisplayController) MarkDirtyRect(x0, y0, x1, y1 int) {
	d.frame.MarkDirtyRect(x0, y0, x1, y1)
	d.surfaceSync = true
}
