// C layer over the vendor display driver, used by drive.go.

#ifndef DRIVE_DRIVER_H
#define DRIVE_DRIVER_H

#include <stddef.h>

#define DRV_OK 0             // success
#define DRV_ERR_DLOPEN (-1)  // the library could not be loaded
#define DRV_ERR_NO_DISP (-2) // the library has no video_driver_disp_frame

// drv_load loads the driver; returns DRV_OK or a DRV_ERR_* code.
int drv_load(const char *path);

// drv_error returns the text of the last drv_load error.
const char *drv_error(void);

// drv_init runs the driver's init and returns its result (1 if it has none).
int drv_init(void);

// drv_present calls only the vendor's frame-display function.
void drv_present(void *buf, int w, int h, int pitch);

// drv_update optionally calls the vendor's update-screen function.
void drv_update(void);

// drv_unload unloads the driver.
void drv_unload(void);

// drv_fb_open opens /dev/fb0, stores the panel size (unchanged if unreadable)
// and unblanks the screen. Returns 0 on success.
int drv_fb_open(int *panel_w, int *panel_h);

// drv_fb_close closes /dev/fb0.
void drv_fb_close(void);

// drv_fb_wait_vsync blocks until the next vertical blank. Returns 0 on success.
int drv_fb_wait_vsync(void);

// drv_alloc returns zeroed memory (null on failure).
void *drv_alloc(size_t size);

// drv_free frees memory from drv_alloc.
void drv_free(void *p);

// drv_copy copies n bytes from src to dst.
void drv_copy(void *dst, const void *src, size_t n);

#endif
