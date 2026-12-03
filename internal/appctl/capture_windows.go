//go:build windows

package appctl

import (
	"errors"
	"fmt"
	"image"
	"unsafe"
)

// A picture of one window: PrintWindow with PW_RENDERFULLCONTENT, which
// asks the compositor for the window's own picture, so another window
// over it does not show, and a window drawn by the GPU (Chromium,
// WebView2, WinUI) is not black. The capture is of the window rectangle,
// which since Windows 10 includes invisible resize borders around the
// visible frame; it is cropped to DWMWA_EXTENDED_FRAME_BOUNDS, the frame
// the person sees, which is also the space the picture's coordinates are
// in.

const pwRenderFullContent = 2

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

// maxCaptureSide bounds the bitmap: a window larger than any screen is
// not one to picture.
const maxCaptureSide = 16384

// capture is the window's visible frame as a picture, and where that
// frame is on the screen. It runs on a per-monitor DPI aware worker, so
// the rectangles and the bitmap are in the same, physical, pixels.
func capture(hwnd uintptr) (*image.RGBA, Frame, error) {
	wr, ok := windowRect(hwnd)
	if !ok || wr.w() <= 0 || wr.h() <= 0 {
		return nil, Frame{}, fmt.Errorf("%w: the window has no size", ErrRefused)
	}
	fb, ok := frameBounds(hwnd)
	if !ok {
		fb = wr
	}
	width, height := wr.w(), wr.h()
	if width > maxCaptureSide || height > maxCaptureSide {
		return nil, Frame{}, fmt.Errorf("the window is %dx%d pixels, too large to picture", width, height)
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil, Frame{}, errors.New("no screen to picture on")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, Frame{}, errors.New("no memory for the picture")
	}
	defer procDeleteDC.Call(mem)
	bmp, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(width), uintptr(height))
	if bmp == 0 {
		return nil, Frame{}, errors.New("no memory for the picture")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	printed, _, _ := procPrintWindow.Call(hwnd, mem, pwRenderFullContent)
	procSelectObject.Call(mem, old)
	if printed == 0 {
		return nil, Frame{}, fmt.Errorf("%w: Windows gave no picture of the window", ErrRefused)
	}
	var bi struct {
		h bitmapInfoHeader
		c [4]uint32
	}
	bi.h = bitmapInfoHeader{width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	bi.h.size = uint32(unsafe.Sizeof(bi.h))
	buf := make([]byte, width*height*4)
	if lines, _, _ := procGetDIBits.Call(mem, bmp, 0, uintptr(height), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); lines == 0 {
		return nil, Frame{}, errors.New("the picture could not be read")
	}
	// The visible frame inside the window rectangle, clamped to it.
	x0 := clampInt(int(fb.Left-wr.Left), 0, width)
	y0 := clampInt(int(fb.Top-wr.Top), 0, height)
	x1 := clampInt(int(fb.Right-wr.Left), x0, width)
	y1 := clampInt(int(fb.Bottom-wr.Top), y0, height)
	if x1-x0 <= 0 || y1-y0 <= 0 {
		x0, y0, x1, y1 = 0, 0, width, height
	}
	cw, ch := x1-x0, y1-y0
	img := image.NewRGBA(image.Rect(0, 0, cw, ch))
	for y := 0; y < ch; y++ {
		src := buf[((y0+y)*width+x0)*4 : ((y0+y)*width+x1)*4]
		dst := img.Pix[y*img.Stride : y*img.Stride+cw*4]
		for i := 0; i < len(src); i += 4 {
			dst[i+0] = src[i+2]
			dst[i+1] = src[i+1]
			dst[i+2] = src[i+0]
			dst[i+3] = 255
		}
	}
	f := FrameFor(int(wr.Left)+x0, int(wr.Top)+y0, cw, ch)
	return img, f, nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
