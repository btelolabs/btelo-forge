package capture

import "testing"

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
