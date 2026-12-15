package screentext

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"time"
	"unicode"
	"unsafe"

	"github.com/btelolabs/btelo-forge/internal/com"
)

var (
	iidOcrEngineStatics      = com.MustGUID("5bffa85a-3384-3540-9940-699120d428a8")
	iidSoftwareBitmapFactory = com.MustGUID("c99feb69-2d62-4d47-a6b3-4fdb6a07fdf8")
	iidMemoryBuffer          = com.MustGUID("fbc4dd2a-245b-11e4-af98-689423260cf8")
	iidMemoryBufferByteAcc   = com.MustGUID("5b0d3235-4dba-4d44-865e-8f1d0e4fd04d")
	iidClosable              = com.MustGUID("30d5a829-7fa4-4026-83bb-d75bae4ea99e")
	iidAsyncInfo             = com.MustGUID("00000036-0000-0000-c000-000000000046")
)

// Method places in the Windows Runtime interfaces' tables, from the SDK's winrt headers; the first six are
// IUnknown's and IInspectable's.
const (
	statsLanguages      = 7  // IOcrEngineStatics.get_AvailableRecognizerLanguages
	statsFromLanguage   = 9  // IOcrEngineStatics.TryCreateFromLanguage
	statsFromProfile    = 10 // IOcrEngineStatics.TryCreateFromUserProfileLanguages
	engineRecognize     = 6  // IOcrEngine.RecognizeAsync
	languageTag         = 6  // ILanguage.get_LanguageTag
	vectorGetAt         = 6  // IVectorView<T>
	vectorSize          = 7
	resultLines         = 6 // IOcrResult.get_Lines
	lineWords           = 6 // IOcrLine.get_Words
	wordBoundingRect    = 6 // IOcrWord
	wordText            = 7
	bitmapCreate        = 6  // ISoftwareBitmapFactory.Create
	bitmapLockBuffer    = 15 // ISoftwareBitmap
	bufferPlane         = 7  // IBitmapBuffer.GetPlaneDescription
	memoryCreateRef     = 6  // IMemoryBuffer.CreateReference
	byteAccessGetBuffer = 3  // IMemoryBufferByteAccess
	closableClose       = 6  // IClosable
	asyncStatus         = 7  // IAsyncInfo.get_Status
	asyncErrorCode      = 8
	operationResults    = 8 // IAsyncOperation<T>.GetResults

	pixelBgra8     = 87
	bufferWrite    = 2
	asyncStarted   = 0
	asyncCompleted = 1
	recognizeLimit = 3 * time.Second
	recognizePoll  = time.Millisecond
)

// engine recognises text of one language.
type engine struct {
	obj *com.Object
	tag string // such as en-US or zh-Hans-CN
}

// unspacedScript reports whether the engine's language is written without spaces between words.
func (e engine) unspacedScript() bool {
	for _, p := range []string{"zh", "ja", "ko", "th", "lo", "km", "my"} {
		if e.tag == p || strings.HasPrefix(e.tag, p+"-") {
			return true
		}
	}
	return false
}

// recognizer is the Windows OCR engines of the languages installed for it.
type recognizer struct {
	factory *com.Object // ISoftwareBitmapFactory
	engines []engine
}

func newRecognizer() (*recognizer, error) {
	statics, err := activationFactory("Windows.Media.Ocr.OcrEngine", iidOcrEngineStatics)
	if err != nil {
		return nil, err
	}
	defer statics.Release()
	factory, err := activationFactory("Windows.Graphics.Imaging.SoftwareBitmap", iidSoftwareBitmapFactory)
	if err != nil {
		return nil, err
	}
	r := &recognizer{factory: factory}
	if langs, err := statics.Out("AvailableRecognizerLanguages", statsLanguages); err == nil {
		var n uint32
		langs.Call(vectorSize, uintptr(unsafe.Pointer(&n)))
		for i := range n {
			lang, err := langs.Out("GetAt", vectorGetAt, uintptr(i))
			if err != nil {
				continue
			}
			var tag uintptr
			lang.Call(languageTag, uintptr(unsafe.Pointer(&tag)))
			if e, err := statics.Out("TryCreateFromLanguage", statsFromLanguage, uintptr(unsafe.Pointer(lang))); err == nil {
				r.engines = append(r.engines, engine{obj: e, tag: goString(tag)})
			} else {
				goString(tag)
			}
			lang.Release()
		}
		langs.Release()
	}
	if len(r.engines) == 0 {
		if e, err := statics.Out("TryCreateFromUserProfileLanguages", statsFromProfile); err == nil {
			r.engines = append(r.engines, engine{obj: e})
		}
	}
	if len(r.engines) == 0 {
		r.close()
		return nil, errors.New("no language for recognising text is installed in Windows")
	}
	return r, nil
}

func (r *recognizer) close() {
	for _, e := range r.engines {
		e.obj.Release()
	}
	r.factory.Release()
}

// order is the engines in the order they are tried, each with how much its picture is enlarged: those of languages
// written with spaces first, as they read their words whole and pass over characters of other scripts rather than
// reading them as letters, while the engine of Chinese breaks English words apart; then the others, on a picture
// twice the size, as they misread the strokes of small characters at the screen's own size.
func (r *recognizer) order() []pass {
	var first, rest []pass
	for _, e := range r.engines {
		if e.unspacedScript() {
			rest = append(rest, pass{e, 2})
		} else {
			first = append(first, pass{e, 1})
		}
	}
	return append(first, rest...)
}

// pass is an engine and how many times the picture it reads is enlarged.
type pass struct {
	engine
	scale int
}

// wordIn finds the word at pt in img, a picture of the desktop whose top left corner is at origin: the first word
// an engine finds there, in the order of order. found is false when no engine finds one; err is the first failure
// then, if any.
func (r *recognizer) wordIn(ctx context.Context, img *image.RGBA, origin, pt image.Point) (w Word, found bool, err error) {
	var doubled *image.RGBA
	for _, p := range r.order() {
		pic := img
		if p.scale == 2 {
			if doubled == nil {
				doubled = upscale(img)
			}
			pic = doubled
		}
		lines, e := r.recognize(ctx, p.engine, pic)
		if e != nil {
			if err == nil {
				err = e
			}
			if ctx.Err() != nil {
				return Word{}, false, ctx.Err()
			}
			continue
		}
		if w, ok := pick(offset(lines, origin, p.scale), pt); ok {
			return w, true, nil
		}
	}
	return Word{}, false, err
}

// offset puts recognised words, found in a picture made scale times the size, back in desktop pixels.
func offset(lines [][]piece, origin image.Point, scale int) [][]piece {
	for _, line := range lines {
		for i := range line {
			b := line[i].box
			line[i].box = image.Rect(b.Min.X/scale, b.Min.Y/scale, (b.Max.X+scale-1)/scale, (b.Max.Y+scale-1)/scale).Add(origin)
		}
	}
	return lines
}

// upscale doubles a picture's size, each pixel the average of its neighbours, which recognises small letters better
// than they are drawn on the screen.
func upscale(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))
	at := func(x, y int) []uint8 {
		x, y = min(max(x, 0), w-1), min(max(y, 0), h-1)
		i := y*src.Stride + x*4
		return src.Pix[i : i+4]
	}
	for y := range 2 * h {
		sy, fy := (y-1)/2, y%2 // the source rows either side of this one, and which one it is nearer
		if y == 0 {
			sy = -1
		}
		for x := range 2 * w {
			sx, fx := (x-1)/2, x%2
			if x == 0 {
				sx = -1
			}
			a, b, c, d := at(sx, sy), at(sx+1, sy), at(sx, sy+1), at(sx+1, sy+1)
			// Weights 1 and 3 quarters toward the nearer source pixel, in both directions.
			wx0, wx1 := 1+2*fx, 3-2*fx
			wy0, wy1 := 1+2*fy, 3-2*fy
			o := y*dst.Stride + x*4
			for ch := range 4 {
				v := (int(a[ch])*wx0+int(b[ch])*wx1)*wy0 + (int(c[ch])*wx0+int(d[ch])*wx1)*wy1
				dst.Pix[o+ch] = uint8((v + 8) / 16)
			}
		}
	}
	return dst
}

// recognize reads the lines of words in img with engine e.
func (r *recognizer) recognize(ctx context.Context, e engine, img *image.RGBA) ([][]piece, error) {
	bmp, err := r.bitmap(img)
	if err != nil {
		return nil, err
	}
	defer bmp.Release()
	op, err := e.obj.Out("RecognizeAsync", engineRecognize, uintptr(unsafe.Pointer(bmp)))
	if err != nil {
		return nil, err
	}
	defer op.Release()
	if err := wait(ctx, op); err != nil {
		return nil, err
	}
	result, err := op.Out("GetResults", operationResults)
	if err != nil {
		return nil, err
	}
	defer result.Release()
	return readLines(result)
}

// wait waits for an asynchronous Windows Runtime operation to end, by asking after it: it takes some tens of
// milliseconds, and a handler called back on another thread would need an object made for it.
func wait(ctx context.Context, op *com.Object) error {
	info, err := op.Query(&iidAsyncInfo)
	if err != nil {
		return err
	}
	defer info.Release()
	deadline := time.Now().Add(recognizeLimit)
	for {
		var status int32
		if err := com.HResult("IAsyncInfo.Status", info.Call(asyncStatus, uintptr(unsafe.Pointer(&status)))); err != nil {
			return err
		}
		switch status {
		case asyncStarted:
		case asyncCompleted:
			return nil
		default:
			var code int32
			info.Call(asyncErrorCode, uintptr(unsafe.Pointer(&code)))
			return fmt.Errorf("recognising text failed: 0x%08X", uint32(code))
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return errors.New("recognising text took too long")
		}
		time.Sleep(recognizePoll)
	}
}

// readLines reads the lines and words of an OcrResult.
func readLines(result *com.Object) ([][]piece, error) {
	lines, err := result.Out("Lines", resultLines)
	if err != nil {
		return nil, err
	}
	defer lines.Release()
	var n uint32
	lines.Call(vectorSize, uintptr(unsafe.Pointer(&n)))
	out := make([][]piece, 0, n)
	for i := range n {
		line, err := lines.Out("GetAt", vectorGetAt, uintptr(i))
		if err != nil {
			continue
		}
		words, err := line.Out("Words", lineWords)
		line.Release()
		if err != nil {
			continue
		}
		var m uint32
		words.Call(vectorSize, uintptr(unsafe.Pointer(&m)))
		var ps []piece
		for j := range m {
			word, err := words.Out("GetAt", vectorGetAt, uintptr(j))
			if err != nil {
				continue
			}
			var rect struct{ X, Y, W, H float32 }
			var text uintptr
			word.Call(wordBoundingRect, uintptr(unsafe.Pointer(&rect)))
			word.Call(wordText, uintptr(unsafe.Pointer(&text)))
			word.Release()
			s := goString(text)
			if strings.TrimFunc(s, unicode.IsSpace) == "" {
				continue
			}
			ps = append(ps, piece{text: s, box: image.Rect(int(rect.X), int(rect.Y), int(rect.X+rect.W+0.5), int(rect.Y+rect.H+0.5))})
		}
		words.Release()
		if len(ps) > 0 {
			out = append(out, ps)
		}
	}
	return out, nil
}

// bitmap copies img into a SoftwareBitmap, the picture the engines read.
func (r *recognizer) bitmap(img *image.RGBA) (*com.Object, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	bmp, err := r.factory.Out("SoftwareBitmap.Create", bitmapCreate, pixelBgra8, uintptr(w), uintptr(h))
	if err != nil {
		return nil, err
	}
	if err := fill(bmp, img); err != nil {
		bmp.Release()
		return nil, err
	}
	return bmp, nil
}

// fill writes img's pixels into bmp, swapping red and blue.
func fill(bmp *com.Object, img *image.RGBA) error {
	buf, err := bmp.Out("LockBuffer", bitmapLockBuffer, bufferWrite)
	if err != nil {
		return err
	}
	defer buf.Release()
	defer closeObject(buf)
	var plane struct{ Start, Width, Height, Stride int32 }
	if err := com.HResult("GetPlaneDescription", buf.Call(bufferPlane, 0, uintptr(unsafe.Pointer(&plane)))); err != nil {
		return err
	}
	mem, err := buf.Query(&iidMemoryBuffer)
	if err != nil {
		return err
	}
	ref, err := mem.Out("CreateReference", memoryCreateRef)
	mem.Release()
	if err != nil {
		return err
	}
	defer ref.Release()
	defer closeObject(ref)
	access, err := ref.Query(&iidMemoryBufferByteAcc)
	if err != nil {
		return err
	}
	defer access.Release()
	var data unsafe.Pointer
	var capacity uint32
	if err := com.HResult("GetBuffer", access.Call(byteAccessGetBuffer, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&capacity)))); err != nil {
		return err
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	need := int(plane.Start) + int(plane.Stride)*(h-1) + 4*w
	if data == nil || int(plane.Width) < w || int(plane.Height) < h || int(capacity) < need {
		return errors.New("the picture's buffer is smaller than the picture")
	}
	dst := unsafe.Slice((*byte)(data), capacity)
	for y := range h {
		s := img.Pix[y*img.Stride : y*img.Stride+4*w]
		d := dst[int(plane.Start)+y*int(plane.Stride):]
		for x := 0; x < 4*w; x += 4 {
			d[x], d[x+1], d[x+2], d[x+3] = s[x+2], s[x+1], s[x], 255
		}
	}
	return nil
}

// closeObject closes a Windows Runtime object that holds something until it is closed, such as a locked buffer.
func closeObject(o *com.Object) {
	if c, err := o.Query(&iidClosable); err == nil {
		c.Call(closableClose)
		c.Release()
	}
}
