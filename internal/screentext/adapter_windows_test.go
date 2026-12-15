package screentext

import (
	"context"
	"image"
	"image/color"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/btelolabs/btelo-forge/internal/com"
	"github.com/btelolabs/btelo-forge/internal/gfx"
)

var (
	createWindowEx   = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	sendMessage      = user32.NewProc("SendMessageW")
	peekMessage      = user32.NewProc("PeekMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	clientToScreen   = user32.NewProc("ClientToScreen")
	setDpiContext    = user32.NewProc("SetProcessDpiAwarenessContext")
	createFont       = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateFontW")
	deleteObject     = syscall.NewLazyDLL("gdi32.dll").NewProc("DeleteObject")
)

func TestMain(m *testing.M) {
	// As the program is: pointer, windows and pictures of the screen all in physical pixels.
	const perMonitorV2 = ^uintptr(3)
	setDpiContext.Call(perMonitorV2)
	os.Exit(m.Run())
}

// shownText is a window over everything showing text in a Win32 edit box, whose thread answers its messages, as a
// program's window does while the reader asks it for its text.
type shownText struct {
	hwnd uintptr
	text string
	done chan struct{}
	quit chan struct{}
}

func showText(t *testing.T, text string) *shownText {
	t.Helper()
	s := &shownText{text: text, done: make(chan struct{}), quit: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(s.done)
		const (
			wsPopup, wsVisible, wsBorder = 0x80000000, 0x10000000, 0x00800000
			esReadOnly                   = 0x0800
			wsExTopmost, wsExToolWindow  = 0x8, 0x80
			wmSetFont                    = 0x30
		)
		class, _ := syscall.UTF16PtrFromString("EDIT")
		body, _ := syscall.UTF16PtrFromString(text)
		hwnd, _, err := createWindowEx.Call(wsExTopmost|wsExToolWindow, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(body)),
			wsPopup|wsVisible|wsBorder|esReadOnly, 120, 160, 900, 70, 0, 0, 0, 0)
		if hwnd == 0 {
			ready <- err
			return
		}
		face, _ := syscall.UTF16PtrFromString("Segoe UI")
		font, _, _ := createFont.Call(^uintptr(30-1), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face))) // 30 pixels, ClearType
		sendMessage.Call(hwnd, wmSetFont, font, 1)
		s.hwnd = hwnd
		ready <- nil
		var msg [48]byte
		for {
			select {
			case <-s.quit:
				destroyWindow.Call(hwnd)
				deleteObject.Call(font)
				return
			default:
			}
			for {
				const pmRemove = 1
				if r, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove); r == 0 {
					break
				}
				translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
				dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	if err := <-ready; err != nil {
		t.Fatalf("the window did not open: %v", err)
	}
	t.Cleanup(func() { close(s.quit); <-s.done })
	time.Sleep(300 * time.Millisecond) // drawn and composed on the screen
	return s
}

// pointIn is a point a third of the way into the word in the edit box, on the desktop.
func (s *shownText) pointIn(t *testing.T, word string) image.Point {
	t.Helper()
	at := strings.Index(s.text, word)
	if at < 0 {
		t.Fatalf("%q is not shown", word)
	}
	const emPosFromChar = 0xd6
	units := func(s string) int { return len(syscall.StringToUTF16(s)) - 1 } // without the terminating zero
	start := units(s.text[:at])
	end := start + units(word) - 1 // the word's last character
	pos := func(i int) image.Point {
		r, _, _ := sendMessage.Call(s.hwnd, emPosFromChar, uintptr(i), 0)
		p := struct{ X, Y int32 }{int32(int16(r)), int32(int16(r >> 16))}
		clientToScreen.Call(s.hwnd, uintptr(unsafe.Pointer(&p)))
		return image.Pt(int(p.X), int(p.Y))
	}
	a, b := pos(start), pos(end)
	return image.Pt(a.X+(b.X-a.X)/3, a.Y+15)
}

// onThread runs fn on a thread in the apartment the reader's own thread is in.
func onThread(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		leave, err := com.Apartment()
		if err != nil {
			t.Error(err)
			return
		}
		defer leave()
		fn()
	}()
	<-done
}

func TestAProgramGivesTheWordUnderThePointer(t *testing.T) {
	s := showText(t, "The ephemeral nature of fame, isn't it?")
	onThread(t, func() {
		w := &worker{own: func(image.Point) bool { return false }}
		defer w.close()
		for _, want := range []string{"ephemeral", "fame", "isn't"} {
			pt := s.pointIn(t, want)
			got, err := w.read(context.Background(), pt)
			if err != nil {
				t.Fatalf("%s: %v", want, err)
			}
			if got.Text != want || got.Source != Accessibility || !pt.In(got.Box.Inset(-2)) {
				t.Errorf("%s: got %+v at %v", want, got, pt)
			}
			if got.Line != s.text || got.Line[got.Index:got.Index+len(got.Text)] != want {
				t.Errorf("%s: line %q at %d", want, got.Line, got.Index)
			}
		}
	})
}

func TestAWordIsRecognisedOnTheScreenWhenTheProgramGivesNoText(t *testing.T) {
	s := showText(t, "Translation helps you understand unfamiliar vocabulary")
	onThread(t, func() {
		w := &worker{own: func(image.Point) bool { return true }} // as over this program's own windows
		defer w.close()
		for _, want := range []string{"understand", "unfamiliar", "vocabulary"} {
			pt := s.pointIn(t, want)
			start := time.Now()
			got, err := w.read(context.Background(), pt)
			if err != nil {
				t.Fatalf("%s: %v", want, err)
			}
			t.Logf("%s read in %v", want, time.Since(start).Round(time.Millisecond))
			if got.Text != want || got.Source != Recognized || !pt.In(got.Box.Inset(-3)) {
				t.Errorf("%s: got %+v at %v", want, got, pt)
			}
			// The line is what is in sight around the pointer, enough of it to say what the word means there.
			if !strings.Contains(got.Line, "understand unfamiliar vocabulary") || got.Line[got.Index:got.Index+len(got.Text)] != want {
				t.Errorf("%s: line %q at %d", want, got.Line, got.Index)
			}
		}
	})
}

func TestTheAdapterAnswersFromItsOwnThreadAndCloses(t *testing.T) {
	s := showText(t, "Reading happens elsewhere")
	r := NewAdapter()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// The window is this program's, so the reader recognises it on the screen.
	got, err := r.WordAt(ctx, s.pointIn(t, "elsewhere"))
	if err != nil || got.Text != "elsewhere" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := r.WordAt(ctx, image.Pt(-100000, -100000)); err != ErrNoText {
		t.Fatalf("off every display: %v", err)
	}
	r.Close()
	if _, err := r.WordAt(ctx, image.Pt(0, 0)); err != errClosed {
		t.Fatalf("after closing: %v", err)
	}
}

// drawn is a picture of a line of text, as on a white page, with where each of its words is.
func drawn(t *testing.T, text string, size float32) (*image.RGBA, func(word string) image.Point) {
	t.Helper()
	fonts, err := gfx.LoadSystemFonts()
	if err != nil {
		t.Skip("no system fonts:", err)
	}
	c := gfx.NewCanvas(900, 128)
	c.Clear(color.RGBA{255, 255, 255, 255})
	f := fonts.Regular.Face(size)
	c.Text(f, 20, 40, text, color.RGBA{30, 30, 30, 255})
	return c.Img, func(word string) image.Point {
		at := strings.Index(text, word)
		x := 20 + f.Measure(text[:at]) + f.Measure(word)/3
		return image.Pt(int(x), 40+int(f.Height()/2))
	}
}

func TestRecognisingFindsWordsOfEitherScript(t *testing.T) {
	onThread(t, func() {
		r, err := newRecognizer()
		if err != nil {
			t.Skip("no language for recognising text is installed:", err)
		}
		defer r.close()
		origin := image.Pt(1000, 2000) // where the picture is on the desktop
		cases := []struct {
			text, point, want string
			size              float32
		}{
			{"The ephemeral nature of fame, isn't it?", "ephemeral", "ephemeral", 11},
			{"The ephemeral nature of fame, isn't it?", "fame", "fame", 16},
			{"使用 Kubernetes 部署 microservices 很方便", "Kubernetes", "Kubernetes", 13},
		}
		var chinese bool
		for _, e := range r.engines {
			chinese = chinese || strings.HasPrefix(e.tag, "zh")
		}
		if chinese {
			cases = append(cases, struct {
				text, point, want string
				size              float32
			}{"这是一个短暂的现象，不是吗？", "暂", "暂", 16})
		}
		for _, c := range cases {
			img, at := drawn(t, c.text, c.size)
			pt := at(c.point).Add(origin)
			w, found, err := r.wordIn(context.Background(), img, origin, pt)
			if !found || err != nil || w.Text != c.want || !pt.In(w.Box.Inset(-3)) {
				t.Errorf("%q at %v: got %+v, %v, %v", c.point, c.size, w, found, err)
			}
		}
		img, _ := drawn(t, "", 13)
		if w, found, err := r.wordIn(context.Background(), img, origin, origin.Add(image.Pt(100, 40))); found || err != nil {
			t.Errorf("a blank page has %+v, %v", w, err)
		}
	})
}

func TestUpscaleKeepsAFlatPictureFlatAndDoublesItsSize(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	src.Pix[0] = 0 // red of the top left pixel
	dst := upscale(src)
	if dst.Rect.Dx() != 6 || dst.Rect.Dy() != 4 {
		t.Fatalf("size %v", dst.Rect)
	}
	if got := dst.Pix[(3*dst.Stride)+5*4+1]; got != 200 {
		t.Fatalf("a flat colour changed: %d", got)
	}
	if got := dst.Pix[0]; got >= 200/4 {
		t.Fatalf("the corner is mostly its own pixel: %d", got)
	}
	if got := dst.Pix[2*4]; got <= dst.Pix[0] || got > 200 {
		t.Fatalf("further from the dark pixel is lighter: %d", got)
	}
}
