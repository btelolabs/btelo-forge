package screentext

import (
	"image"
	"syscall"
	"unsafe"

	"github.com/btelolabs/btelo-forge/internal/com"
)

var (
	oleaut32          = syscall.NewLazyDLL("oleaut32.dll")
	sysFreeString     = oleaut32.NewProc("SysFreeString")
	sysStringLen      = oleaut32.NewProc("SysStringLen")
	safeArrayAccess   = oleaut32.NewProc("SafeArrayAccessData")
	safeArrayUnaccess = oleaut32.NewProc("SafeArrayUnaccessData")
	safeArrayUBound   = oleaut32.NewProc("SafeArrayGetUBound")
	safeArrayDestroy  = oleaut32.NewProc("SafeArrayDestroy")

	combase            = syscall.NewLazyDLL("combase.dll")
	roGetFactory       = combase.NewProc("RoGetActivationFactory")
	windowsCreate      = combase.NewProc("WindowsCreateString")
	windowsDelete      = combase.NewProc("WindowsDeleteString")
	windowsRawBuffer   = combase.NewProc("WindowsGetStringRawBuffer")
	user32             = syscall.NewLazyDLL("user32.dll")
	windowFromPoint    = user32.NewProc("WindowFromPoint")
	windowThreadProcID = user32.NewProc("GetWindowThreadProcessId")
	getAncestor        = user32.NewProc("GetAncestor")
)

// bstr reads and frees a BSTR.
func bstr(p *uint16) string {
	if p == nil {
		return ""
	}
	defer sysFreeString.Call(uintptr(unsafe.Pointer(p)))
	n, _, _ := sysStringLen.Call(uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// rectsOf reads and frees a SAFEARRAY of doubles holding rectangles as left, top, width and height.
func rectsOf(sa uintptr) []image.Rectangle {
	if sa == 0 {
		return nil
	}
	defer safeArrayDestroy.Call(sa)
	var upper int32
	if com.HResult("SafeArrayGetUBound", must(safeArrayUBound.Call(sa, 1, uintptr(unsafe.Pointer(&upper))))) != nil || upper < 0 {
		return nil
	}
	var data unsafe.Pointer
	if com.HResult("SafeArrayAccessData", must(safeArrayAccess.Call(sa, uintptr(unsafe.Pointer(&data))))) != nil || data == nil {
		return nil
	}
	defer safeArrayUnaccess.Call(sa)
	v := unsafe.Slice((*float64)(data), int(upper)+1)
	var out []image.Rectangle
	for i := 0; i+3 < len(v); i += 4 {
		r := image.Rect(int(v[i]), int(v[i+1]), int(v[i]+v[i+2]+0.5), int(v[i+1]+v[i+3]+0.5))
		if !r.Empty() {
			out = append(out, r)
		}
	}
	return out
}

func must(r, _ uintptr, _ error) uintptr { return r }

// hstring is a Windows Runtime string made from s; free it with deleteHString.
func hstring(s string) (uintptr, error) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := windowsCreate.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h, com.HResult("WindowsCreateString", hr)
}

func deleteHString(h uintptr) {
	if h != 0 {
		windowsDelete.Call(h)
	}
}

// goString reads and frees a Windows Runtime string.
func goString(h uintptr) string {
	if h == 0 {
		return ""
	}
	defer deleteHString(h)
	var n uint32
	p, _, _ := windowsRawBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	if p == 0 {
		return ""
	}
	// The buffer belongs to the string, which lives until it is deleted after this returns.
	return syscall.UTF16ToString(unsafe.Slice(*(**uint16)(unsafe.Pointer(&p)), n))
}

// activationFactory is the factory or statics interface iid of the Windows Runtime class named class.
func activationFactory(class string, iid com.GUID) (*com.Object, error) {
	h, err := hstring(class)
	if err != nil {
		return nil, err
	}
	defer deleteHString(h)
	var out *com.Object
	hr, _, _ := roGetFactory.Call(h, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out)))
	if err := com.HResult("RoGetActivationFactory "+class, hr); err != nil {
		return nil, err
	}
	return out, nil
}

// pointArgs passes a POINT by value: in one register on 64-bit systems, as two words on 32-bit ones.
func pointArgs(pt image.Point) []uintptr {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		return []uintptr{uintptr(uint32(int32(pt.X))) | uintptr(uint32(int32(pt.Y)))<<32}
	}
	return []uintptr{uintptr(int32(pt.X)), uintptr(int32(pt.Y))}
}

// ownWindowAt reports whether the window at pt belongs to this process, whose windows are drawn by the program
// itself and have no text to give, so asking them only costs time.
func ownWindowAt(pt image.Point) bool {
	hwnd, _, _ := windowFromPoint.Call(pointArgs(pt)...)
	if hwnd == 0 {
		return false
	}
	const gaRoot = 2
	if root, _, _ := getAncestor.Call(hwnd, gaRoot); root != 0 {
		hwnd = root
	}
	var pid uint32
	windowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid == uint32(syscall.Getpid())
}
