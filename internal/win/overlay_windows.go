package win

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	createCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection      = gdi32.NewProc("CreateDIBSection")
	selectObject          = gdi32.NewProc("SelectObject")
	deleteObject          = gdi32.NewProc("DeleteObject")
	deleteDC              = gdi32.NewProc("DeleteDC")
	bitBlt                = gdi32.NewProc("BitBlt")
	beginPaint            = user32.NewProc("BeginPaint")
	endPaint              = user32.NewProc("EndPaint")
	updateLayeredIndirect = user32.NewProc("UpdateLayeredWindowIndirect")
	getWindowLong         = user32.NewProc("GetWindowLongPtrW")
	setWindowLong         = user32.NewProc("SetWindowLongPtrW")
	setWindowPos          = user32.NewProc("SetWindowPos")
	isWindow              = user32.NewProc("IsWindow")
	getCursorPos          = user32.NewProc("GetCursorPos")
	attachThreadInput     = user32.NewProc("AttachThreadInput")
	getCurrentThreadId    = kernel32.NewProc("GetCurrentThreadId")
	overlayClassOnce      sync.Once
	overlayClassErr       error
	overlayClass, _       = syscall.UTF16PtrFromString("BteloForgeOverlay")
	mainWindow            atomic.Uintptr // the first window Open made, which overlays pass requests to close to
	overlayFocusMu        sync.Mutex
	savedForeground       uintptr // the foreground window before the first activating overlay opened
	activeKeyOverlays     int
)

// captureForeground remembers the current foreground window (excluding our own overlays) before the first
// activating overlay takes focus, so closing a multi-display picker returns focus to the user's previous app.
func captureForeground() {
	overlayFocusMu.Lock()
	defer overlayFocusMu.Unlock()
	if savedForeground != 0 {
		return
	}
	front, _, _ := getForeground.Call()
	if front == 0 {
		return
	}
	if v, ok := windows.Load(front); ok && v.(*Window).overlay != nil {
		return
	}
	savedForeground = front
}

// forceForeground brings hwnd to the foreground, using an AttachThreadInput fallback if Windows' foreground
// lock expired (for example, after an async freeze-frame capture triggered by WM_HOTKEY).
func forceForeground(hwnd uintptr) {
	setForeground.Call(hwnd)
	front, _, _ := getForeground.Call()
	if front == hwnd {
		return
	}
	if front != 0 {
		fgTID, _, _ := getWindowThreadPID.Call(front, 0)
		curTID, _, _ := getCurrentThreadId.Call()
		if fgTID != 0 && curTID != 0 && fgTID != curTID {
			if ok, _, _ := attachThreadInput.Call(curTID, fgTID, 1); ok != 0 {
				setForeground.Call(hwnd)
				setFocus.Call(hwnd)
				attachThreadInput.Call(curTID, fgTID, 0)
			}
		}
	}
}

func restoreForeground(target uintptr) {
	if target == 0 {
		return
	}
	if alive, _, _ := isWindow.Call(target); alive != 0 {
		setForeground.Call(target)
	}
}

const (
	exLayered     = 0x00080000
	exTopmost     = 0x00000008
	exToolWindow  = 0x00000080
	exNoActivate  = 0x08000000
	exTransparent = 0x00000020
	stylePopup    = 0x80000000
	gwlExStyle    = ^uintptr(19) // -20
)

// Cross is the crosshair cursor, for picking a region or drawing on the screen.
const Cross Cursor = 32515

// OverlayOptions say how an overlay window behaves.
type OverlayOptions struct {
	Bounds       image.Rectangle // on the desktop, in physical pixels
	Activate     bool            // takes the keyboard, as picking a region does; otherwise it never takes focus
	Waits        bool            // with Activate: takes it only when pressed, and is shown without it
	ClickThrough bool            // the mouse goes through to the windows below
	Excluded     bool            // left out of screen recordings and screenshots
	Opaque       bool            // 100% opaque surface presented via GDI BitBlt instead of WS_EX_LAYERED
}

// overlayState is what an overlay window has besides a normal window's input.
type overlayState struct {
	bounds        image.Rectangle
	memDC         uintptr
	bitmap        uintptr
	bits          []byte // the DIB section's premultiplied BGRA pixels
	size          image.Point
	opaque        bool // non-layered WS_POPUP presented via BitBlt from memDC
	shown         bool // opaque window has been revealed after its first present
	clickThru     bool
	forwardClose  bool // a request to close goes to the main window
	activated     bool // opened with Activate: true
	waits         bool // opened with Waits: true
	keyboard      bool // it takes the keyboard (TakeKeyboard)
	countedActive bool // counted in activeKeyOverlays
}

// OpenOverlay creates a borderless, always-on-top window whose pixels can be partly transparent: the region picker,
// the drawing over the screen and the floating toolbar. It belongs to the thread that opened the main window, whose
// Poll handles its messages; read its input with TakeInput.
func OpenOverlay(o OverlayOptions) (*Window, error) {
	if o.Bounds.Empty() {
		return nil, errors.New("overlay: empty bounds")
	}
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	overlayClassOnce.Do(func() {
		arrow, _, _ := user32.NewProc("LoadCursorW").Call(0, uintptr(Arrow))
		wc := &windowClass{Style: classDblClicks, Proc: windowCallback, Instance: instance, Cursor: arrow, Name: overlayClass}
		wc.Size = uint32(unsafe.Sizeof(*wc))
		if r, _, e := registerClass.Call(uintptr(unsafe.Pointer(wc))); r == 0 {
			overlayClassErr = fmt.Errorf("RegisterClassExW: %w", e)
		}
	})
	if overlayClassErr != nil {
		return nil, overlayClassErr
	}
	ex := uintptr(exTopmost | exToolWindow)
	if !o.Opaque {
		ex |= exLayered
	}
	if !o.Activate {
		ex |= exNoActivate
	}
	if o.ClickThrough {
		ex |= exTransparent
	}
	b := o.Bounds
	hwnd, _, e := createWindow.Call(ex, uintptr(unsafe.Pointer(overlayClass)), 0, stylePopup,
		uintptr(b.Min.X), uintptr(b.Min.Y), uintptr(b.Dx()), uintptr(b.Dy()), 0, 0, instance, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", e)
	}
	w := &Window{Handle: hwnd, cursor: Arrow, overlay: &overlayState{
		bounds: b, opaque: o.Opaque, clickThru: o.ClickThrough, forwardClose: !o.Activate, activated: o.Activate, waits: o.Waits, countedActive: o.Activate,
	}}
	windows.Store(hwnd, w)
	// Without an IME keys come as themselves, as the brush keys over a drawing need, until TextInput asks for it.
	if err := associateIME(hwnd, false); err != nil {
		w.Close()
		return nil, err
	}
	if o.Excluded {
		if err := w.ExcludeFromCapture(true); err != nil {
			w.Close()
			return nil, err
		}
	}
	if o.Activate {
		captureForeground()
		overlayFocusMu.Lock()
		activeKeyOverlays++
		overlayFocusMu.Unlock()
	}
	// Layered windows stay invisible until their first UpdateLayeredWindowIndirect; opaque windows wait to call
	// ShowWindow until their first Present fills memDC so there is never an unpainted flash.
	if !o.Opaque {
		if o.Activate && !o.Waits {
			const show = 5
			showWindow.Call(hwnd, show)
			forceForeground(hwnd)
		} else {
			const showNoActivate = 4
			showWindow.Call(hwnd, showNoActivate)
		}
	}
	return w, nil
}

// Bounds is where the overlay is on the desktop.
func (w *Window) Bounds() image.Rectangle {
	if w.overlay == nil {
		return image.Rectangle{}
	}
	return w.overlay.bounds
}

// PresentLayered shows a premultiplied RGBA image the overlay's size, updating the screen within dirty only
// (everything when dirty is empty).
func (w *Window) PresentLayered(rgba []byte, width, height int, dirty image.Rectangle) error {
	if dirty.Empty() {
		return w.PresentLayeredRects(rgba, width, height, nil)
	}
	return w.PresentLayeredRects(rgba, width, height, []image.Rectangle{dirty})
}

// PresentLayeredRects shows a premultiplied RGBA image the overlay's size, updating only the given dirty rectangles
// (everything when rects is empty). Opaque overlays bypass WS_EX_LAYERED / UpdateLayeredWindowIndirect and BitBlt
// only the dirty rectangles from their persistent DIBSection for minimal DWM overhead on high-res displays.
func (w *Window) PresentLayeredRects(rgba []byte, width, height int, rects []image.Rectangle) error {
	o := w.overlay
	if o == nil {
		return errors.New("present: not an overlay")
	}
	if width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return errors.New("present: bad image")
	}
	full := image.Rect(0, 0, width, height)
	forceFull := false
	if o.size != full.Size() {
		if err := o.allocate(width, height); err != nil {
			return err
		}
		forceFull = true
	}
	var clean []image.Rectangle
	if forceFull || len(rects) == 0 {
		clean = []image.Rectangle{full}
	} else {
		clean = make([]image.Rectangle, 0, len(rects))
		for _, r := range rects {
			r = r.Intersect(full)
			if !r.Empty() {
				clean = append(clean, r)
			}
		}
		if len(clean) == 0 {
			return nil
		}
	}
	for _, r := range clean {
		swizzlePremulBGRA(o.bits, rgba, width, r)
	}
	if o.opaque {
		if !o.shown {
			o.shown = true
			if o.activated && !o.waits {
				const show = 5
				showWindow.Call(w.Handle, show)
				forceForeground(w.Handle)
			} else {
				const showNoActivate = 4
				showWindow.Call(w.Handle, showNoActivate)
			}
			clean = []image.Rectangle{full}
		}
		dc, _, _ := getDC.Call(w.Handle)
		if dc == 0 {
			return errors.New("present: GetDC failed")
		}
		defer releaseDC.Call(w.Handle, dc)
		const srccopy = 0x00CC0020
		for _, r := range clean {
			bitBlt.Call(dc, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()),
				o.memDC, uintptr(r.Min.X), uintptr(r.Min.Y), srccopy)
		}
		return nil
	}
	type point struct{ X, Y int32 }
	pos := point{int32(o.bounds.Min.X), int32(o.bounds.Min.Y)}
	size := point{int32(width), int32(height)}
	var src point
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, no flags, opaque constant alpha, AC_SRC_ALPHA
	commit := func(r image.Rectangle) error {
		rc := rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
		info := struct {
			Size  uint32
			Dst   uintptr
			DstPt *point
			Sz    *point
			Src   uintptr
			SrcPt *point
			Key   uint32
			Blend *[4]byte
			Flags uint32
			Dirty *rect
		}{Dst: 0, DstPt: &pos, Sz: &size, Src: o.memDC, SrcPt: &src, Blend: &blend, Flags: 2, Dirty: &rc} // ULW_ALPHA
		info.Size = uint32(unsafe.Sizeof(info))
		if res, _, e := updateLayeredIndirect.Call(w.Handle, uintptr(unsafe.Pointer(&info))); res == 0 {
			return fmt.Errorf("UpdateLayeredWindowIndirect: %w", e)
		}
		return nil
	}
	if len(clean) == 1 {
		return commit(clean[0])
	}
	var union image.Rectangle
	sumArea := 0
	for _, r := range clean {
		union = union.Union(r)
		sumArea += r.Dx() * r.Dy()
	}
	unionArea := union.Dx() * union.Dy()
	// When dirty strips are sparse (e.g. selection edges + distant tag), committing each strip avoids copying
	// megabytes of untouched interior through NtUserUpdateLayeredWindow.
	if len(clean) <= 8 && sumArea*3 < unionArea {
		for _, r := range clean {
			if err := commit(r); err != nil {
				return err
			}
		}
		return nil
	}
	return commit(union)
}

// paint handles WM_PAINT for an opaque overlay by blitting the invalidated rectangle from memDC.
func (o *overlayState) paint(hwnd uintptr) {
	type paintStruct struct {
		DC      uintptr
		Erase   int32
		Paint   rect
		Restore int32
		IncUpd  int32
		RGB     [32]byte
	}
	var ps paintStruct
	dc, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc != 0 {
		if o.memDC != 0 {
			r := image.Rect(int(ps.Paint.Left), int(ps.Paint.Top), int(ps.Paint.Right), int(ps.Paint.Bottom)).
				Intersect(image.Rect(0, 0, o.size.X, o.size.Y))
			if !r.Empty() {
				const srccopy = 0x00CC0020
				bitBlt.Call(dc, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()),
					o.memDC, uintptr(r.Min.X), uintptr(r.Min.Y), srccopy)
			}
		}
		endPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	}
}

// allocate makes the DIB section the overlay is drawn from.
func (o *overlayState) allocate(width, height int) error {
	o.release()
	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return errors.New("CreateCompatibleDC failed")
	}
	header := struct {
		Size                   uint32
		Width, Height          int32
		Planes, Bits           uint16
		Compression, ImageSize uint32
		X, Y                   int32
		Used, Important        uint32
	}{Size: 40, Width: int32(width), Height: -int32(height), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, e := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		deleteDC.Call(dc)
		return fmt.Errorf("CreateDIBSection: %w", e)
	}
	selectObject.Call(dc, bmp)
	o.memDC, o.bitmap, o.size = dc, bmp, image.Pt(width, height)
	o.bits = unsafe.Slice((*byte)(bits), width*height*4)
	return nil
}

func (o *overlayState) release() {
	if o.memDC != 0 {
		deleteDC.Call(o.memDC)
		deleteObject.Call(o.bitmap)
		o.memDC, o.bitmap, o.bits, o.size = 0, 0, nil, image.Point{}
	}
}

// SetClickThrough lets the mouse go through the overlay to the windows below, or catches it.
func (w *Window) SetClickThrough(on bool) {
	o := w.overlay
	if o == nil || o.clickThru == on {
		return
	}
	o.clickThru = on
	ex, _, _ := getWindowLong.Call(w.Handle, gwlExStyle)
	if on {
		ex |= exTransparent
	} else {
		ex &^= exTransparent
	}
	setWindowLong.Call(w.Handle, gwlExStyle, ex)
}

// swizzlePremulBGRA swaps red and blue while preserving premultiplied alpha across dirty,
// four bytes per word and parallelized in bands for large updates.
func swizzlePremulBGRA(dst, src []byte, width int, dirty image.Rectangle) {
	dx, dy := dirty.Dx(), dirty.Dy()
	if dx <= 0 || dy <= 0 {
		return
	}
	swapRows := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			off := (y*width + dirty.Min.X) * 4
			d := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(dst[off:]))), dx)
			s := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(src[off:]))), dx)
			for i, v := range s {
				d[i] = v&0xff00ff00 | (v>>16)&0xff | (v&0xff)<<16
			}
		}
	}
	const bandPixels = 1 << 18
	if dx*dy <= bandPixels || dy < 4 {
		swapRows(dirty.Min.Y, dirty.Max.Y)
		return
	}
	rowsPerBand := max(bandPixels/dx, 1)
	var wg sync.WaitGroup
	for y := dirty.Min.Y; y < dirty.Max.Y; y += rowsPerBand {
		y0, y1 := y, min(y+rowsPerBand, dirty.Max.Y)
		wg.Add(1)
		go func() {
			defer wg.Done()
			swapRows(y0, y1)
		}()
	}
	wg.Wait()
}

// closing updates activating-overlay focus tracking before DestroyWindow runs, returning any previous
// foreground window that should be restored once this overlay is destroyed.
func (o *overlayState) closing(hwnd uintptr) uintptr {
	if !o.countedActive {
		return 0
	}
	o.countedActive = false
	front, _, _ := getForeground.Call()
	overlayFocusMu.Lock()
	if activeKeyOverlays > 0 {
		activeKeyOverlays--
	}
	var restore uintptr
	if activeKeyOverlays == 0 && savedForeground != 0 {
		if front == hwnd || front == 0 {
			restore = savedForeground
		}
		savedForeground = 0
	}
	overlayFocusMu.Unlock()
	if restore == hwnd {
		return 0
	}
	return restore
}

// TakeKeyboard brings an overlay opened without Activate in front to take the keyboard, as drawing on the screen
// does, or gives the keyboard back to the window that had it. While it has the keyboard, a request to close (Alt+F4)
// closes the overlay rather than the app.
func (w *Window) TakeKeyboard(on bool) {
	o := w.overlay
	if o == nil || o.keyboard == on {
		return
	}
	o.keyboard, o.forwardClose = on, !on
	ex, _, _ := getWindowLong.Call(w.Handle, gwlExStyle)
	if on {
		captureForeground()
		if !o.countedActive {
			o.countedActive = true
			overlayFocusMu.Lock()
			activeKeyOverlays++
			overlayFocusMu.Unlock()
		}
		setWindowLong.Call(w.Handle, gwlExStyle, ex&^exNoActivate)
		forceForeground(w.Handle)
		return
	}
	setWindowLong.Call(w.Handle, gwlExStyle, ex|exNoActivate)
	restore := o.closing(w.Handle)
	restoreForeground(restore)
}

// Raise brings the overlay back to the front of the always-on-top windows, without activating it; one that has taken
// the keyboard takes it again, which a press on another of the app's overlays lets it do even when Windows refused
// it at first, as it may when another program was in front.
func (w *Window) Raise() {
	o := w.overlay
	if o == nil {
		return
	}
	const noSize, noMove, noActivate = 0x0001, 0x0002, 0x0010
	topmost := ^uintptr(0) // HWND_TOPMOST
	setWindowPos.Call(w.Handle, topmost, 0, 0, 0, 0, noSize|noMove|noActivate)
	if o.keyboard {
		setForeground.Call(w.Handle)
	}
}

// MoveOverlay puts the overlay at r, such as a toolbar being dragged.
func (w *Window) MoveOverlay(r image.Rectangle) {
	o := w.overlay
	if o == nil || r == o.bounds {
		return
	}
	o.bounds = r
	const noZOrder, noActivate = 0x0004, 0x0010
	setWindowPos.Call(w.Handle, 0, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), noZOrder|noActivate)
}

// TakeInput returns the overlay's input since the last call and starts collecting afresh.
func (w *Window) TakeInput() Input {
	in := w.input
	in.Pointer = append([]PointerEvent(nil), w.input.Pointer...)
	in.Keys = append([]KeyEvent(nil), w.input.Keys...)
	in.Up = append([]uint16(nil), w.input.Up...)
	in.Typed = append([]rune(nil), w.input.Typed...)
	in.Dropped, in.Hotkeys = nil, nil
	w.input.Pointer = w.input.Pointer[:0]
	w.input.Keys = w.input.Keys[:0]
	w.input.Up = w.input.Up[:0]
	w.input.Typed = w.input.Typed[:0]
	w.input.Wheel = 0
	in.Ctrl, in.Shift, in.Alt = held(0x11), held(0x10), held(0x12)
	return in
}

// PointerAt is where the mouse pointer is on the desktop, in physical pixels.
func PointerAt() image.Point {
	var p struct{ X, Y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return image.Pt(int(p.X), int(p.Y))
}

// Closed reports whether the overlay was asked to close, such as with Alt+F4.
func (w *Window) Closed() bool { return w.closed }
