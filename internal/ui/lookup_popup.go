package ui

import (
	"image"
	"image/color"

	"github.com/btelolabs/btelo-forge/internal/capture"
	"github.com/btelolabs/btelo-forge/internal/gfx"
)

// The answer over the screen: a small panel under the word, or over it where there is no room below, that the mouse
// goes through and that screenshots and recordings leave out, so that it never hides what it explains from the next
// word read off the screen.

// Its measures, in logical pixels.
const (
	lookupPad      = 12
	lookupMinWidth = 160
	lookupMaxWidth = 380
	lookupGap      = 6 // between the word and the panel
	lookupBar      = 3 // the coloured edge on its left
)

// lookupBlock is a run of lines of one kind in the panel.
type lookupBlock struct {
	face  *gfx.Face
	col   color.RGBA
	lines []string
	gap   float32 // space above it
}

// lookupBlocks lays out what sh shows at u's scale and the size of text chosen, within the widest panel, and returns
// how big the panel is.
func (a *App) lookupBlocks(u *ctx, sh *lookupShown) ([]lookupBlock, float32, float32) {
	k := a.settings.Lookup.lookupScale()
	pad, inner := u.px(lookupPad*k), u.px((lookupMaxWidth-2*lookupPad)*k)
	var blocks []lookupBlock
	add := func(f *gfx.Face, col color.RGBA, text string, gap float32) {
		if text != "" {
			blocks = append(blocks, lookupBlock{face: f, col: col, lines: f.Wrap(text, inner), gap: gap})
		}
	}
	if sh.note != "" {
		add(u.face(13*k), colText, sh.note, 0)
	} else {
		head := sh.entry.Word
		if head == "" {
			head = sh.word.Text
		}
		add(u.bold(15*k), colText, head, 0)
		add(u.face(14*k), colText, sh.entry.Here, u.px(6*k))
		if !a.settings.Lookup.Brief {
			add(u.face(12.5*k), colDim, sh.entry.Also, u.px(4*k))
		}
		add(u.face(12*k), colDim, sh.status, u.px(6*k))
		add(u.face(12.5*k), colDangerText, sh.err, u.px(6*k))
	}
	w, h := float32(0), float32(0)
	for _, b := range blocks {
		h += b.gap + float32(len(b.lines))*b.face.Height()*1.3
		for _, l := range b.lines {
			w = max(w, b.face.Measure(l))
		}
	}
	w = min(max(w+2*pad+u.px(lookupBar), u.px(lookupMinWidth*k)), u.px(lookupMaxWidth*k))
	return blocks, w, h + 2*pad
}

// drawLookupPanel draws the panel of what sh shows over r, as big as lookupBlocks says, with u: over the screen, and
// in the tab as its preview.
func (a *App) drawLookupPanel(u *ctx, r gfx.Rect, sh *lookupShown) {
	k := a.settings.Lookup.lookupScale()
	c := u.c
	c.Fill(r, gfx.Alpha(colPanel, 0.97))
	c.Outline(r, max(1, u.px(1)), colBorder)
	edge := colAccent
	if sh.err != "" {
		edge = colDanger
	}
	c.Fill(gfx.Rect{X: r.X, Y: r.Y, W: u.px(lookupBar), H: r.H}, edge)
	blocks, _, _ := a.lookupBlocks(u, sh)
	x, y := r.X+u.px(lookupBar+lookupPad*k), r.Y+u.px(lookupPad*k)
	for _, b := range blocks {
		y += b.gap
		for _, l := range b.lines {
			c.Text(b.face, x, y+b.face.Height()*0.15, l, b.col)
			y += b.face.Height() * 1.3
		}
	}
}

// lookupPlace is where a panel of size goes for the word in box: below it, or above where there is no room below,
// and kept on the display the word is on.
func lookupPlace(box image.Rectangle, size image.Point, gap int, display image.Rectangle) image.Rectangle {
	at := image.Pt(box.Min.X, box.Max.Y+gap)
	if at.Y+size.Y > display.Max.Y {
		at.Y = box.Min.Y - gap - size.Y
	}
	at.X = min(at.X, display.Max.X-size.X)
	at.X = max(at.X, display.Min.X)
	at.Y = max(at.Y, display.Min.Y)
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// lookupDisplay is the desktop's area of the display p is on, or a large area around it when none is known.
func lookupDisplay(p image.Point) image.Rectangle {
	if list, err := capture.Displays(); err == nil {
		for _, d := range list {
			if r := displayBounds(d); p.In(r) {
				return r
			}
		}
	}
	return image.Rect(p.X-4000, p.Y-4000, p.X+4000, p.Y+4000)
}

// lookupDraw shows what a.look.shown says, opening, moving and sizing the panel as it needs.
func (a *App) lookupDraw() {
	s := &a.look
	sh := s.shown
	if sh == nil {
		return
	}
	if sh.display.Empty() {
		sh.display = lookupDisplay(sh.word.Box.Min) // once, as the answer arrives in many pieces
	}
	display := sh.display
	layout := func(scale float32) image.Rectangle {
		measure := &ctx{fonts: a.u.fonts, s: scale, lang: a.u.lang}
		_, w, h := a.lookupBlocks(measure, sh)
		return lookupPlace(sh.word.Box, image.Pt(int(w+0.5), int(h+0.5)), int(lookupGap*scale), display)
	}
	if s.pop == nil {
		pop, err := a.openScaledSurface(OverlayOptions{ClickThrough: true, Excluded: true}, layout)
		if err != nil {
			s.shown = nil
			return
		}
		s.pop, s.popAt = pop, pop.o.Bounds()
	} else if r := layout(s.pop.o.Scale()); r != s.popAt {
		s.pop.o.Move(r)
		s.pop.c.Resize(r.Dx(), r.Dy())
		s.popAt = r
	}
	sh.dirty = false
	p := s.pop
	a.beginSurface(p)
	p.c.ClearTo(color.RGBA{})
	a.drawLookupPanel(&p.u, gfx.Rect{W: float32(p.c.Img.Rect.Dx()), H: float32(p.c.Img.Rect.Dy())}, sh)
	p.end(image.Rectangle{})
}

// lookupHide takes the panel off the screen.
func (a *App) lookupHide() {
	s := &a.look
	s.shown = nil
	if s.pop != nil {
		s.pop.close()
		s.pop, s.popAt = nil, image.Rectangle{}
	}
}

// lookupTick draws the panel when what it shows has changed; it runs every frame, also while the window is
// minimized or hidden.
func (a *App) lookupTick() {
	if sh := a.look.shown; sh != nil && sh.dirty {
		a.lookupDraw()
	}
}
