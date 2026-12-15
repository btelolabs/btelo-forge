package screentext

import (
	"context"
	"image"
	"runtime"
	"sync"
	"time"

	"github.com/btelolabs/btelo-forge/internal/capture"
	"github.com/btelolabs/btelo-forge/internal/com"
)

// around is how much of the screen around the pointer is recognised, in physical pixels either side: wide enough for
// a long word and some of its line, tall enough for a heading on a screen at twice the usual scale.
var around = image.Pt(640, 64)

// displaysKept is how long the list of displays is trusted.
const displaysKept = 10 * time.Second

// windowsAdapter reads words with UI Automation and the Windows OCR engines. Its reading is done on a thread of its
// own, in the apartment both need, one word at a time.
type windowsAdapter struct {
	jobs chan job
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

type job struct {
	ctx   context.Context
	pt    image.Point
	reply chan<- answer
}

type answer struct {
	word Word
	err  error
}

// NewAdapter is the system's adapter; Close ends the thread it starts.
func NewAdapter() Adapter {
	r := &windowsAdapter{jobs: make(chan job), stop: make(chan struct{}), done: make(chan struct{})}
	go r.run()
	return r
}

func (r *windowsAdapter) Supported() bool { return true }

func (r *windowsAdapter) WordAt(ctx context.Context, pt image.Point) (Word, error) {
	reply := make(chan answer, 1)
	select {
	case r.jobs <- job{ctx: ctx, pt: pt, reply: reply}:
	case <-r.done:
		return Word{}, errClosed
	case <-ctx.Done():
		return Word{}, ctx.Err()
	}
	select {
	case a := <-reply:
		return a.word, a.err
	case <-ctx.Done():
		return Word{}, ctx.Err()
	}
}

// Close ends the reading thread once the word it is reading, if any, is read.
func (r *windowsAdapter) Close() {
	r.once.Do(func() { close(r.stop) })
	<-r.done
}

func (r *windowsAdapter) run() {
	defer close(r.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	leave, err := com.Apartment()
	if err != nil {
		r.refuse(err)
		return
	}
	defer leave()
	w := &worker{own: ownWindowAt}
	defer w.close()
	for {
		select {
		case <-r.stop:
			return
		case j := <-r.jobs:
			if j.ctx.Err() != nil {
				j.reply <- answer{err: j.ctx.Err()}
				continue
			}
			word, err := w.read(j.ctx, j.pt)
			j.reply <- answer{word, err}
		}
	}
}

// refuse answers every request with err until the adapter is closed, when the thread could not be readied.
func (r *windowsAdapter) refuse(err error) {
	for {
		select {
		case <-r.stop:
			return
		case j := <-r.jobs:
			j.reply <- answer{err: err}
		}
	}
}

// worker is what the reading thread holds, each part made when first needed and kept.
type worker struct {
	own       func(image.Point) bool // whether a point is on a window of this program, which gives no text
	auto      *automation
	autoErr   error
	ocr       *recognizer
	ocrErr    error
	displays  []capture.Display
	listed    time.Time // when displays was read
	triedAuto bool
	triedOCR  bool
}

func (w *worker) close() {
	if w.auto != nil {
		w.auto.close()
	}
	if w.ocr != nil {
		w.ocr.close()
	}
}

// read reads the word at pt: from the program under it when it gives its text, otherwise from a picture of the
// screen around it.
func (w *worker) read(ctx context.Context, pt image.Point) (Word, error) {
	if !w.own(pt) {
		if !w.triedAuto {
			w.triedAuto = true
			w.auto, w.autoErr = newAutomation()
		}
		if w.auto != nil {
			if word, ok := w.auto.wordAt(pt); ok {
				return word, nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return Word{}, err
	}
	if !w.triedOCR {
		w.triedOCR = true
		w.ocr, w.ocrErr = newRecognizer()
	}
	if w.ocr == nil {
		return Word{}, w.ocrErr
	}
	d, ok := w.displayAt(pt)
	if !ok {
		return Word{}, ErrNoText
	}
	local := pt.Sub(image.Pt(d.X, d.Y))
	area := image.Rectangle{Min: local.Sub(around), Max: local.Add(around)}.Intersect(image.Rect(0, 0, d.Width, d.Height))
	if area.Dx() < 8 || area.Dy() < 8 {
		return Word{}, ErrNoText
	}
	img, err := capture.GrabScreenshot(ctx, d, area, false, false)
	if err != nil {
		return Word{}, err
	}
	word, found, err := w.ocr.wordIn(ctx, img, area.Min.Add(image.Pt(d.X, d.Y)), pt)
	switch {
	case found:
		return word, nil
	case err != nil:
		return Word{}, err
	}
	return Word{}, ErrNoText
}

// displayAt is the display pt is on. The list is read again when pt is on none known, as a display was plugged in,
// and when it is older than displaysKept, as one may have been moved or its scale changed.
func (w *worker) displayAt(pt image.Point) (capture.Display, bool) {
	find := func() (capture.Display, bool) {
		for _, d := range w.displays {
			if pt.In(image.Rect(d.X, d.Y, d.X+d.Width, d.Y+d.Height)) {
				return d, true
			}
		}
		return capture.Display{}, false
	}
	if d, ok := find(); ok && time.Since(w.listed) < displaysKept {
		return d, true
	}
	if list, err := capture.Displays(); err == nil {
		w.displays, w.listed = list, time.Now()
	}
	return find()
}
