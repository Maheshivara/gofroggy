//go:build cgo

package display

/*
#cgo LDFLAGS: -ldl
#include "drive_driver.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"
)

func init() {
	driveCtor = func(cfg Config) (DisplayController, error) {
		d, err := NewDriveDisplayController(cfg)
		if err != nil {
			return nil, err
		}
		return d, nil
	}
}

// DriveDisplayController loads the vendor display driver into this process
// with cgo and hands it finished frames. The C side is drive_driver.c.
//
// Frames are staged in C memory and presented on a dedicated, locked OS thread
// because the driver is not safe to call from changing threads. Two staging
// buffers let the next frame be prepared while the previous one is presented.
type DriveDisplayController struct {
	frame

	vsyncActive      bool
	updateScreen     bool
	frameSize        int
	outputW, outputH int
	stagePrimed      [2]bool

	stage [2]unsafe.Pointer // C-allocated staging buffers
	next  int               // staging buffer for the next frame
	pend  [2]damage         // changes each staging buffer has not received yet

	check   bool   // compare frames, skipping or shrinking unchanged ones
	skipped uint64 // frames skipped because they were identical

	pending bool
	req     chan int         // staging buffer index to present; closed to stop
	done    chan driveTiming // one result per presented frame
	quit    chan struct{}    // closed when the driver thread has exited

	lastCopy, lastWait, lastShow time.Duration
	lastDetail                   DriveTimings
}

// driveTiming is the timing of one presented frame.
type driveTiming struct {
	wait, show, update time.Duration
}

// DriveTimings separates frame comparison, staging and vendor calls.
// PipelineWait is the time spent waiting to reuse a staging buffer.
type DriveTimings struct {
	Compare, PipelineWait, StageCopy   time.Duration
	VSync, DriverDisplay, DriverUpdate time.Duration
}

var _ DisplayController = (*DriveDisplayController)(nil)

// NewDriveDisplayController loads the vendor driver and allocates its
// buffers. It is only available in builds with cgo.
func NewDriveDisplayController(cfg Config) (*DriveDisplayController, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	board, err := loadBoard(cfg)
	if err != nil {
		return nil, err
	}

	// drv_fb_open keeps /dev/fb0 open for vsync and reports its size when it
	// can; the device tree takes precedence when it describes the panel.
	panelW, panelH := C.int(fallbackPanelW), C.int(fallbackPanelH)
	C.drv_fb_open(&panelW, &panelH)
	if w, h, ok := panelLandscape(board); ok {
		panelW, panelH = C.int(w), C.int(h)
	}

	var base frame
	base.board = board
	if err := base.configure(cfg, int(panelW), int(panelH)); err != nil {
		C.drv_fb_close()
		return nil, err
	}
	outputW, outputH := base.presentation.width, base.presentation.height
	frameSize := outputW * outputH * 2

	vsyncOK := cfg.VSync && C.drv_fb_wait_vsync() == 0 // probe once

	d := &DriveDisplayController{
		vsyncActive:  vsyncOK,
		updateScreen: cfg.UpdateScreen,
		frameSize:    frameSize,
		outputW:      outputW, outputH: outputH,
		pend:  [2]damage{noDamage, noDamage},
		check: !cfg.DisableFrameCheck,
		req:   make(chan int, 1),
		done:  make(chan driveTiming, 1),
		quit:  make(chan struct{}),
	}
	d.frame = base

	ready := make(chan error, 1)
	go d.driverThread(resolveDriverPath(cfg, board), ready)
	if err := <-ready; err != nil {
		C.drv_fb_close()
		return nil, err
	}
	if err := d.acquireLayerState(cfg); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// driverThread owns the driver: it loads it, allocates the staging buffers,
// presents frames on request and frees everything when req is closed. The
// result of the setup is sent on ready.
func (d *DriveDisplayController) driverThread(path string, ready chan<- error) {
	runtime.LockOSThread()
	defer close(d.quit)

	cpath := C.CString(path)
	rc := C.drv_load(cpath)
	C.drv_free(unsafe.Pointer(cpath))
	if rc != C.DRV_OK {
		ready <- fmt.Errorf("display driver %q: %s", path, C.GoString(C.drv_error()))
		return
	}
	defer C.drv_unload()

	if ret := C.drv_init(); ret <= 0 {
		warnf("video_drivers_init returned %d", int(ret))
	}

	var stage [2]unsafe.Pointer
	defer func() {
		for _, p := range stage {
			if p != nil {
				C.drv_free(p)
			}
		}
	}()
	for i := range stage {
		p := C.drv_alloc(C.size_t(d.frameSize))
		if p == nil {
			ready <- fmt.Errorf("cannot allocate staging buffer %d", i)
			return
		}
		stage[i] = p
	}
	d.stage = stage
	ready <- nil

	pitch := C.int(d.outputW * 2)
	for idx := range d.req {
		var tm driveTiming
		if d.vsyncActive {
			t := time.Now()
			C.drv_fb_wait_vsync()
			tm.wait = time.Since(t)
		}

		t := time.Now()
		C.drv_present(stage[idx], C.int(d.outputW), C.int(d.outputH), pitch)
		tm.show = time.Since(t)

		if d.updateScreen {
			t = time.Now()
			C.drv_update()
			tm.update = time.Since(t)
		}
		d.done <- tm
	}
}

// Update stages the changed pixels and presents them on the driver thread. It
// only waits when the previous frame is still being presented.
func (d *DriveDisplayController) Update() error {
	if d.req == nil || len(d.buf) == 0 {
		return nil
	}

	// Compare first, so this overlaps with the previous presentation.
	t := time.Now()
	dm := d.changed(d.check)
	compareTime := time.Since(t)
	if d.check && dm.empty() {
		d.lastDetail = DriveTimings{Compare: compareTime}
		d.lastCopy = compareTime
		d.skipped++
		return nil
	}

	pipelineWait := d.collectPending()

	i := d.next
	d.next ^= 1
	d.pend[0] = d.pend[0].union(dm)
	d.pend[1] = d.pend[1].union(dm)
	rows := d.pend[i]
	if !d.stagePrimed[i] {
		rows = d.fullDamage()
	}

	t = time.Now()
	if err := d.stageFrame(i, rows); err != nil {
		return err
	}
	stageTime := time.Since(t)

	d.stagePrimed[i] = true
	d.pend[i] = noDamage
	d.lastCopy = compareTime + stageTime
	d.lastDetail.Compare = compareTime
	d.lastDetail.PipelineWait = pipelineWait
	d.lastDetail.StageCopy = stageTime

	d.req <- i
	d.pending = true
	return nil
}

// collectPending waits for the frame being presented, records its timings and
// returns how long the wait was.
func (d *DriveDisplayController) collectPending() time.Duration {
	if !d.pending {
		return 0
	}
	t := time.Now()
	tm := <-d.done
	d.pending = false

	d.lastWait, d.lastShow = tm.wait, tm.show+tm.update
	d.lastDetail.VSync = tm.wait
	d.lastDetail.DriverDisplay = tm.show
	d.lastDetail.DriverUpdate = tm.update
	return time.Since(t)
}

// stageFrame copies the rows of the frame to staging buffer i.
func (d *DriveDisplayController) stageFrame(i int, rows damage) error {
	if d.presentation.native(d.w, d.h) {
		// Whole rows in one libc memcpy: no per-row loop, one cgo transition.
		if !rows.empty() {
			start := rows.r0 * d.w
			n := (rows.r1 - rows.r0 + 1) * d.w
			C.drv_copy(unsafe.Add(d.stage[i], start*2), unsafe.Pointer(&d.buf[start]), C.size_t(n*2))
			runtime.KeepAlive(d.buf)
		}
		return nil
	}
	dst := unsafe.Slice((*uint16)(d.stage[i]), d.outputW*d.outputH)
	_, err := d.presentation.compose(dst, d.buf, d.w, d.h, rows, !d.stagePrimed[i])
	return err
}

// Timings returns the individual costs of the latest frame. The vendor call
// values describe the last completed presentation.
func (d *DriveDisplayController) Timings() DriveTimings { return d.lastDetail }

// Stats returns the active backend and the latest timings.
func (d *DriveDisplayController) Stats() Stats {
	return Stats{
		Backend:     BackendDrive.String(),
		VSyncActive: d.vsyncActive,
		Copy:        d.lastCopy,
		Wait:        d.lastWait,
		Show:        d.lastShow,
		Skipped:     d.skipped,
	}
}

// Close stops the driver thread, frees the buffers and restores the system
// settings. Calling it twice is safe.
func (d *DriveDisplayController) Close() {
	defer d.releaseLayerState()
	if d.req == nil {
		return
	}
	d.collectPending()
	close(d.req)
	<-d.quit // the driver thread frees the buffers; don't touch them after this
	C.drv_fb_close()
	d.req = nil
	d.buf = nil
}
