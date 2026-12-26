package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/btelolabs/btelo-forge/internal/capture"
	"github.com/btelolabs/btelo-forge/internal/gfx"
	"github.com/btelolabs/btelo-forge/internal/media"
	"github.com/btelolabs/btelo-forge/internal/paint"
)

// pickerUnderPointer waits for a screenshot's picker over the display the pointer is on; the others open after it.
func pickerUnderPointer(t *testing.T, x *harness) *fakeOverlay {
	t.Helper()
	x.pump(10*time.Second, func() bool { return x.a.over.pick != nil })
	for _, o := range x.h.open() {
		if x.h.pointer.In(o.bounds) {
			return o
		}
	}
	t.Fatal("the screenshot hotkey did not open the picker under the pointer")
	return nil
}

// overlayHarness is a recording harness whose window can open overlays.
func overlayHarness(t *testing.T) *harness {
	t.Helper()
	x := recordingHarness(t)
	x.h.overlaysOn = true
	return x
}

// shotOverlay saves what an overlay shows, for looking at.
func (x *harness) shotOverlay(o *fakeOverlay, name string) {
	dir := os.Getenv("FORGE_SHOTS")
	if dir == "" || o.shown == nil {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		x.t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, o.shown)
}

// hasColor reports whether any pixel of the top of an overlay's picture is exactly c.
func hasColor(img *image.RGBA, c color.RGBA, rows int) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < min(b.Max.Y, b.Min.Y+rows); y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) == c {
				return true
			}
		}
	}
	return false
}

func TestPickingARegion(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	d, _ := a.chosenDisplay()
	// Another screen right of every real one, whatever this computer has.
	right := 0
	for _, s := range a.rec.displays {
		right = max(right, s.X+s.Width)
	}
	other := capture.Display{Device: `\\.\TESTDISPLAY`, X: right, Y: 0, Width: 1280, Height: 720}
	a.rec.displays = append(a.rec.displays, other)
	type picked struct {
		d  capture.Display
		r  image.Rectangle
		ok bool
	}
	var got []picked
	// pick opens the picker and gives its windows by display: the chosen one is opened last, in front.
	pick := func() map[string]*fakeOverlay {
		a.pickRegion(a.shotPick(shotFile), func(d capture.Display, r image.Rectangle, ok bool) { got = append(got, picked{d, r, ok}) })
		open := h.open()
		if len(open) != len(a.rec.displays) || open[len(open)-1].bounds != displayBounds(d) {
			t.Fatalf("%d pickers for %d displays", len(open), len(a.rec.displays))
		}
		by := map[string]*fakeOverlay{}
		for _, o := range open {
			if !o.opts.Activate || !o.opts.Excluded {
				t.Fatalf("picker %+v", o.opts)
			}
			for _, s := range a.rec.displays {
				if displayBounds(s) == o.bounds {
					by[s.Key()] = o
				}
			}
		}
		return by
	}
	allClosed := func() {
		t.Helper()
		if open := h.open(); len(open) != 0 {
			t.Errorf("%d pickers still open", len(open))
		}
	}
	o := pick()[d.Key()]
	x.frame(Input{})
	x.shotOverlay(o, "overlay-pick")
	o.queued = append(o.queued, Input{X: 100, Y: 80})
	o.drag(100, 80, 500, 380)
	// The picture shows the region clear and the rest dimmed, while dragging: one queued input a frame, so after the
	// hover, the press and the six moves the drag has reached its end but not let go.
	for i := 0; i < 9; i++ {
		x.frame(Input{})
	}
	if c := o.shown.RGBAAt(300, 200); c.A > 1 {
		t.Errorf("inside the region the picker shows %v", c)
	}
	if c := o.shown.RGBAAt(50, 50); c.A < 80 {
		t.Errorf("outside the region the picker shows %v", c)
	}
	x.shotOverlay(o, "overlay-pick-drag")
	x.pump(5*time.Second, func() bool { return len(got) == 1 })
	if g := got[0]; !g.ok || g.d.Key() != d.Key() || g.r != image.Rect(100, 80, 500, 380) {
		t.Fatalf("drag picked %v of %s, %v", g.r, g.d.Key(), g.ok)
	}
	allClosed()
	// Any screen can be picked from: a drag on another picks a region of it, a click all of it.
	o = pick()[other.Key()]
	o.drag(40, 50, 640, 450)
	x.pump(5*time.Second, func() bool { return len(got) == 2 })
	if g := got[1]; !g.ok || g.d.Key() != other.Key() || g.r != image.Rect(40, 50, 640, 450) {
		t.Errorf("drag on the other screen picked %v of %s, %v", g.r, g.d.Key(), g.ok)
	}
	allClosed()
	o = pick()[other.Key()]
	o.click(200, 200)
	x.pump(5*time.Second, func() bool { return len(got) == 3 })
	if g := got[2]; !g.ok || g.d.Key() != other.Key() || !g.r.Empty() {
		t.Errorf("click on the other screen picked %v of %s, %v", g.r, g.d.Key(), g.ok)
	}
	allClosed()
	// Esc on any of the windows cancels.
	o = pick()[other.Key()]
	o.queued = append(o.queued, Input{Keys: []Key{{Code: keyEscape}}})
	x.pump(5*time.Second, func() bool { return len(got) == 4 })
	if got[3].ok {
		t.Error("Esc did not cancel")
	}
	allClosed()
}

// A screenshot's picker and a recording's say which they are, each with its own symbol, colour and words.
func TestPickerSaysWhatItIsFor(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	shown := func(what pickPurpose) *fakeOverlay {
		a.pickRegion(what, func(capture.Display, image.Rectangle, bool) {})
		x.frame(Input{})
		open := h.open()
		o := open[len(open)-1]
		for _, p := range open {
			p.queued = append(p.queued, Input{Keys: []Key{{Code: keyEscape}}})
		}
		x.pump(5*time.Second, func() bool { return a.over.pick == nil })
		return o
	}
	for _, lang := range []Language{English, Chinese} {
		a.u.lang = lang
		shot, record := shown(a.shotPick(shotClipboard)), shown(a.recordPick())
		if !hasColor(shot.shown, colAccent, 200) || hasColor(shot.shown, colDanger, 200) {
			t.Errorf("%s: the screenshot's bar is not in the screenshot's colour", lang)
		}
		if !hasColor(record.shown, colDanger, 200) || hasColor(record.shown, colAccent, 200) {
			t.Errorf("%s: the recording's bar is not in the recording's colour", lang)
		}
		x.shotOverlay(shot, "overlay-pick-shot-"+string(lang))
		x.shotOverlay(record, "overlay-pick-record-"+string(lang))
	}
	for _, to := range shotTargets {
		for _, other := range shotTargets {
			if to != other && a.shotPick(to).title == a.shotPick(other).title {
				t.Errorf("screenshots to %d and %d have the same title", to, other)
			}
		}
	}
}

func TestScreenshotOfARegion(t *testing.T) {
	x := overlayHarness(t)
	a := x.a
	a.Tick(Input{Hotkeys: []int{hotkeyScreenshotFile}})
	o := pickerUnderPointer(t, x)
	o.drag(40, 30, 40+321, 30+201)
	x.pump(30*time.Second, func() bool { return o.closed && !a.rec.shooting })
	x.pump(30*time.Second, func() bool { return !a.rec.shooting })
	shots, _ := filepath.Glob(filepath.Join(a.settings.ResourceDir, "Tools", "Screenshot *.png"))
	if len(shots) != 1 {
		t.Fatalf("screenshots %v; toasts %+v", shots, a.toasts)
	}
	f, _ := os.Open(shots[0])
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != 320 || cfg.Height != 200 {
		t.Errorf("screenshot %dx%d (%v), want the region rounded to 320x200", cfg.Width, cfg.Height, err)
	}
}

// screenWindows are the drawing's windows: the picture, the marks over it and the panel.
func screenWindows(t *testing.T, h *fakeHost) (pic, marks, panel *fakeOverlay) {
	t.Helper()
	for _, o := range h.open() {
		switch {
		case !o.opts.Excluded:
			pic = o
		case o.opts.ClickThrough:
			marks = o
		default:
			panel = o
		}
	}
	if pic == nil || marks == nil || panel == nil {
		t.Fatalf("picture %+v, marks %+v, panel %+v", pic, marks, panel)
	}
	return pic, marks, panel
}

// screenPanelAt is where the panel is at first on a display, in its pixels: in its top right corner.
func screenPanelAt(d capture.Display) gfx.Rect {
	r := gfx.Rect{W: screenPanelW * screenPanelScale, H: min(screenPanelH*screenPanelScale, float32(d.Height)-24)}
	r.X, r.Y = float32(int(float32(d.Width)-r.W-12)), 12
	return r
}

// screenRowY is the middle of the panel's row of commands; screenEndX the middle of the i-th button at its right end
// (the mouse, a screenshot, closing), screenWipeX that of the button wiping the drawing.
func screenRowY(p gfx.Rect) float32  { return p.Y + (screenMenusH+screenCommandH/2)*screenPanelScale }
func screenWipeX(p gfx.Rect) float32 { return p.X + (8+14+6+2*34+16)*screenPanelScale }
func screenEndX(p gfx.Rect, i int) float32 {
	return p.Right() + (-8-3*34+float32(i)*34+16)*screenPanelScale
}

// screenTool is the middle of the button of the tool box's place with key.
func screenTool(p gfx.Rect, key uint16) (x, y float32) {
	var places []uint16
	for _, e := range artTools {
		if !slices.Contains(screenView, e.tool) && !slices.Contains(places, e.key) {
			places = append(places, e.key)
		}
	}
	i := slices.Index(places, key)
	const k = screenPanelScale
	cols := int((p.W - 16*k) / (screenToolStep * k))
	return p.X + (8+float32(i%cols)*screenToolStep+16)*k, p.Y + (screenMenusH+screenCommandH+4+float32(i/cols)*screenToolStep+16)*k
}

func TestDrawingOnTheScreen(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	a.brush = paint.Brush{Size: 16, Hardness: 1, Opacity: 1, Flow: 1, Spacing: 0.1, Color: color.NRGBA{R: 255, A: 255}}
	a.Tick(Input{Hotkeys: []int{hotkeyDraw}})
	sd := a.over.draw
	if sd == nil || !sd.drawing {
		t.Fatal("the draw hotkey did not start drawing")
	}
	x.frame(Input{})
	pic, marks, panel := screenWindows(t, h)
	// The picture is opened first, behind the others, and never takes the keyboard, so it never comes in front of
	// them: the panel has the keyboard.
	if slices.Index(h.overlays, pic) > slices.Index(h.overlays, panel) || pic.keyboard || !panel.keyboard || pic.clickThrough {
		t.Fatalf("picture first %v, keyboard %v, panel's keyboard %v, click-through %v",
			slices.Index(h.overlays, pic) < slices.Index(h.overlays, panel), pic.keyboard, panel.keyboard, pic.clickThrough)
	}
	d := sd.d
	for _, o := range []*fakeOverlay{pic, marks, panel} {
		if o.bounds != displayBounds(d) {
			t.Errorf("a window at %v on a display at %v", o.bounds, displayBounds(d))
		}
	}
	// The panel is opaque where it is and clear elsewhere, so the mouse goes through it to the picture there.
	p := screenPanelAt(d)
	if c := panel.shown.RGBAAt(int(p.X+p.W/2), int(p.Y+p.H-20)); c.A < 240 {
		t.Errorf("the panel shows %v", c)
	}
	if c := panel.shown.RGBAAt(250, 300); c.A != 0 {
		t.Errorf("away from the panel it shows %v", c)
	}
	pic.drag(100, 100, 400, 100)
	for i := 0; i < 4; i++ {
		x.frame(Input{})
	}
	if panel.raised != 0 {
		t.Error("the panel was raised during the press, which can end the picture's hold on the mouse")
	}
	for i := 0; i < 8; i++ {
		x.frame(Input{})
	}
	if c := pic.shown.RGBAAt(250, 100); c != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("the stroke shows as %v", c)
	}
	if pic.raised != 0 || panel.raised == 0 {
		t.Errorf("after a press on the drawing the picture was raised %d times, the panel %d", pic.raised, panel.raised)
	}
	// Untouched pixels are invisible but still catch the mouse while drawing.
	if c := pic.shown.RGBAAt(250, 300); c.A != 1 || c.R != 0 {
		t.Errorf("an untouched pixel is %v", c)
	}
	// The brush's outline follows the pointer on the marks, out of the picture.
	pic.mx, pic.my = 600, 500
	x.frame(Input{})
	x.frame(Input{})
	if !anythingIn(marks.shown, image.Rect(580, 480, 620, 520)) {
		t.Error("no brush outline on the marks")
	}
	x.shotOverlay(panel, "overlay-screen-panel")
	// The right button gives the mouse and the keyboard back; the drawing stays, without the floor.
	pic.queued = append(pic.queued, Input{X: 10, Y: 10, Pointer: []Pointer{{X: 10, Y: 10, Right: true, Down: true}}})
	for i := 0; i < 3; i++ {
		x.frame(Input{})
	}
	if sd.drawing || !pic.clickThrough || panel.keyboard {
		t.Fatalf("after the right button: drawing %v, click-through %v, panel's keyboard %v", sd.drawing, pic.clickThrough, panel.keyboard)
	}
	if c := pic.shown.RGBAAt(250, 300); c.A != 0 {
		t.Errorf("an untouched pixel keeps %v while not drawing", c)
	}
	if c := pic.shown.RGBAAt(250, 100); c.A != 255 {
		t.Error("the drawing went away")
	}
	// Choosing a tool on the panel draws again.
	panel.click(screenTool(p, 'B'))
	for i := 0; i < 10; i++ {
		x.frame(Input{})
	}
	if !sd.drawing || !panel.keyboard {
		t.Fatalf("choosing the brush: drawing %v, keyboard %v", sd.drawing, panel.keyboard)
	}
	// Wiping clears it all and can be undone, with the canvas's key.
	panel.click(screenWipeX(p), screenRowY(p))
	for i := 0; i < 10; i++ {
		x.frame(Input{})
	}
	if c := pic.shown.RGBAAt(250, 100); c.A > 1 {
		t.Errorf("after wiping %v", c)
	}
	panel.queued = append(panel.queued, Input{Ctrl: true, Keys: []Key{{Code: 'Z', Ctrl: true}}})
	for i := 0; i < 3; i++ {
		x.frame(Input{})
	}
	if c := pic.shown.RGBAAt(250, 100); c.A != 255 {
		t.Error("undo did not bring the drawing back")
	}
	// Closing removes the drawing's windows and leaves it in a canvas's file, which the canvas opens.
	path := sd.ad.path
	panel.click(screenEndX(p, 2), screenRowY(p))
	for i := 0; i < 10; i++ {
		x.frame(Input{})
	}
	if !pic.closed || !marks.closed || !panel.closed || a.over.draw != nil {
		t.Errorf("closed: picture %v, marks %v, panel %v", pic.closed, marks.closed, panel.closed)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := paint.Load(f, st.Size())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, paint.Ext) || saved.Composite(image.Rect(250, 100, 251, 101)).RGBAAt(250, 100).A != 255 {
		t.Errorf("the file %s does not hold the drawing", path)
	}
}

// anythingIn reports whether anything shows within r.
func anythingIn(img *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.RGBAAt(x, y).A > 0 {
				return true
			}
		}
	}
	return false
}

// However Windows orders the windows, the panel is the panel: a press over it that the picture's window got works
// the panel and paints nothing, with the brush chosen or any other tool.
func TestThePanelTakesWhatThePictureGot(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	a.brush = paint.Brush{Size: 16, Hardness: 1, Opacity: 1, Flow: 1, Spacing: 0.1, Color: color.NRGBA{R: 255, A: 255}}
	a.Tick(Input{Hotkeys: []int{hotkeyDraw}})
	x.frame(Input{})
	sd := a.over.draw
	pic, _, _ := screenWindows(t, h)
	p := screenPanelAt(sd.d)
	frames := func(n int) {
		for range n {
			x.frame(Input{})
		}
	}
	cx, cy := screenTool(p, 'E')
	pic.click(cx, cy)
	frames(10)
	if sd.tool != toolEraser {
		t.Errorf("a press over the panel in the picture's window chose %v", sd.tool)
	}
	if sd.ad.d.CanUndo() {
		t.Error("a press over the panel painted")
	}
	// A drag over it paints nothing either, with the pointer shown as over the panel.
	cx, cy = screenTool(p, 'B')
	pic.click(cx, cy)
	frames(10)
	pic.drag(p.X+40, p.Bottom()-30, p.X+200, p.Bottom()-30)
	frames(10)
	if sd.ad.d.CanUndo() {
		t.Error("a drag over the panel painted")
	}
	// A stroke that began on the drawing goes on over the panel.
	pic.drag(p.X-100, 400, p.X+100, 400)
	frames(10)
	if !sd.ad.d.CanUndo() {
		t.Error("the stroke did not paint")
	}
	if c := pic.shown.RGBAAt(int(p.X)+60, 400); c.A != 255 {
		t.Errorf("under the panel the stroke shows %v", c)
	}
	a.closeScreenDraw()
}

// The panel holds the canvas's tools, options, colours and layers, and the canvas's keys work on the screen as the
// user chose them, but for the two tools that look around the canvas.
func TestScreenPanelIsTheCanvas(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	a.brush = paint.Brush{Size: 16, Hardness: 1, Opacity: 1, Flow: 1, Spacing: 0.1, Color: color.NRGBA{R: 255, A: 255}}
	a.setKeys(toolID(toolEraser), []Key{{Code: 'K'}})
	a.Tick(Input{Hotkeys: []int{hotkeyDraw}})
	x.frame(Input{})
	sd := a.over.draw
	pic, _, panel := screenWindows(t, h)
	p := screenPanelAt(sd.d)
	frames := func(n int) {
		for range n {
			x.frame(Input{})
		}
	}
	press := func(keys ...Key) {
		for _, k := range keys {
			panel.queued = append(panel.queued, Input{Ctrl: k.Ctrl, Shift: k.Shift, Keys: []Key{k}})
		}
		frames(len(keys) + 2)
	}
	// The eraser's key as chosen, not E.
	press(Key{Code: 'E'})
	if sd.tool != toolBrush {
		t.Errorf("E chose %v; the eraser's key is K", sd.tool)
	}
	press(Key{Code: 'K'})
	if sd.tool != toolEraser {
		t.Errorf("K chose %v, want the eraser", sd.tool)
	}
	// The screen's tool is its own: the canvas tab's stays.
	if a.artTool == toolEraser {
		t.Error("the screen's tool changed the canvas's")
	}
	// The usual tools' keys, and the views' do nothing.
	for _, c := range []struct {
		key  uint16
		want artTool
	}{{'T', toolText}, {'C', toolPen}, {'M', toolMarquee}, {'L', toolLasso}, {'W', toolWand}, {'I', toolPicker}, {'S', toolClone}, {'H', toolPicker}, {'U', toolShape}} {
		if c.key == 'H' {
			press(Key{Code: 'I'}) // the tool H leaves alone
		}
		press(Key{Code: c.key})
		if sd.tool != c.want {
			t.Errorf("%c chose %v, want %v", c.key, sd.tool, c.want)
		}
	}
	press(Key{Code: 'Z'}, Key{Code: 'B'})
	// The brush keys, and the colours' swap, as on the canvas.
	size := a.brush.Size
	for _, dk := range drawingKeys {
		if dk.id == "draw.brush-larger" {
			press(dk.defaults[0])
		}
	}
	if a.brush.Size <= size {
		t.Errorf("the larger brush key left the size at %v", a.brush.Size)
	}
	fg, bg := a.brush.Color, a.backgroundColor()
	press(Key{Code: 'X'})
	if a.brush.Color != bg || a.backgroundColor() != fg {
		t.Errorf("X left the colours at %v and %v", a.brush.Color, a.backgroundColor())
	}
	press(Key{Code: 'X'})
	// A tool from the panel, with its options under it.
	panel.click(screenTool(p, 'U'))
	frames(10)
	if sd.tool != toolShape {
		t.Errorf("the panel's shape button chose %v", sd.tool)
	}
	x.shotOverlay(panel, "overlay-screen-panel-shape")
	panel.click(screenTool(p, 'B'))
	frames(10)
	// Layers, by the canvas's key.
	press(Key{Code: 'N', Ctrl: true, Shift: true})
	if n := len(sd.ad.d.Layers()); n != 2 {
		t.Errorf("Ctrl+Shift+N left %d layers", n)
	}
	// The selection, and a dialog, which is the screen's own: the main window knows nothing of it.
	press(Key{Code: 'A', Ctrl: true})
	if sd.ad.d.Selection == nil {
		t.Error("Ctrl+A selected nothing")
	}
	press(Key{Code: 'D', Ctrl: true}, Key{Code: 'L', Ctrl: true})
	if sd.adjust == nil || a.adjust != nil {
		t.Fatalf("Ctrl+L left the screen's dialog %v, the main window's %v", sd.adjust, a.adjust)
	}
	x.shotOverlay(panel, "overlay-screen-dialog")
	press(Key{Code: keyEscape})
	if sd.adjust != nil {
		t.Error("Esc left the dialog open")
	}
	// The menus are the canvas's.
	panel.click(p.X+(8+24)*screenPanelScale, p.Y+15*screenPanelScale)
	frames(10)
	if sd.menu == nil || a.menu != nil {
		t.Fatalf("the File menu: the screen's %v, the main window's %v", sd.menu, a.menu)
	}
	x.shotOverlay(panel, "overlay-screen-menu")
	press(Key{Code: keyEscape})
	frames(2)
	// Text, typed in place with the IME on, and committed as on the canvas.
	press(Key{Code: 'T'})
	pic.click(300, 300)
	frames(10)
	if !panel.typing || sd.ad.text == nil {
		t.Fatalf("clicking with the text tool: typing %v, text %v", panel.typing, sd.ad.text)
	}
	panel.queued = append(panel.queued, Input{Typed: []rune("hi")})
	frames(3)
	x.shotOverlay(panel, "overlay-screen-text")
	press(Key{Code: keyEnter, Ctrl: true})
	if panel.typing || sd.ad.text != nil {
		t.Fatalf("after committing: typing %v, text %v", panel.typing, sd.ad.text)
	}
	found := false
	for _, n := range sd.ad.d.Layers() {
		found = found || n.Text != nil && n.Text.Text == "hi"
	}
	if !found {
		t.Error("no text layer says what was typed")
	}
	// Ctrl+S saves a canvas's file.
	press(Key{Code: 'S', Ctrl: true})
	if st, err := os.Stat(sd.ad.path); err != nil || st.Size() == 0 {
		t.Errorf("Ctrl+S: %v", err)
	}
	a.closeScreenDraw()
	frames(1)
}

// Every tool's options stay in the panel, rows taking what the canvas's one row has, and leave room for the layers.
func TestEveryToolFitsThePanel(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	a.Tick(Input{Hotkeys: []int{hotkeyDraw}})
	x.frame(Input{})
	sd := a.over.draw
	_, _, panel := screenWindows(t, h)
	p := screenPanelAt(sd.d)
	for _, e := range artTools {
		if slices.Contains(screenView, e.tool) {
			continue
		}
		sd.tool = e.tool
		for range 4 {
			x.frame(Input{})
		}
		outside := panel.shown.Bounds()
		for _, r := range []image.Rectangle{{outside.Min, image.Pt(outside.Max.X, int(p.Y))}, {image.Pt(0, int(p.Y)), image.Pt(int(p.X), int(p.Bottom()))}, {image.Pt(0, int(p.Bottom())), outside.Max}} {
			if anythingIn(panel.shown, r) {
				t.Errorf("the options of %s spill out of the panel in %v", artToolNames[e.tool], r)
			}
		}
		if sd.rows > 8 {
			t.Errorf("the options of %s take %d rows", artToolNames[e.tool], sd.rows)
		}
		x.shotOverlay(panel, "overlay-screen-tool-"+toolID(e.tool))
	}
	a.closeScreenDraw()
}

// recordingBar starts a recording and finds its floating bar.
func recordingBar(t *testing.T, x *harness) *fakeOverlay {
	t.Helper()
	a := x.a
	a.settings.Record.Minimize, a.settings.Record.SystemAudio = false, false
	started := make(chan error, 1)
	a.startRecording(func(_ string, err error) { started <- err })
	x.pump(time.Minute, func() bool { return len(started) > 0 })
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	x.frame(Input{})
	for _, o := range x.h.open() {
		if o.opts.Excluded && !o.closed {
			return o
		}
	}
	t.Fatal("no recording bar")
	return nil
}

// clickDiscard clicks the bar's last button and returns the question that opens.
func clickDiscard(t *testing.T, x *harness, bar *fakeOverlay) *fakeOverlay {
	t.Helper()
	bar.click(float32(bar.bounds.Dx()-barButton/2-2), barHeight/2)
	before := x.h.open()
	for range 12 {
		x.frame(Input{})
	}
	if x.a.rec.ask != askOverScreen {
		t.Fatal("the delete button did not ask")
	}
	x.frame(Input{})
	for _, o := range x.h.open() {
		if !slices.Contains(before, o) {
			return o
		}
	}
	t.Fatal("the question did not open")
	return nil
}

func TestDeletingARecordingFromTheBar(t *testing.T) {
	x := overlayHarness(t)
	a := x.a
	bar := recordingBar(t, x)
	time.Sleep(time.Second)
	x.frame(Input{})
	x.shotOverlay(bar, "overlay-toolbar-recording-buttons")

	// Cancelling goes on recording.
	ask := clickDiscard(t, x, bar)
	x.shotOverlay(ask, "overlay-recording-delete-question")
	w, h := float32(discardAskWidth), float32(discardAskHeight)
	ask.click(w-16-96-8-48, h-16-17)
	x.pump(10*time.Second, func() bool { return a.rec.ask == askNothing })
	x.frame(Input{})
	if a.rec.rec == nil || a.rec.stopping || !ask.closed {
		t.Fatalf("after cancelling: recorder %v, stopping %v, closed %v", a.rec.rec, a.rec.stopping, ask.closed)
	}

	ask = clickDiscard(t, x, bar)
	ask.click(w-16-48, h-16-17)
	x.pump(time.Minute, func() bool { return a.rec.rec == nil })
	dir, err := a.categoryDir(categoryTools)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) > 0 {
		t.Errorf("left on disk: %v", left)
	}
	if a.p != nil || a.opening != "" {
		t.Error("a deleted recording opened")
	}
	x.frame(Input{})
	if !bar.closed || !ask.closed {
		t.Errorf("toolbar closed %v, question closed %v", bar.closed, ask.closed)
	}
}

// While recording, the drawing's panel is never under the recording's bar: it starts below it, keeps clear of it when
// either is dragged onto the other, and goes back to its own place once the recording ends.
func TestTheDrawingPanelKeepsClearOfTheRecordingBar(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	bar := recordingBar(t, x)
	d := a.rec.rec.Options().Display
	screen := displayBounds(d)
	h.pointer = screen.Min.Add(image.Pt(1, 1))
	a.Tick(Input{Hotkeys: []int{hotkeyDraw}})
	sd := a.over.draw
	if sd == nil || sd.d.Key() != d.Key() {
		t.Fatal("the draw hotkey did not start drawing on the recorded display")
	}
	var panel *fakeOverlay
	for _, o := range h.open() {
		if o.opts.Excluded && !o.opts.ClickThrough && o.bounds == screen {
			panel = o
		}
	}
	if panel == nil {
		t.Fatal("no panel")
	}
	frames := func(n int) {
		for range n {
			x.frame(Input{})
		}
	}
	gap := float32(8)
	clear := func(when string) gfx.Rect {
		t.Helper()
		frames(3)
		b := bar.bounds.Sub(screen.Min)
		keep := image.Rect(b.Min.X-int(gap), b.Min.Y-int(gap), b.Max.X+int(gap), b.Max.Y+int(gap))
		p := sd.area
		if !keep.Intersect(image.Rect(int(p.X), int(p.Y), int(p.Right()), int(p.Bottom()))).Empty() {
			t.Fatalf("%s: the panel %v is within %v of the bar %v", when, p, gap, b)
		}
		if p.X < 0 || p.Y < 0 || p.Right() > float32(d.Width) || p.Bottom() > float32(d.Height) {
			t.Fatalf("%s: the panel %v is off its display", when, p)
		}
		if !anythingIn(panel.shown, image.Rect(int(p.X), int(p.Y), int(p.Right()), int(p.Bottom()))) || anythingIn(panel.shown, b) {
			t.Fatalf("%s: the panel is not drawn where it is, or is drawn under the bar", when)
		}
		return p
	}
	// At first, in the same corner below the bar, as wide as ever and as tall as the display allows.
	p := clear("at first")
	home := screenPanelAt(d)
	if b := bar.bounds.Sub(screen.Min); p.X != home.X || p.Y < float32(b.Max.Y) || p.W != home.W || p.H < home.H/2 {
		t.Errorf("at first the panel is at %v, the bar at %v", p, b)
	}
	x.shotOverlay(panel, "overlay-screen-panel-recording")
	// The bar dragged away, the panel goes back to its corner.
	bar.drag(15, barHeight/2, 15-float32(d.Width)/2, barHeight/2+200)
	frames(10)
	if p = clear("the bar dragged away"); p != home {
		t.Errorf("with the bar away the panel is at %v, not %v", p, home)
	}
	// The panel dragged onto the bar steps out of its way.
	b := bar.bounds.Sub(screen.Min)
	gx, gy := p.X+(8+7)*screenPanelScale, screenRowY(p)
	panel.drag(gx, gy, gx+float32(b.Min.X)+20-p.X, gy+float32(b.Min.Y)+10-p.Y)
	frames(10)
	if !sd.placed {
		t.Fatal("the panel was not dragged")
	}
	clear("the panel dragged onto the bar")
	// The bar dragged back onto the panel, the panel steps aside again.
	b = bar.bounds.Sub(screen.Min)
	bar.drag(15, barHeight/2, 15+float32(sd.at.X-b.Min.X)+40, barHeight/2+float32(sd.at.Y-b.Min.Y)+40)
	frames(10)
	clear("the bar dragged onto the panel")
	// Once the recording ends the panel is where it was dragged.
	a.stopRecording(nil)
	x.pump(time.Minute, func() bool { return a.rec.rec == nil && a.over.bar == nil })
	frames(3)
	at := gfx.Rect{X: float32(sd.at.X), Y: float32(sd.at.Y)} // kept within the display, as ever
	at.X, at.Y = min(max(at.X, 0), float32(d.Width)-sd.area.W), min(max(at.Y, 0), float32(d.Height)-sd.area.H)
	if sd.area.X != at.X || sd.area.Y != at.Y || sd.area.H != home.H {
		t.Errorf("after the recording the panel is at %v, dragged to %v", sd.area, at)
	}
	a.closeScreenDraw()
}

// clearOf moves a rectangle the least it can out of an obstacle's way, within an area.
func TestClearOf(t *testing.T) {
	area := gfx.Rect{W: 1000, H: 800}
	bar := gfx.Rect{X: 700, Y: 20, W: 250, H: 50}
	for _, c := range []struct {
		name    string
		r, want gfx.Rect
	}{
		{"apart", gfx.Rect{X: 10, Y: 10, W: 300, H: 600}, gfx.Rect{X: 10, Y: 10, W: 300, H: 600}},
		{"below, shorter", gfx.Rect{X: 690, Y: 10, W: 300, H: 780}, gfx.Rect{X: 690, Y: 78, W: 300, H: 722}},
		{"below", gfx.Rect{X: 690, Y: 10, W: 300, H: 50}, gfx.Rect{X: 690, Y: 78, W: 300, H: 50}},
		{"above", gfx.Rect{X: 600, Y: 15, W: 300, H: 5}, gfx.Rect{X: 600, Y: 7, W: 300, H: 5}},
		{"left", gfx.Rect{X: 650, Y: 0, W: 100, H: 790}, gfx.Rect{X: 592, Y: 0, W: 100, H: 790}},
	} {
		if got := clearOf(c.r, bar, area, 8, c.r.H/2); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// Where nothing fits, it stays.
	full := gfx.Rect{W: 1000, H: 800}
	if got := clearOf(full, bar, area, 8, 800); got != full {
		t.Errorf("nothing fits, yet it moved to %v", got)
	}
}

func TestDeletingARecordingFromTheWindow(t *testing.T) {
	x := recordingHarness(t)
	a := x.a
	a.settings.Record.Minimize, a.settings.Record.SystemAudio = false, false
	started := make(chan error, 1)
	a.startRecording(func(_ string, err error) { started <- err })
	x.pump(time.Minute, func() bool { return len(started) > 0 })
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	x.frame(Input{})
	x.shot("tabs-recording-three-buttons")
	a.settings.VerticalTabs = true
	x.frame(Input{})
	x.shot("tabs-recording-three-buttons-side")
	a.settings.VerticalTabs = false
	x.frame(Input{})
	strip := gfx.Rect{W: a.screen.W, H: x.a.u.px(40)}
	discard := a.recordDiscardButton(strip)
	x.click(discard)
	x.frame(Input{})
	if a.rec.ask != askInWindow {
		t.Fatal("the delete button did not ask")
	}
	x.shot("window-recording-delete-question")
	box := rectCentered(a.screen, discardAskWidth, discardAskHeight)
	x.frame(Input{Keys: []Key{{Code: keyEscape}}})
	if a.rec.ask != askNothing || a.rec.rec == nil {
		t.Fatalf("Esc: asking %v, recorder %v", a.rec.ask, a.rec.rec)
	}
	x.click(discard)
	x.frame(Input{})
	x.click(rectAt(box.Right()-16-96, box.Bottom()-16-34, 96, 34))
	x.pump(time.Minute, func() bool { return a.rec.rec == nil })
	dir, err := a.categoryDir(categoryTools)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("left on disk: %v", left)
	}
}

// recordDiscardButton is where the tab strip's delete button is.
func (a *App) recordDiscardButton(strip gfx.Rect) gfx.Rect {
	u := &a.u
	right := strip.Right() - u.px(40) - u.px(4) - u.px(4)
	return rectAt(right-u.px(32), strip.Y+u.px(8), u.px(28), u.px(26))
}

func TestStopHotkeyAnswersTheQuestionBySaving(t *testing.T) {
	x := overlayHarness(t)
	a := x.a
	bar := recordingBar(t, x)
	time.Sleep(time.Second)
	ask := clickDiscard(t, x, bar)
	a.Tick(Input{Hotkeys: []int{hotkeyRecord}})
	x.frame(Input{})
	if a.rec.ask != askNothing || !ask.closed {
		t.Errorf("the question stayed: %v, closed %v", a.rec.ask, ask.closed)
	}
	x.recordingWatched() // saved, and opened to be watched
}

func TestRecordingARegionWithTheToolbar(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	a.settings.Record.Region, a.settings.Record.Minimize, a.settings.Record.SystemAudio = true, false, false
	started := make(chan error, 1)
	a.startRecording(func(_ string, err error) { started <- err })
	open := h.open()
	if len(open) != len(a.rec.displays) || !open[len(open)-1].opts.Activate {
		t.Fatalf("recording a region did not open the picker on every display: %+v", open)
	}
	chosen := open[len(open)-1]
	x.frame(Input{})
	if !hasColor(chosen.shown, colDanger, 200) {
		t.Error("the picker does not say it is for a recording")
	}
	chosen.drag(200, 100, 200+641, 100+361)
	x.pump(time.Minute, func() bool { return len(started) > 0 })
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	d, _ := a.chosenDisplay()
	if o := a.rec.rec.Options(); o.Region != image.Rect(200, 100, 841, 461) || o.Display.Key() != d.Key() {
		t.Errorf("recording region %v of %s", o.Region, o.Display.Key())
	}
	x.frame(Input{})
	var frames []*fakeOverlay
	var bar *fakeOverlay
	for _, o := range h.open() {
		switch {
		case o.opts.ClickThrough:
			frames = append(frames, o)
		case o.opts.Excluded:
			bar = o
		}
	}
	if len(frames) != 4 || bar == nil {
		t.Fatalf("frames %d, toolbar %+v", len(frames), bar)
	}
	interior := image.Rect(d.X+200, d.Y+100, d.X+841, d.Y+461)
	borderHit := false
	for _, f := range frames {
		if !f.opts.Excluded {
			t.Errorf("region outline strip %+v is not excluded", f.bounds)
		}
		if !f.bounds.Intersect(interior).Empty() {
			t.Errorf("region outline strip %v overlaps recorded interior %v", f.bounds, interior)
		}
		pt := image.Pt(d.X+199, d.Y+300)
		if pt.In(f.bounds) {
			if c := f.shown.RGBAAt(pt.X-f.bounds.Min.X, pt.Y-f.bounds.Min.Y); c.A == 255 {
				borderHit = true
			}
		}
	}
	if !borderHit {
		t.Errorf("no region outline strip drew at left edge (199,300)")
	}
	time.Sleep(1500 * time.Millisecond)
	x.frame(Input{})
	x.shotOverlay(bar, "overlay-toolbar-recording")
	saved := make(chan string, 1)
	a.stopRecording(func(path string, err error) {
		if err != nil {
			t.Error(err)
		}
		saved <- path
	})
	x.pump(time.Minute, func() bool { return len(saved) > 0 && a.opening == "" })
	path := <-saved
	x.frame(Input{})
	for _, f := range frames {
		if !f.closed {
			t.Errorf("after stopping: outline strip %v stayed open", f.bounds)
		}
	}
	if !bar.closed {
		t.Errorf("after stopping: toolbar stayed open")
	}
	cmd, _ := media.Command(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", path)
	size, _ := cmd.Output()
	if strings.TrimSpace(string(size)) != "640,360" {
		t.Errorf("recorded %q, want 640,360", strings.TrimSpace(string(size)))
	}
}

// shootWithNotice takes a screenshot of a region with the hotkey for target and returns the notice that says so.
func shootWithNotice(t *testing.T, x *harness, hotkey int) *shotNotice {
	t.Helper()
	a := x.a
	a.Tick(Input{Hotkeys: []int{hotkey}})
	o := pickerUnderPointer(t, x)
	o.drag(40, 30, 40+321, 30+201)
	x.pump(30*time.Second, func() bool { return o.closed && !a.rec.shooting && a.over.notice != nil })
	n := a.over.notice
	if n.s.o.(*fakeOverlay).shown == nil {
		t.Fatal("the notice was not drawn")
	}
	return n
}

// clickNoticeButton clicks the notice's button and waits for it to have done its work.
func clickNoticeButton(t *testing.T, x *harness, n *shotNotice) {
	t.Helper()
	_, _, _, button, _, _ := x.a.shotNoticeParts(&n.s.u, n)
	if button.W == 0 {
		t.Fatal("the notice has no button")
	}
	n.s.o.(*fakeOverlay).click(button.X+button.W/2, button.Y+button.H/2)
	x.pump(10*time.Second, func() bool { return n.copied })
}

// A screenshot says at the top of its display that it was taken, with a button that copies what its hotkey did not:
// the path, or for the hotkey that copied the path, the picture.
func TestTheScreenshotNoticeCopiesWhatTheHotkeyDidNot(t *testing.T) {
	x := overlayHarness(t)
	a, h := x.a, x.h
	d, _ := a.chosenDisplay()
	shots := func() []string {
		got, _ := filepath.Glob(filepath.Join(a.settings.ResourceDir, "Tools", "*.png"))
		return got
	}

	n := shootWithNotice(t, x, hotkeyScreenshotFile)
	b := n.s.o.Bounds()
	if b.Min.Y != d.Y+shotNoticeTop || abs(b.Min.X+b.Max.X-2*d.X-d.Width) > 1 || !n.s.o.(*fakeOverlay).opts.Excluded {
		t.Errorf("the notice is at %v, not at the top centre of %v, left out of captures", b, displayBounds(d))
	}
	if _, _, label := a.shotNoticeTexts(n); label != a.u.t("Copy the picture's path") {
		t.Errorf("a saved screenshot's button says %q", label)
	}
	x.shotOverlay(n.s.o.(*fakeOverlay), "overlay-shot-notice-file")
	clickNoticeButton(t, x, n)
	if saved := shots(); len(saved) != 1 || h.clip != saved[0] {
		t.Errorf("the button copied %q; saved %v", h.clip, saved)
	}
	x.shotOverlay(n.s.o.(*fakeOverlay), "overlay-shot-notice-copied")

	// The hotkey that copies the path offers the picture.
	h.clipImage = nil
	n = shootWithNotice(t, x, hotkeyScreenshotPath)
	if _, _, label := a.shotNoticeTexts(n); label != a.u.t("Copy the picture") {
		t.Errorf("the path hotkey's button says %q", label)
	}
	x.shotOverlay(n.s.o.(*fakeOverlay), "overlay-shot-notice-path")
	clickNoticeButton(t, x, n)
	if h.clipImage == nil || h.clipImage.Bounds().Dx() != 320 {
		t.Errorf("the button put %v on the clipboard, not the picture", h.clipImage)
	}

	// A screenshot only on the clipboard is saved when its path is asked for; in Chinese, which has its own words.
	a.u.lang = Chinese
	before := len(shots())
	n = shootWithNotice(t, x, hotkeyScreenshot)
	if len(shots()) != before {
		t.Fatal("a screenshot onto the clipboard was saved before its path was asked for")
	}
	x.shotOverlay(n.s.o.(*fakeOverlay), "overlay-shot-notice-clipboard-zh")
	clickNoticeButton(t, x, n)
	x.shotOverlay(n.s.o.(*fakeOverlay), "overlay-shot-notice-clipboard-zh-copied")
	saved := shots()
	if len(saved) != before+1 || !slices.Contains(saved, h.clip) {
		t.Errorf("the button copied %q; saved %v", h.clip, saved)
	}
	if f, err := os.Open(h.clip); err == nil {
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != 320 {
			t.Errorf("the saved screenshot is %dx%d (%v)", cfg.Width, cfg.Height, err)
		}
	}

	// It stays while the pointer is over it and goes when its time is up.
	n.until = time.Now().Add(-time.Second)
	h.pointer = n.s.o.Bounds().Min.Add(image.Pt(4, 4))
	x.frame(Input{})
	if a.over.notice != n {
		t.Fatal("the notice went with the pointer over it")
	}
	h.pointer = image.Point{X: -1 << 20}
	n.until = time.Now().Add(-time.Second)
	x.frame(Input{})
	if a.over.notice != nil || !n.s.o.(*fakeOverlay).closed {
		t.Error("the notice stayed after its time")
	}
}

func TestRegionFrameLeavesInteriorUncovered(t *testing.T) {
	x := newHarness(t)
	x.h.overlaysOn = true
	a, h := x.a, x.h
	d := capture.Display{Device: `\\.\DISPLAY1`, X: 100, Y: 50, Width: 1920, Height: 1080, Primary: true}
	region := image.Rect(200, 120, 840, 480)
	a.showRegionFrame(d, region)
	open := h.open()
	if len(open) != 4 {
		t.Fatalf("got %d region outline overlays, want 4", len(open))
	}
	interior := region.Add(image.Pt(d.X, d.Y))
	for _, o := range open {
		if !o.opts.ClickThrough || !o.opts.Excluded {
			t.Errorf("strip %v opts = %+v, want ClickThrough & Excluded", o.bounds, o.opts)
		}
		if !o.bounds.Intersect(interior).Empty() {
			t.Errorf("strip %v overlaps recorded interior %v", o.bounds, interior)
		}
		if o.bounds.Dx() != 3 && o.bounds.Dy() != 3 {
			t.Errorf("strip %v is not a 3px border", o.bounds)
		}
	}
	a.over.closeRegionFrame()
	if len(h.open()) != 0 {
		t.Errorf("%d strips stayed open after closeRegionFrame", len(h.open()))
	}
}
