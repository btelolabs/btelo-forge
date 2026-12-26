package capture

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	gdi32               = syscall.NewLazyDLL("gdi32.dll")
	dwmapi              = syscall.NewLazyDLL("dwmapi.dll")
	getDC               = user32.NewProc("GetDC")
	releaseDC           = user32.NewProc("ReleaseDC")
	getCursorInfo       = user32.NewProc("GetCursorInfo")
	getIconInfo         = user32.NewProc("GetIconInfo")
	drawIconEx          = user32.NewProc("DrawIconEx")
	setThreadDpiContext = user32.NewProc("SetThreadDpiAwarenessContext")
	createCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	deleteDC            = gdi32.NewProc("DeleteDC")
	createDIBSection    = gdi32.NewProc("CreateDIBSection")
	selectObject        = gdi32.NewProc("SelectObject")
	deleteObject        = gdi32.NewProc("DeleteObject")
	getObject           = gdi32.NewProc("GetObjectW")
	bitBlt              = gdi32.NewProc("BitBlt")
	gdiFlush            = gdi32.NewProc("GdiFlush")
	dwmFlush            = dwmapi.NewProc("DwmFlush")
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type cursorInfo struct {
	Size      uint32
	Flags     uint32
	Cursor    uintptr
	ScreenPos struct{ X, Y int32 }
}

type iconInfo struct {
	Icon     int32
	XHotspot uint32
	YHotspot uint32
	Mask     uintptr
	Color    uintptr
}

// perMonitorV2 is the DPI awareness that has every display in its real pixels.
const perMonitorV2 = ^uintptr(3)

// grabScreen reads the display region directly from DWM's composited desktop, which leaves out windows marked with
// WDA_EXCLUDEFROMCAPTURE. When flush is set, it waits one DWM frame first so a window just marked excluded is gone.
func grabScreen(d Display, area image.Rectangle, cursor, flush bool) (*image.RGBA, error) {
	out := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	err := onDesktop(flush, func() error {
		return readDesktop(area.Add(image.Pt(d.X, d.Y)), cursor, func(bgra []byte) { bgraToRGBA(out.Pix, bgra) })
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// onDesktop runs read on a thread that sees the desktop in real pixels, after the frame DWM is working on when flush
// is set.
func onDesktop(flush bool, read func() error) error {
	runtime.LockOSThread() // the DPI awareness and the desktop's DC belong to the thread
	defer runtime.UnlockOSThread()
	if prev, _, _ := setThreadDpiContext.Call(perMonitorV2); prev != 0 {
		defer setThreadDpiContext.Call(prev)
	}
	if flush {
		dwmFlush.Call()
	}
	return read()
}

// readDesktop hands use the BGRA pixels of an area of the desktop, which last until it returns.
func readDesktop(area image.Rectangle, cursor bool, use func(bgra []byte)) error {
	if area.Empty() {
		return errors.New("empty screenshot region")
	}
	screenDC, _, _ := getDC.Call(0)
	if screenDC == 0 {
		return errors.New("GetDC failed")
	}
	defer releaseDC.Call(0, screenDC)
	return onBitmap(area.Dx(), area.Dy(), func(memDC uintptr, bits []byte) error {
		const srccopy = 0x00CC0020
		if r, _, err := bitBlt.Call(memDC, 0, 0, uintptr(area.Dx()), uintptr(area.Dy()), screenDC, uintptr(area.Min.X), uintptr(area.Min.Y), srccopy); r == 0 {
			return fmt.Errorf("BitBlt: %w", err)
		}
		if cursor {
			if c, ok := shownCursor(); ok && c.at.Overlaps(area) {
				c.draw(memDC, area.Min)
			}
		}
		gdiFlush.Call()
		use(bits)
		return nil
	})
}

// onBitmap runs draw with a w×h BGRA bitmap, top row first, that GDI draws on through memDC.
func onBitmap(w, h int, draw func(memDC uintptr, bits []byte) error) error {
	memDC, _, _ := createCompatibleDC.Call(0)
	if memDC == 0 {
		return errors.New("CreateCompatibleDC failed")
	}
	defer deleteDC.Call(memDC)
	bmi := bitmapInfoHeader{
		Size:     40,
		Width:    int32(w),
		Height:   -int32(h), // top-down rows
		Planes:   1,
		BitCount: 32,
	}
	var bits unsafe.Pointer
	bmp, _, err := createDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return fmt.Errorf("CreateDIBSection: %w", err)
	}
	defer deleteObject.Call(bmp)
	old, _, _ := selectObject.Call(memDC, bmp)
	defer selectObject.Call(memDC, old)
	return draw(memDC, unsafe.Slice((*byte)(bits), w*h*4))
}

// pointer is the system's mouse pointer as it shows on the desktop.
type pointer struct {
	icon uintptr
	at   image.Rectangle
}

// shownCursor is the pointer when it shows.
func shownCursor() (pointer, bool) {
	var ci cursorInfo
	ci.Size = uint32(unsafe.Sizeof(ci))
	const cursorShowing = 0x00000001
	if r, _, _ := getCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); r == 0 || ci.Flags&cursorShowing == 0 || ci.Cursor == 0 {
		return pointer{}, false
	}
	var ii iconInfo
	if r, _, _ := getIconInfo.Call(ci.Cursor, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return pointer{}, false
	}
	size := bitmapSize(ii.Color)
	if ii.Color == 0 { // black and white: the mask holds two pictures, one over the other
		size = bitmapSize(ii.Mask)
		size.Y /= 2
	}
	for _, b := range []uintptr{ii.Mask, ii.Color} {
		if b != 0 {
			deleteObject.Call(b)
		}
	}
	min := image.Pt(int(ci.ScreenPos.X)-int(ii.XHotspot), int(ci.ScreenPos.Y)-int(ii.YHotspot))
	return pointer{ci.Cursor, image.Rectangle{Min: min, Max: min.Add(size)}}, !size.Eq(image.Point{})
}

func bitmapSize(bmp uintptr) image.Point {
	var info struct {
		Type, Width, Height, WidthBytes int32
		Planes, BitsPixel               uint16
		Bits                            uintptr
	}
	if bmp == 0 {
		return image.Point{}
	}
	if r, _, _ := getObject.Call(bmp, unsafe.Sizeof(info), uintptr(unsafe.Pointer(&info))); r == 0 {
		return image.Point{}
	}
	return image.Pt(int(info.Width), int(info.Height))
}

// draw puts the pointer on memDC, whose top left is at origin on the desktop.
func (c pointer) draw(memDC uintptr, origin image.Point) {
	const diNormal = 0x0003
	at := c.at.Min.Sub(origin)
	drawIconEx.Call(memDC, uintptr(at.X), uintptr(at.Y), c.icon, 0, 0, 0, 0, diNormal)
}

// drawOnFrame puts the pointer on the pictures made of a frame of display d, and darkened on dim.
func (c pointer) drawOnFrame(d Display, f *heldFrame, img, dim *image.RGBA) {
	origin := image.Pt(d.X, d.Y)
	r := c.at.Sub(origin).Intersect(img.Rect)
	if r.Empty() {
		return
	}
	row := r.Dx() * 4
	onBitmap(r.Dx(), r.Dy(), func(memDC uintptr, bits []byte) error {
		for y := range r.Dy() {
			copy(bits[y*row:(y+1)*row], f.pix[(r.Min.Y+y)*f.stride+r.Min.X*4:])
		}
		c.draw(memDC, origin.Add(r.Min))
		gdiFlush.Call()
		for y := range r.Dy() {
			at := img.PixOffset(r.Min.X, r.Min.Y+y)
			bgraToRGBAAndDim(img.Pix[at:at+row], dim.Pix[at:at+row], bits[y*row:(y+1)*row])
		}
		return nil
	})
}

// grabEach has the card take every display at once, then hands them over in order; what the card cannot give is read
// from the desktop when its turn comes.
func grabEach(ctx context.Context, displays []Display, cursor, flush bool, got func(i int, snap, dimmed *image.RGBA, err error)) {
	onDesktop(flush, func() error {
		frames, done := duplicateDisplays(displays)
		c, shown := pointer{}, false
		if cursor {
			c, shown = shownCursor()
		}
		defer done()
		for i, d := range displays {
			img, dim := image.NewRGBA(image.Rect(0, 0, d.Width, d.Height)), image.NewRGBA(image.Rect(0, 0, d.Width, d.Height))
			if f := frames[i]; f != nil {
				bgraRowsToRGBAAndDim(img, dim, f.pix, f.stride)
				if shown {
					c.drawOnFrame(d, f, img, dim)
				}
				f.release()
				got(i, img, dim, nil)
				continue
			}
			if err := readDesktop(displayArea(d), cursor, func(bgra []byte) { bgraToRGBAAndDim(img.Pix, dim.Pix, bgra) }); err != nil {
				img, err = GrabScreenshot(ctx, d, image.Rectangle{}, cursor, false)
				got(i, img, nil, err)
				continue
			}
			got(i, img, dim, nil)
		}
		return nil
	})
}

// displayArea is where a display is on the desktop.
func displayArea(d Display) image.Rectangle {
	return image.Rect(d.X, d.Y, d.X+d.Width, d.Y+d.Height)
}
