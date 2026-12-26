package capture

import (
	"bytes"
	"context"
	"image"
	"testing"
	"time"
)

// bgraToRGBA swaps blue and red and makes every pixel opaque, also past one band, where it works in parallel.
func TestBGRAToRGBAConversion(t *testing.T) {
	const n = 1<<18 + 37
	src := make([]byte, n*4)
	dst := make([]byte, n*4)
	for i := 0; i < n; i++ {
		src[i*4+0] = byte(i)      // B
		src[i*4+1] = byte(i >> 3) // G
		src[i*4+2] = byte(i >> 6) // R
		src[i*4+3] = 0            // GDI leaves alpha undefined
	}
	bgraToRGBA(dst, src)
	for _, i := range []int{0, 1, 1<<18 - 1, 1 << 18, n - 1} {
		d, s := dst[i*4:i*4+4], src[i*4:i*4+4]
		if d[0] != s[2] || d[1] != s[1] || d[2] != s[0] || d[3] != 255 {
			t.Fatalf("at %d: RGBA %v from BGRA %v", i, d, s)
		}
	}
}

func TestBGRAToRGBAAndDimConversion(t *testing.T) {
	const n = 1<<18 + 53
	src := make([]byte, n*4)
	dst := make([]byte, n*4)
	dim := make([]byte, n*4)
	for i := 0; i < n; i++ {
		src[i*4+0] = byte(i * 3)  // B
		src[i*4+1] = byte(i * 7)  // G
		src[i*4+2] = byte(i * 11) // R
		src[i*4+3] = 0
	}
	bgraToRGBAAndDim(dst, dim, src)
	for _, i := range []int{0, 1, 1<<18 - 1, 1 << 18, n - 1} {
		d, m, s := dst[i*4:i*4+4], dim[i*4:i*4+4], src[i*4:i*4+4]
		if d[0] != s[2] || d[1] != s[1] || d[2] != s[0] || d[3] != 255 {
			t.Fatalf("rgba at %d: got %v from BGRA %v", i, d, s)
		}
		wantR := byte((uint32(s[2]) * 140) >> 8)
		wantG := byte((uint32(s[1]) * 140) >> 8)
		wantB := byte((uint32(s[0]) * 140) >> 8)
		if m[0] != wantR || m[1] != wantG || m[2] != wantB || m[3] != 255 {
			t.Fatalf("dim at %d: got %v, want [%d %d %d 255]", i, m, wantR, wantG, wantB)
		}
	}
}

func TestDisplaysMatch(t *testing.T) {
	if DisplaysMatch(nil) {
		t.Fatal("empty display list matched")
	}
	ds, err := Displays()
	if err != nil {
		t.Skip(err)
	}
	if !DisplaysMatch(ds) {
		t.Errorf("DisplaysMatch failed for current displays: %+v", ds)
	}
	altered := append([]Display(nil), ds...)
	altered[0].Width += 100
	if DisplaysMatch(altered) {
		t.Error("DisplaysMatch accepted altered display width")
	}
}

// grabAll takes every display as a screenshot does.
func grabAll(t *testing.T, ds []Display, cursor bool) (snaps, dimmed []*image.RGBA) {
	t.Helper()
	err := GrabDisplays(context.Background(), ds, cursor, true, func(i int, snap, dim *image.RGBA, err error) {
		if err != nil {
			t.Skip("no desktop to read: ", err)
		}
		if i != len(snaps) {
			t.Fatalf("display %d came after %d others", i, len(snaps))
		}
		snaps, dimmed = append(snaps, snap), append(dimmed, dim)
	})
	if err != nil {
		t.Fatal(err)
	}
	return snaps, dimmed
}

// Every display comes whole and in order, with its darkened copy made from the same pixels, from the card and from GDI.
func TestEveryDisplayIsGrabbedWithItsDarkenedCopy(t *testing.T) {
	ds, err := Displays()
	if err != nil || len(ds) == 0 {
		t.Skip("no display: ", err)
	}
	for _, from := range []string{"card", "desktop"} {
		t.Run(from, func(t *testing.T) {
			WarmScreenshots()
			if from == "desktop" {
				duplicators.Lock() // the card is busy: GDI reads
				defer duplicators.Unlock()
			}
			snaps, dimmed := grabAll(t, ds, true)
			for i, d := range ds {
				if size := (image.Point{X: d.Width, Y: d.Height}); snaps[i].Rect.Size() != size || dimmed[i].Rect.Size() != size {
					t.Fatalf("display %d is %v, its pictures %v and %v", i, size, snaps[i].Rect, dimmed[i].Rect)
				}
				for at := 0; at < len(snaps[i].Pix); at += 4 * 997 {
					for c := range 3 {
						if got, want := dimmed[i].Pix[at+c], byte(int(snaps[i].Pix[at+c])*140>>8); got != want {
							t.Fatalf("display %d, byte %d: dimmed to %d, want %d", i, at+c, got, want)
						}
					}
				}
			}
		})
	}
}

// The card's picture is the one GDI reads, pointer and all. The desktop may change between the two, so one good pair
// of a few is enough.
func TestTheCardAndGDISeeTheSameDesktop(t *testing.T) {
	ds, err := Displays()
	if err != nil || len(ds) == 0 {
		t.Skip("no display: ", err)
	}
	WarmScreenshots()
	for i, d := range ds {
		best, taken := 1.0, false
		for range 6 {
			frames, done := duplicateDisplays(ds[i : i+1])
			taken = taken || frames[0] != nil
			if frames[0] != nil {
				frames[0].release()
			}
			done()
			fast, _ := grabAll(t, ds[i:i+1], true)
			slow, err := grabScreen(d, image.Rect(0, 0, d.Width, d.Height), true, false)
			if err != nil {
				t.Skip("no desktop to read: ", err)
			}
			off := 0
			for at := 0; at < len(slow.Pix); at += 4 {
				if [4]byte(slow.Pix[at:at+4]) != [4]byte(fast[0].Pix[at:at+4]) {
					off++
				}
			}
			best = min(best, float64(off)/float64(d.Width*d.Height))
		}
		if !taken {
			t.Logf("%s is read by GDI only", d.Device)
			continue
		}
		t.Logf("%s: at best %.4f%% of the pixels differ", d.Device, best*100)
		if best > .1 {
			t.Errorf("%s: %.1f%% of the pixels differ", d.Device, best*100)
		}
	}
}

// Rows a graphics card pads are read as rows without padding are.
func TestPaddedRowsAreRead(t *testing.T) {
	const w, h, stride = 700, 900, 700*4 + 64
	src, tight := make([]byte, stride*h), make([]byte, 0, w*h*4)
	for i := range src {
		src[i] = byte(i * 7 / 3)
	}
	for y := range h {
		tight = append(tight, src[y*stride:y*stride+w*4]...)
	}
	r := image.Rect(0, 0, w, h)
	got, gotDim, want, wantDim := image.NewRGBA(r), image.NewRGBA(r), image.NewRGBA(r), image.NewRGBA(r)
	bgraRowsToRGBAAndDim(got, gotDim, src[:stride*(h-1)+w*4], stride) // the last row has no padding after it
	bgraToRGBAAndDim(want.Pix, wantDim.Pix, tight)
	if !bytes.Equal(got.Pix, want.Pix) || !bytes.Equal(gotDim.Pix, wantDim.Pix) {
		t.Error("padded rows came out different")
	}
}

func BenchmarkGrabDisplays(b *testing.B) {
	ds, err := Displays()
	if err != nil || len(ds) == 0 {
		b.Skip("no display: ", err)
	}
	for _, from := range []string{"card", "desktop"} {
		b.Run(from, func(b *testing.B) {
			WarmScreenshots()
			if from == "desktop" {
				duplicators.Lock()
				defer duplicators.Unlock()
			}
			var first time.Duration
			for range b.N {
				start := time.Now()
				GrabDisplays(context.Background(), ds, true, false, func(i int, _, _ *image.RGBA, _ error) {
					if i == 0 {
						first += time.Since(start)
					}
				})
			}
			b.ReportMetric(float64(first.Microseconds())/1000/float64(b.N), "ms-to-first")
		})
	}
}
