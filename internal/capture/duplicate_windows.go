package capture

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Screenshots of whole displays come from the graphics card (DXGI Desktop Duplication): it hands over the picture it
// is showing in a few milliseconds, and every display at once, where GDI reads one display after another at some
// 35 ms each. What the card cannot give, for whatever reason, GDI reads as before.

var (
	d3d11            = syscall.NewLazyDLL("d3d11.dll")
	d3d11CreateDev   = d3d11.NewProc("D3D11CreateDevice")
	iidOutput1       = guid{0x00cddea8, 0x939b, 0x4b83, [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidOutput6       = guid{0x068346e8, 0xaaec, 0x4b84, [8]byte{0xad, 0xd7, 0x13, 0x7f, 0x51, 0x3f, 0x77, 0xa1}}
	iidD3D11Texture2 = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

// Method indexes in the interfaces of DXGI and Direct3D 11.
const (
	factoryIsCurrent             = 13
	output1Duplicate             = 22
	output6GetDesc1              = 27
	duplicationNextFrame         = 8
	duplicationRelease           = 14
	deviceCreateTexture2D        = 5
	contextMap                   = 14
	contextUnmap                 = 15
	contextCopyResource          = 47
	textureGetDesc               = 10
	rotationIdentity             = 1
	colourSpaceHDR               = 12 // DXGI_COLOR_SPACE_RGB_FULL_G2084_NONE_P2020
	formatBGRA                   = 87 // DXGI_FORMAT_B8G8R8A8_UNORM
	duplicateTimeout             = 50 * time.Millisecond
	dxgiWaitTimeout       uint32 = 0x887A0027
)

type outputDesc1 struct {
	outputDesc
	BitsPerColor uint32
	ColourSpace  uint32
	Primaries    [8]float32
	Luminance    [3]float32
}

type textureDesc struct {
	Width, Height, MipLevels, ArraySize, Format, SampleCount, SampleQuality, Usage, Bind, CPUAccess, Misc uint32
}

type frameInfo struct {
	LastPresent, LastMouseUpdate            int64
	AccumulatedFrames, Coalesced, Protected uint32
	PointerX, PointerY                      int32
	PointerVisible                          int32
	MetadataSize, PointerShapeSize          uint32
}

// duplicator reads one display through a device of its own, so displays are read at the same time.
type duplicator struct {
	output, device, context *object
}

func (d *duplicator) release() {
	d.output.release()
	d.context.release()
	d.device.release()
}

// duplicators are the devices kept between screenshots, by the display's GDI name: making them takes longer than a
// screenshot does without them.
var duplicators struct {
	sync.Mutex
	wanted  bool // WarmScreenshots was asked for, so they are made again when they no longer fit the displays
	factory *object
	of      map[string]*duplicator
}

// WarmScreenshots gets the graphics card ready for screenshots, so the first is as quick as the next. It takes up to
// a few hundred milliseconds the first time and nothing when all is ready; screenshots taken meanwhile use GDI.
func WarmScreenshots() {
	duplicators.Lock()
	defer duplicators.Unlock()
	duplicators.wanted = true
	if duplicatorsCurrent() {
		return
	}
	dropDuplicators()
	runtime.LockOSThread() // an apartment belongs to the thread
	defer runtime.UnlockOSThread()
	done, err := comApartment()
	if err != nil {
		return
	}
	defer done()
	var factory *object
	if hr := callProc(createFactory1, uintptr(unsafe.Pointer(&iidFactory1)), uintptr(unsafe.Pointer(&factory))); hresult("CreateDXGIFactory1", hr) != nil {
		return
	}
	duplicators.factory, duplicators.of = factory, map[string]*duplicator{}
	for a := uintptr(0); ; a++ {
		var adapter *object
		if int32(factory.call(factoryEnumAdapters1, a, uintptr(unsafe.Pointer(&adapter)))) < 0 {
			return
		}
		for o := uintptr(0); ; o++ {
			var output *object
			if int32(adapter.call(adapterEnumOutputs, o, uintptr(unsafe.Pointer(&output)))) < 0 {
				break
			}
			var desc outputDesc
			if int32(output.call(outputGetDesc, uintptr(unsafe.Pointer(&desc)))) >= 0 && desc.Attached != 0 {
				if d := newDuplicator(adapter, output); d != nil {
					duplicators.of[syscall.UTF16ToString(desc.DeviceName[:])] = d
				}
			}
			output.release()
		}
		adapter.release()
	}
}

// duplicatorsCurrent reports whether the devices kept still belong to the displays as they are now.
func duplicatorsCurrent() bool {
	return duplicators.factory != nil && duplicators.factory.call(factoryIsCurrent) != 0
}

func dropDuplicators() {
	for _, d := range duplicators.of {
		d.release()
	}
	duplicators.factory.release()
	duplicators.factory, duplicators.of = nil, nil
}

func newDuplicator(adapter, output *object) *duplicator {
	d := &duplicator{}
	if int32(output.call(0, uintptr(unsafe.Pointer(&iidOutput1)), uintptr(unsafe.Pointer(&d.output)))) < 0 {
		return nil
	}
	const driverUnknown, bgraSupport, sdkVersion = 0, 0x20, 7
	hr := callProc(d3d11CreateDev, uintptr(unsafe.Pointer(adapter)), driverUnknown, 0, bgraSupport, 0, 0, sdkVersion,
		uintptr(unsafe.Pointer(&d.device)), 0, uintptr(unsafe.Pointer(&d.context)))
	if int32(hr) < 0 {
		d.release()
		return nil
	}
	return d
}

// heldFrame is a display's picture as the card handed it over, readable until it is let go.
type heldFrame struct {
	d       *duplicator
	staging *object
	pix     []byte // BGRA rows, stride bytes apart
	stride  int
}

func (f *heldFrame) release() {
	f.d.context.call(contextUnmap, uintptr(unsafe.Pointer(f.staging)), 0)
	f.staging.release()
}

// duplicateDisplays takes the picture of every display at the same moment, nil for one the card cannot give. The
// caller lets go of the frames, then calls done.
func duplicateDisplays(displays []Display) (frames []*heldFrame, done func()) {
	frames = make([]*heldFrame, len(displays))
	if !duplicators.TryLock() {
		return frames, func() {} // still being made ready
	}
	if !duplicatorsCurrent() {
		wanted := duplicators.wanted
		duplicators.Unlock()
		if wanted {
			go WarmScreenshots() // for the next one
		}
		return frames, func() {}
	}
	errs := make([]error, len(displays))
	var wg sync.WaitGroup
	for i, d := range displays {
		if dup := duplicators.of[d.Device]; dup != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				frames[i], errs[i] = dup.frame(d)
			}()
		}
	}
	wg.Wait()
	return frames, func() {
		broken := false
		for _, err := range errs {
			broken = broken || err != nil
		}
		if broken { // a device that was lost stays lost
			dropDuplicators()
		}
		duplicators.Unlock()
		if broken {
			go WarmScreenshots()
		}
	}
}

// frame copies what the display shows now into memory. Neither a frame nor an error means this display is not one to
// read this way, or did not answer in time.
func (d *duplicator) frame(want Display) (*heldFrame, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Duplication is refused to a thread that is not aware of each monitor's DPI.
	if prev, _, _ := setThreadDpiContext.Call(perMonitorV2); prev != 0 {
		defer setThreadDpiContext.Call(prev)
	}
	if !d.plain() {
		return nil, nil
	}
	var dup *object
	if err := hresult("DuplicateOutput", d.output.call(output1Duplicate, uintptr(unsafe.Pointer(d.device)), uintptr(unsafe.Pointer(&dup)))); err != nil {
		return nil, err
	}
	defer dup.release()
	for end := time.Now().Add(duplicateTimeout); ; {
		left := time.Until(end).Milliseconds()
		if left <= 0 {
			return nil, nil
		}
		var info frameInfo
		var res *object
		hr := dup.call(duplicationNextFrame, uintptr(left), uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&res)))
		if uint32(hr) == dxgiWaitTimeout {
			return nil, nil
		}
		if err := hresult("AcquireNextFrame", hr); err != nil {
			return nil, err
		}
		// The first may come before the display's picture has: only the pointer, over black.
		if info.LastPresent == 0 {
			res.release()
			dup.call(duplicationRelease)
			continue
		}
		f, err := d.read(res, want)
		res.release()
		dup.call(duplicationRelease)
		return f, err
	}
}

// plain reports whether the display's picture is as it is on the desktop: not turned, and not in HDR, whose colours
// would be the card's own idea of them.
func (d *duplicator) plain() bool {
	var o6 *object
	if int32(d.output.call(0, uintptr(unsafe.Pointer(&iidOutput6)), uintptr(unsafe.Pointer(&o6)))) >= 0 {
		defer o6.release()
		var desc outputDesc1
		return int32(o6.call(output6GetDesc1, uintptr(unsafe.Pointer(&desc)))) >= 0 && desc.Rotation == rotationIdentity && desc.ColourSpace != colourSpaceHDR
	}
	var desc outputDesc // Windows before 10 1803 cannot tell
	return int32(d.output.call(outputGetDesc, uintptr(unsafe.Pointer(&desc)))) >= 0 && desc.Rotation == rotationIdentity
}

func (d *duplicator) read(res *object, want Display) (*heldFrame, error) {
	var tex *object
	if err := hresult("ID3D11Texture2D", res.call(0, uintptr(unsafe.Pointer(&iidD3D11Texture2)), uintptr(unsafe.Pointer(&tex)))); err != nil {
		return nil, err
	}
	defer tex.release()
	var desc textureDesc
	tex.call(textureGetDesc, uintptr(unsafe.Pointer(&desc)))
	if desc.Format != formatBGRA || int(desc.Width) != want.Width || int(desc.Height) != want.Height {
		return nil, fmt.Errorf("a picture of %d×%d in format %d for a display of %d×%d", desc.Width, desc.Height, desc.Format, want.Width, want.Height)
	}
	const usageStaging, cpuRead, mapRead = 3, 0x20000, 1
	desc.MipLevels, desc.Usage, desc.Bind, desc.CPUAccess, desc.Misc = 1, usageStaging, 0, cpuRead, 0
	f := &heldFrame{d: d}
	if err := hresult("CreateTexture2D", d.device.call(deviceCreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&f.staging)))); err != nil {
		return nil, err
	}
	d.context.call(contextCopyResource, uintptr(unsafe.Pointer(f.staging)), uintptr(unsafe.Pointer(tex)))
	var mapped struct {
		Data                 unsafe.Pointer
		RowPitch, DepthPitch uint32
	}
	if err := hresult("Map", d.context.call(contextMap, uintptr(unsafe.Pointer(f.staging)), 0, mapRead, 0, uintptr(unsafe.Pointer(&mapped)))); err != nil {
		f.staging.release()
		return nil, err
	}
	f.stride = int(mapped.RowPitch)
	f.pix = unsafe.Slice((*byte)(mapped.Data), f.stride*(want.Height-1)+want.Width*4)
	return f, nil
}
