package display

import "unsafe"

// damage is a bounding box of frame pixels, inclusive. It is empty when r1 is
// before r0.
type damage struct{ r0, r1, c0, c1 int }

var noDamage = damage{r0: 0, r1: -1}

func (a damage) empty() bool { return a.r1 < a.r0 }

func (a damage) union(b damage) damage {
	if a.empty() {
		return b
	}
	if b.empty() {
		return a
	}
	return damage{min(a.r0, b.r0), max(a.r1, b.r1), min(a.c0, b.c0), max(a.c1, b.c1)}
}

// fullDamage covers the whole frame.
func (f *frame) fullDamage() damage {
	return damage{0, f.h - 1, 0, f.w - 1}
}

// damageTracker works out which part of the frame changed since the last
// shown one. There are three ways, from cheapest to most thorough:
//
//   - no checking: every frame is shown whole;
//   - draw tracking: the drawing helpers report what they touch, which is
//     trusted until the application gets the raw Buffer or calls Clear;
//   - comparison: the frame is compared with a copy of the previous one.
type damageTracker struct {
	prev   []uint16 // the previous frame, for comparison
	primed bool     // prev holds a frame

	trackDrawDamage bool   // drawing helpers report what they touch
	exposed         bool   // the raw buffer was handed out
	exposurePending bool   // the first comparison also needs earlier helper writes
	forceCompare    bool   // Clear needs the final pixels compared
	dirty           damage // what the helpers reported
}

// markDirty records a helper write when draw tracking is on.
func (t *damageTracker) markDirty(d damage) {
	if t.trackDrawDamage {
		t.dirty = t.dirty.union(d)
	}
}

// MarkDirtyRect reports a changed inclusive rectangle for applications that
// write the raw buffer themselves.
func (f *frame) MarkDirtyRect(x0, y0, x1, y1 int) {
	x0, x1 = max(0, x0), min(f.w-1, x1)
	y0, y1 = max(0, y0), min(f.h-1, y1)
	if x0 <= x1 && y0 <= y1 {
		f.markDirty(damage{y0, y1, x0, x1})
	}
}

// exposeBuffer is called when the raw buffer is handed out. From then on it
// can change without the helpers knowing, so the previous frame is captured
// and later frames are compared.
func (t *damageTracker) exposeBuffer(buf []uint16) {
	if t.trackDrawDamage && !t.exposed {
		t.prev = append(t.prev[:0], buf...)
		t.primed = true
		t.exposed = true
		t.exposurePending = true
	}
}

// invalidate marks the whole frame as changed.
func (t *damageTracker) invalidate(full damage) {
	t.dirty = full
	t.primed = false
	t.exposed = true
	t.exposurePending = false
	t.forceCompare = true
}

// noteClear records a Clear, which is followed by a redraw that often leaves
// most pixels unchanged, so the final pixels are compared.
func (t *damageTracker) noteClear(full damage) {
	if t.trackDrawDamage {
		t.forceCompare = true
	}
	t.markDirty(full)
}

// changed returns the frame area to show. With check false it is always the
// whole frame.
func (f *frame) changed(check bool) damage {
	if !check {
		f.dirty = noDamage
		f.exposurePending = false
		return f.fullDamage()
	}
	if !f.trackDrawDamage {
		return f.diff()
	}
	if f.exposed || f.forceCompare {
		result := f.diff()
		if f.exposurePending {
			result = result.union(f.dirty)
		}
		f.exposurePending = false
		f.forceCompare = false
		f.dirty = noDamage
		return result
	}
	result := f.dirty
	f.dirty = noDamage
	return result
}

// diff compares the frame with the previous one, returns the changed bounding
// box and updates the previous frame. The first comparison reports everything.
func (f *frame) diff() damage {
	w, h := f.w, f.h

	if len(f.prev) != len(f.buf) {
		f.prev = make([]uint16, len(f.buf))
		f.primed = false
	}
	if !f.primed || w&1 != 0 || uintptr(unsafe.Pointer(&f.buf[0]))&3 != 0 {
		copy(f.prev, f.buf)
		f.primed = true
		return f.fullDamage()
	}

	// Compare two pixels at a time.
	n := w / 2
	cur := unsafe.Slice((*uint32)(unsafe.Pointer(&f.buf[0])), len(f.buf)/2)
	old := unsafe.Slice((*uint32)(unsafe.Pointer(&f.prev[0])), len(f.prev)/2)

	r0, r1, c0, c1 := 0, -1, n, -1
	for r := range h {
		a, b := cur[r*n:(r+1)*n], old[r*n:(r+1)*n]

		i := 0
		for i < n && a[i] == b[i] {
			i++
		}
		if i == n {
			continue
		}
		j := n - 1
		for a[j] == b[j] {
			j--
		}
		copy(b[i:j+1], a[i:j+1])

		if r1 < 0 {
			r0 = r
		}
		r1 = r
		c0, c1 = min(c0, i), max(c1, j)
	}

	if r1 < 0 {
		return noDamage
	}
	return damage{r0, r1, 2 * c0, 2*c1 + 1}
}
