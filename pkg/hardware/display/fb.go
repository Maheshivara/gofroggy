package display

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/Maheshivara/gofroggy/pkg/hardware/dtb"
)

// fbOutput is what the controller needs from the framebuffer device besides
// its memory; tests replace it.
type fbOutput interface {
	// pan shows the page selected by v.Yoffset.
	pan(v *fbVarScreeninfo) error
	// waitVSync blocks until the next vertical blank.
	waitVSync() error
}

type ioctlOutput struct{ fd int }

func (o ioctlOutput) pan(v *fbVarScreeninfo) error {
	return fbIoctl(o.fd, fbioPanDisplay, unsafe.Pointer(v))
}

func (o ioctlOutput) waitVSync() error {
	var zero uint32
	return fbIoctl(o.fd, fbioWaitForVSync, unsafe.Pointer(&zero))
}

// FBDisplayController draws straight into a Linux framebuffer, without cgo or
// the vendor driver.
//
// On fb0 it flips between two spare pages of the framebuffer, copying only
// what changed. On fb1, which has a single page, it writes in place.
type FBDisplayController struct {
	frame
	raster

	fd    int
	out   fbOutput
	layer Layer
	mem   []byte
	mode  *nativeMode // set when fb0 was switched to the native size

	pix   []uint16 // mem as RGB565 pixels (fb0)
	pix32 []uint32 // mem as 32 bit pixels (fb1)
	table []uint32 // RGB565 to pix32 pixel value

	stride  int // pixels per framebuffer row
	inPlace bool

	vinfo         fbVarScreeninfo // mode used when panning
	originalVInfo fbVarScreeninfo // mode and pan found at start
	pageIDs       [2]int          // framebuffer pages written, fb0 only; both the shown page on fb1
	pagePrimed    [2]bool         // page holds a complete frame
	pend          [2]damage       // what each page still lacks
	back          int             // index of the page to write next
	lastPage      int             // page last shown
	panChanged    bool

	saved   []byte // fb1 content found at start, put back on Close
	savedAt int

	vsyncActive bool
	check       bool   // skip identical frames and copy only the changed part
	skipped     uint64 // frames skipped as identical
	rotSource   string

	lastCopy, lastWait, lastShow time.Duration
}

var _ DisplayController = (*FBDisplayController)(nil)

// fbParams is everything newFBController needs, already read from the device.
type fbParams struct {
	cfg   Config
	board *dtb.Board
	fd    int
	v     fbVarScreeninfo
	fix   fbFixScreeninfo
	mem   []byte
	out   fbOutput
	mode  *nativeMode
	vsync bool
}

// NewFBDisplayController opens the framebuffer of cfg.Layer and starts
// drawing on it. Unless cfg.KeepFBMode is set, fb0 is switched to the panel's
// native size first. Pages that are not shown are written, so nothing else may
// use the framebuffer while this controller runs.
func NewFBDisplayController(cfg Config) (*FBDisplayController, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	board, err := loadBoard(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.Layer == LayerFB1 && noOSDLayer(board) {
		return nil, fmt.Errorf("layer fb1: the device tree (%s) describes no fb1", board.Path)
	}

	device := cfg.Layer.device()
	// Not os.OpenFile: an *os.File would close the fd when garbage collected.
	fd, err := syscall.Open(device, syscall.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", device, err)
	}

	p := fbParams{cfg: cfg, board: board, fd: fd, out: ioctlOutput{fd}}
	fail := func(err error) (*FBDisplayController, error) {
		if p.mode != nil {
			p.mode.restore()
		}
		_ = syscall.Close(fd)
		return nil, err
	}

	if p.v, p.fix, err = fbInfo(fd); err != nil {
		return fail(err)
	}
	if !cfg.KeepFBMode && cfg.Layer == LayerFB0 {
		p.mode = tryNativeMode(fd, board, &p.v, &p.fix)
	}

	p.mem, err = syscall.Mmap(fd, 0, int(p.fix.SmemLen), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return fail(fmt.Errorf("mmap %s: %w", device, err))
	}

	_ = fbIoctlVal(fd, fbioBlank, 0) // unblank
	if cfg.VSync {
		p.vsync = p.out.waitVSync() == nil
	}

	d, err := newFBController(p)
	if err != nil {
		_ = syscall.Munmap(p.mem)
		return fail(err)
	}
	if err := d.acquireLayerState(cfg); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// tryNativeMode switches fb0 to the panel's native size. It never fails the
// display: when the switch is not possible the mode found is kept.
func tryNativeMode(fd int, board *dtb.Board, v *fbVarScreeninfo, fix *fbFixScreeninfo) *nativeMode {
	pw, ph, ok := panelNative(board)
	if !ok {
		warnf("native mode skipped: the device tree does not describe the panel")
		return nil
	}
	if int(v.Xres) == pw && int(v.Yres) == ph {
		return nil
	}
	m, err := switchToNativeMode(fd, v, fix, pw, ph)
	if err != nil {
		warnf("native mode skipped, keeping %dx%d: %v", v.Xres, v.Yres, err)
		return nil
	}
	return m
}

// newFBController builds the controller around an opened framebuffer.
func newFBController(p fbParams) (*FBDisplayController, error) {
	cfg, v, fix := p.cfg, p.v, p.fix

	table, err := fbPixelTable(&v)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.Layer.device(), err)
	}
	if table != nil && cfg.Layer == LayerFB0 {
		return nil, fmt.Errorf("%s: only RGB565 is supported, got bpp=%d R=%v G=%v B=%v A=%v",
			cfg.Layer.device(), v.BitsPerPixel, v.Red, v.Green, v.Blue, v.Transp)
	}

	xres, yres := int(v.Xres), int(v.Yres)
	if xres <= 0 || yres <= 0 || int(v.XresVirtual) < xres {
		return nil, fmt.Errorf("invalid framebuffer geometry %dx%d virtual=%dx%d",
			xres, yres, v.XresVirtual, v.YresVirtual)
	}
	bytesPerPixel := int(v.BitsPerPixel) / 8
	stride := int(fix.LineLength) / bytesPerPixel
	if fix.LineLength == 0 || int(fix.LineLength)%bytesPerPixel != 0 || stride < xres {
		return nil, fmt.Errorf("invalid framebuffer line length %d", fix.LineLength)
	}

	d := &FBDisplayController{
		fd: p.fd, out: p.out, layer: cfg.Layer, mem: p.mem, mode: p.mode,
		table: table, stride: stride, inPlace: cfg.Layer == LayerFB1,
		vinfo: v, originalVInfo: v,
		vsyncActive: p.vsync, check: !cfg.DisableFrameCheck,
		pend: [2]damage{noDamage, noDamage},
	}
	d.xres, d.yres = xres, yres

	if err := d.planPages(int(fix.SmemLen), bytesPerPixel); err != nil {
		return nil, err
	}

	warnPanelMismatch(p.board, xres, yres)
	d.rot, d.rotSource = contentRotation(cfg, p.board, xres, yres)

	// The application always sees the landscape panel, whatever the mode is.
	d.board = p.board
	if err := d.configure(cfg, max(xres, yres), min(xres, yres)); err != nil {
		return nil, err
	}
	d.initMaps()

	if table != nil {
		d.pix32 = unsafe.Slice((*uint32)(unsafe.Pointer(&d.mem[0])), len(d.mem)/4)
	} else {
		d.pix = unsafe.Slice((*uint16)(unsafe.Pointer(&d.mem[0])), len(d.mem)/2)
	}
	if d.inPlace {
		pageBytes := d.stride * d.yres * bytesPerPixel
		d.savedAt = d.pageIDs[0] * pageBytes
		d.saved = append([]byte(nil), d.mem[d.savedAt:d.savedAt+pageBytes]...)
	}
	return d, nil
}

// planPages picks the framebuffer pages to write. Only complete, addressable
// pages are used; the extra virtual height of the SF3000 (15 pages) is left
// as it is. fb0 writes two pages other than the one shown, fb1 writes the
// shown one.
func (d *FBDisplayController) planPages(smemLen, bytesPerPixel int) error {
	v := d.vinfo
	pageBytes := d.stride * d.yres * bytesPerPixel
	available := min(int(v.YresVirtual)/d.yres, smemLen/pageBytes)

	need := 3
	if d.inPlace {
		need = 1
	}
	if available < need || int(v.Yoffset)%d.yres != 0 || v.Xoffset != 0 || int(v.Yoffset)/d.yres >= available {
		return fmt.Errorf("cannot safely select framebuffer pages: pages=%d offset=(%d,%d)",
			available, v.Xoffset, v.Yoffset)
	}

	current := int(v.Yoffset) / d.yres
	if d.inPlace {
		d.pageIDs = [2]int{current, current}
	} else {
		d.pageIDs = [2]int{(current + 1) % available, (current + 2) % available}
	}
	return nil
}

// fbPage returns the first pixel index of a framebuffer page.
func (d *FBDisplayController) fbPage(page int) int { return page * d.yres * d.stride }

// copyPhysical copies the physical rectangle dm of the surface to a page. It
// does no mapping, rotation or division.
func (d *FBDisplayController) copyPhysical(page int, dm damage) {
	if dm.empty() {
		return
	}
	base := d.fbPage(page)
	n := dm.c1 - dm.c0 + 1
	for y := dm.r0; y <= dm.r1; y++ {
		from := y*d.xres + dm.c0
		to := base + y*d.stride + dm.c0
		src := d.surface[from : from+n]
		if d.pix32 == nil {
			copy(d.pix[to:to+n], src)
			continue
		}
		dst := d.pix32[to : to+n]
		for i, c := range src {
			dst[i] = d.table[c]
		}
	}
}

// Update shows the frame: it repaints the surface where needed, copies the
// changed pixels to the next page and flips to it.
func (d *FBDisplayController) Update() error {
	if d.mem == nil || len(d.buf) == 0 {
		return nil
	}
	start := time.Now()

	dm := d.changed(d.check)
	if d.rawAccess && d.surfaceReady {
		d.surfaceSync = true
	}
	d.syncSurface(dm)

	changed := d.physicalDamage(dm)
	if (d.check && dm.empty()) || (changed.empty() && d.primed()) {
		d.lastCopy = time.Since(start)
		d.skipped++
		return nil
	}

	if d.inPlace {
		d.showInPlace(changed, start)
		return nil
	}
	return d.flip(changed, start)
}

// primed reports whether every page in use holds a complete frame.
func (d *FBDisplayController) primed() bool {
	if d.inPlace {
		return d.pagePrimed[0]
	}
	return d.pagePrimed[0] && d.pagePrimed[1]
}

// flip writes the next page and pans to it. A page that missed earlier frames
// gets the damage accumulated for it; a new page gets the whole frame.
func (d *FBDisplayController) flip(changed damage, start time.Time) error {
	d.pend[0] = d.pend[0].union(changed)
	d.pend[1] = d.pend[1].union(changed)

	area := d.pend[d.back]
	if !d.pagePrimed[d.back] {
		area = damage{0, d.yres - 1, 0, d.xres - 1}
	}
	page := d.pageIDs[d.back]
	d.copyPhysical(page, area)
	d.pagePrimed[d.back] = true
	d.pend[d.back] = noDamage
	d.lastCopy = time.Since(start)

	panStart := time.Now()
	d.vinfo.Xoffset = 0
	d.vinfo.Yoffset = uint32(page * d.yres)
	if err := d.out.pan(&d.vinfo); err != nil {
		return fmt.Errorf("FBIOPAN_DISPLAY: %w", err)
	}
	d.lastPage = page
	d.panChanged = true
	d.back ^= 1

	d.lastWait = 0
	if d.vsyncActive {
		d.lastWait = d.waitVSync()
	}
	d.lastShow = time.Since(panStart)
	return nil
}

// showInPlace writes the changed pixels to the page being shown, after the
// vertical blank when VSync is on, which limits tearing.
func (d *FBDisplayController) showInPlace(changed damage, start time.Time) {
	area := changed
	if !d.pagePrimed[0] {
		area = damage{0, d.yres - 1, 0, d.xres - 1}
	}
	d.lastWait = 0
	if d.vsyncActive {
		d.lastWait = d.waitVSync()
	}
	copyStart := time.Now()
	d.copyPhysical(d.pageIDs[0], area)
	d.pagePrimed[0] = true
	d.lastCopy = time.Since(copyStart)
	d.lastShow = time.Since(start)
}

// waitVSync waits for the vertical blank and returns how long it took.
func (d *FBDisplayController) waitVSync() time.Duration {
	t := time.Now()
	_ = d.out.waitVSync()
	return time.Since(t)
}

// Stats returns the active backend and the latest timings.
func (d *FBDisplayController) Stats() Stats {
	return Stats{
		Backend:     BackendFB.String(),
		VSyncActive: d.vsyncActive,
		Copy:        d.lastCopy,
		Wait:        d.lastWait,
		Show:        d.lastShow,
		Skipped:     d.skipped,
	}
}

// DebugInfo describes the framebuffer geometry and the software rotation.
func (d *FBDisplayController) DebugInfo() string {
	p := d.presentation
	return fmt.Sprintf("FB layer=%s physical=%dx%d virtual=%dx%d stride=%d rotate=%d (%s) canvas=%dx%d viewport=(%d,%d)+%dx%d mode=%s pages=%v",
		d.layer, d.xres, d.yres, d.vinfo.XresVirtual, d.vinfo.YresVirtual, d.stride,
		d.rot, d.rotSource, p.width, p.height, p.x, p.y, p.activeW, p.activeH,
		p.mode, d.pageIDs)
}

// Close shows the page that was shown at start again (fb0) or puts the
// original content back (fb1), restores the mode and the system settings, and
// releases the device. Calling it twice is safe.
func (d *FBDisplayController) Close() {
	defer d.releaseLayerState()

	if d.fd >= 0 && d.panChanged {
		d.restorePan()
	}
	if d.mem != nil {
		if d.saved != nil {
			copy(d.mem[d.savedAt:], d.saved)
		}
		_ = syscall.Munmap(d.mem)
		d.mem, d.pix, d.pix32, d.saved, d.buf, d.surface = nil, nil, nil, nil, nil, nil
	}
	if d.mode != nil && d.fd >= 0 {
		d.mode.restore()
		d.mode = nil
	}
	if d.fd >= 0 {
		_ = syscall.Close(d.fd)
		d.fd = -1
	}
}

// restorePan shows the page that was shown at start, but only when nobody
// else changed the mode or the pan since.
func (d *FBDisplayController) restorePan() {
	var cur fbVarScreeninfo
	if fbIoctl(d.fd, fbioGetVScreenInfo, unsafe.Pointer(&cur)) != nil {
		return
	}
	o := d.originalVInfo
	if cur.Xres == o.Xres && cur.Yres == o.Yres && cur.Xoffset == 0 && cur.Yoffset == uint32(d.lastPage*d.yres) {
		_ = d.out.pan(&o)
	}
}
