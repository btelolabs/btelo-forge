package com

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	ole32          = syscall.NewLazyDLL("ole32.dll")
	coInitialize   = ole32.NewProc("CoInitializeEx")
	coUninitialize = ole32.NewProc("CoUninitialize")
	coCreate       = ole32.NewProc("CoCreateInstance")
	coTaskMemFree  = ole32.NewProc("CoTaskMemFree")
)

// GUID is a class or interface identifier, laid out as Windows has it.
type GUID struct {
	Data1        uint32
	Data2, Data3 uint16
	Data4        [8]byte
}

// MustGUID parses a GUID written as 8-4-4-4-12 hexadecimal digits; it is for the identifiers written in the code.
func MustGUID(s string) GUID {
	parts := strings.Split(s, "-")
	if len(parts) != 5 || len(parts[0]) != 8 || len(parts[1]) != 4 || len(parts[2]) != 4 || len(parts[3]) != 4 || len(parts[4]) != 12 {
		panic("bad GUID " + s)
	}
	num := func(p string, bits int) uint64 {
		v, err := strconv.ParseUint(p, 16, bits)
		if err != nil {
			panic("bad GUID " + s)
		}
		return v
	}
	g := GUID{Data1: uint32(num(parts[0], 32)), Data2: uint16(num(parts[1], 16)), Data3: uint16(num(parts[2], 16))}
	tail := parts[3] + parts[4]
	for i := range g.Data4 {
		g.Data4[i] = byte(num(tail[2*i:2*i+2], 8))
	}
	return g
}

// Object is a COM interface pointer: its first word points at the method table.
type Object struct{ vtbl *[64]uintptr }

// Call invokes method i of o, whose first argument is o itself, and returns the HRESULT. A pointer passed as an
// argument must be converted to uintptr in the call itself, so that what it points at is kept in place until the
// call returns: the directive below makes such a value escape, where it would otherwise stay on a stack that can
// move before the method writes through it.
//
//go:uintptrescapes
func (o *Object) Call(i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

// Release lets go of o; a nil o is nothing to let go of.
func (o *Object) Release() {
	if o != nil {
		o.Call(2)
	}
}

// Query asks o for another of its interfaces.
func (o *Object) Query(iid *GUID) (*Object, error) {
	return o.Out("QueryInterface", 0, uintptr(unsafe.Pointer(iid)))
}

// Out calls method i of o with the address of an interface pointer as its last argument, and returns it; a call
// that succeeds without giving one is ErrNoInterface. The address is converted in each call itself (see Call), and
// what args point at is kept until it returns.
//
//go:uintptrescapes
func (o *Object) Out(op string, i int, args ...uintptr) (*Object, error) {
	var out *Object
	var hr uintptr
	switch len(args) {
	case 0:
		hr = o.Call(i, uintptr(unsafe.Pointer(&out)))
	case 1:
		hr = o.Call(i, args[0], uintptr(unsafe.Pointer(&out)))
	case 2:
		hr = o.Call(i, args[0], args[1], uintptr(unsafe.Pointer(&out)))
	case 3:
		hr = o.Call(i, args[0], args[1], args[2], uintptr(unsafe.Pointer(&out)))
	default:
		panic("com: Out takes at most three arguments before the object")
	}
	if err := HResult(op, hr); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("%s: %w", op, ErrNoInterface)
	}
	return out, nil
}

// OutString calls method i of o with the address of a string the method allocates as its last argument, and
// returns it, freed; what args point at is kept until it returns.
//
//go:uintptrescapes
func (o *Object) OutString(op string, i int, args ...uintptr) (string, error) {
	var out *uint16
	var hr uintptr
	switch len(args) {
	case 0:
		hr = o.Call(i, uintptr(unsafe.Pointer(&out)))
	case 1:
		hr = o.Call(i, args[0], uintptr(unsafe.Pointer(&out)))
	default:
		panic("com: OutString takes at most one argument before the string")
	}
	if err := HResult(op, hr); err != nil {
		return "", err
	}
	return TaskString(out), nil
}

// ErrNoInterface is a call that succeeded without giving the object it was to give.
var ErrNoInterface = errors.New("the call gave no object")

// HResult turns a failed HRESULT into an error naming the call.
func HResult(op string, hr uintptr) error {
	if int32(hr) >= 0 {
		return nil
	}
	return &Error{Op: op, Code: uint32(hr)}
}

// Error is a call that failed, and the HRESULT it gave.
type Error struct {
	Op   string
	Code uint32
}

func (e *Error) Error() string { return fmt.Sprintf("%s: 0x%08X", e.Op, e.Code) }

// Apartment joins the calling OS thread to the multithreaded apartment; the caller has locked the thread and calls
// the returned function when done. A thread already in the single-threaded one stays there.
func Apartment() (func(), error) {
	const multithreaded, changedMode = 0x0, 0x80010106
	hr, _, _ := coInitialize.Call(0, multithreaded)
	if uint32(hr) == changedMode {
		return func() {}, nil
	}
	if err := HResult("CoInitializeEx", hr); err != nil {
		return nil, err
	}
	return func() { coUninitialize.Call() }, nil
}

// Create makes a COM object of class clsid, asking for interface iid.
func Create(clsid, iid GUID) (*Object, error) {
	const inprocServer = 0x1
	var out *Object
	hr, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, inprocServer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out)))
	if err := HResult("CoCreateInstance", hr); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("CoCreateInstance: %w", ErrNoInterface)
	}
	return out, nil
}

// TaskString reads and frees a string allocated with CoTaskMemAlloc; nil is "".
func TaskString(p *uint16) string {
	if p == nil {
		return ""
	}
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*n)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// Str is s as a string Windows reads, for the length of one call; a string holding a zero is cut there.
func Str(s string) *uint16 {
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}
