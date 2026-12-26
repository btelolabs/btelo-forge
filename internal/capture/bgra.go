package capture

import (
	"image"
	"sync"
	"unsafe"
)

// bgraToRGBA swaps blue and red and sets every pixel opaque, four bytes at a time, in parallel bands.
func bgraToRGBA(dst, src []byte) {
	if len(dst) < 4 || len(src) < len(dst) {
		return
	}
	d := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(dst))), len(dst)/4)
	s := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(src))), len(dst)/4)
	swap := func(d, s []uint32) {
		for i, v := range s {
			d[i] = v&0x0000ff00 | v>>16&0xff | v&0xff<<16 | 0xff000000
		}
	}
	const band = 1 << 18
	if len(s) <= band {
		swap(d, s)
		return
	}
	var wg sync.WaitGroup
	for from := 0; from < len(s); from += band {
		to := min(from+band, len(s))
		wg.Add(1)
		go func() {
			defer wg.Done()
			swap(d[from:to], s[from:to])
		}()
	}
	wg.Wait()
}

// bgraToRGBAAndDim converts BGRA src into opaque RGBA dst and darkened (~55% brightness) opaque RGBA dim in a
// single parallel pass over src, halving memory reads for frozen multi-monitor screenshots.
func bgraToRGBAAndDim(dst, dim, src []byte) {
	if len(dst) < 4 || len(src) < len(dst) || len(dim) < len(dst) {
		return
	}
	d := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(dst))), len(dst)/4)
	m := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(dim))), len(dst)/4)
	s := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(src))), len(dst)/4)
	convert := func(d, m, s []uint32) {
		for i, v := range s {
			rgba := v&0x0000ff00 | v>>16&0xff | v&0xff<<16 | 0xff000000
			d[i] = rgba
			rb := ((rgba & 0x00ff00ff) * 140) >> 8
			g := ((rgba >> 8) & 0x000000ff) * 140
			m[i] = (rb & 0x00ff00ff) | (g & 0x0000ff00) | 0xff000000
		}
	}
	const band = 1 << 18
	if len(s) <= band {
		convert(d, m, s)
		return
	}
	var wg sync.WaitGroup
	for from := 0; from < len(s); from += band {
		to := min(from+band, len(s))
		wg.Add(1)
		go func() {
			defer wg.Done()
			convert(d[from:to], m[from:to], s[from:to])
		}()
	}
	wg.Wait()
}

// bgraRowsToRGBAAndDim is bgraToRGBAAndDim for rows of BGRA stride bytes apart, as a graphics card lays them out.
func bgraRowsToRGBAAndDim(dst, dim *image.RGBA, src []byte, stride int) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	if stride == w*4 {
		bgraToRGBAAndDim(dst.Pix, dim.Pix, src)
		return
	}
	step := max(1<<18/max(w, 1), 1)
	var wg sync.WaitGroup
	for from := 0; from < h; from += step {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := from; y < min(from+step, h); y++ {
				at := y * dst.Stride
				bgraToRGBAAndDim(dst.Pix[at:at+w*4], dim.Pix[at:at+w*4], src[y*stride:])
			}
		}()
	}
	wg.Wait()
}
