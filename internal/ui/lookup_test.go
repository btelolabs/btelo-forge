package ui

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btelolabs/btelo-forge/internal/ai"
	"github.com/btelolabs/btelo-forge/internal/sayaloud"
	"github.com/btelolabs/btelo-forge/internal/screentext"
)

func TestTheTriggerAsksOnceThePointerRestsOnAWord(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	tr := &lookupTrigger{since: start}
	pt := image.Pt(100, 100)
	if a := tr.step(at(0), pt, screentext.Keys{}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("at once: %+v", a)
	}
	if a := tr.step(at(200), pt.Add(image.Pt(2, 1)), screentext.Keys{}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("a tremble is resting too, but not long enough yet: %+v", a)
	}
	if a := tr.step(at(400), pt, screentext.Keys{}, true, 0, lookupRest); a.kind != lookupAsk || a.at != pt {
		t.Fatalf("after resting: %+v", a)
	}
	if a := tr.step(at(900), pt, screentext.Keys{}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("asked twice for one rest: %+v", a)
	}
	// The word is shown; moving within it asks for nothing, leaving it takes its answer away.
	tr.box = image.Rect(90, 95, 140, 110)
	if a := tr.step(at(1000), image.Pt(120, 102), screentext.Keys{}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("within the word: %+v", a)
	}
	if a := tr.step(at(2000), image.Pt(120, 102), screentext.Keys{}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("resting within the word shown: %+v", a)
	}
	if a := tr.step(at(2100), image.Pt(300, 300), screentext.Keys{}, true, 0, lookupRest); a.kind != lookupLeave {
		t.Fatalf("leaving the word: %+v", a)
	}
	if a := tr.step(at(2500), image.Pt(300, 300), screentext.Keys{}, true, 0, lookupRest); a.kind != lookupAsk {
		t.Fatalf("resting on the next: %+v", a)
	}
}

func TestTheTriggerWaitsWhileTypingOrClicking(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	tr := &lookupTrigger{since: start}
	pt := image.Pt(10, 10)
	tr.step(at(0), pt, screentext.Keys{}, true, 0, lookupRest)
	if a := tr.step(at(500), pt, screentext.Keys{Others: true}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("while typing: %+v", a)
	}
	if a := tr.step(at(600), pt, screentext.Keys{}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("just after typing: %+v", a)
	}
	if a := tr.step(at(1000), pt, screentext.Keys{}, true, 0, lookupRest); a.kind != lookupAsk {
		t.Fatalf("resting after typing: %+v", a)
	}
	tr = &lookupTrigger{since: start}
	tr.step(at(0), pt, screentext.Keys{}, true, 0, lookupRest)
	if a := tr.step(at(500), pt, screentext.Keys{Buttons: true}, true, 0, lookupRest); a.kind != lookupNone {
		t.Fatalf("while a button is held: %+v", a)
	}
}

func TestTheTriggerLooksUpOnlyWhileTheKeyIsHeldAlone(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	tr := &lookupTrigger{since: start}
	pt := image.Pt(10, 10)
	ctrl := screentext.Keys{Mods: screentext.Ctrl}
	if a := tr.step(at(1000), pt, screentext.Keys{}, false, screentext.Ctrl, lookupRest); a.kind != lookupNone {
		t.Fatalf("resting without the key: %+v", a)
	}
	if a := tr.step(at(1100), pt, screentext.Keys{Mods: screentext.Ctrl, Others: true}, false, screentext.Ctrl, lookupRest); a.kind != lookupNone {
		t.Fatalf("Ctrl+C: %+v", a)
	}
	if a := tr.step(at(1600), pt, ctrl, false, screentext.Ctrl, lookupRest); a.kind != lookupAsk {
		t.Fatalf("the key held alone over a word rested on: %+v", a)
	}
	tr.box = image.Rect(0, 0, 30, 20)
	if a := tr.step(at(1700), pt, screentext.Keys{Escape: true}, false, screentext.Ctrl, lookupRest); a.kind != lookupLeave {
		t.Fatalf("Esc: %+v", a)
	}
	if a := tr.step(at(2500), pt, ctrl, false, screentext.Ctrl, lookupRest); a.kind != lookupNone {
		t.Fatalf("a word put away with Esc came back without the pointer moving: %+v", a)
	}
}

// fakeScreen is a screen with one word on it, and a pointer and keys the test moves.
type fakeScreen struct {
	mu     sync.Mutex
	pt     image.Point
	keys   screentext.Keys
	word   screentext.Word
	read   int
	closed bool
}

func (f *fakeScreen) WordAt(ctx context.Context, pt image.Point) (screentext.Word, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.read++
	if !pt.In(f.word.Box) {
		return screentext.Word{}, screentext.ErrNoText
	}
	return f.word, nil
}
func (f *fakeScreen) Keys() screentext.Keys { f.mu.Lock(); defer f.mu.Unlock(); return f.keys }
func (f *fakeScreen) Pointer() image.Point  { f.mu.Lock(); defer f.mu.Unlock(); return f.pt }
func (f *fakeScreen) Supported() bool       { return true }
func (f *fakeScreen) Close()                { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

func (f *fakeScreen) point(pt image.Point, keys screentext.Keys) {
	f.mu.Lock()
	f.pt, f.keys = pt, keys
	f.mu.Unlock()
}

func (f *fakeScreen) reads() int { f.mu.Lock(); defer f.mu.Unlock(); return f.read }

// lookupWorld is an app with a fake screen and a fake service that answers every word the same.
type lookupWorld struct {
	x      *harness
	screen *fakeScreen
	voice  *fakeVoice
	mu     sync.Mutex
	asked  []string // the last message of each question
	played []int    // the bytes of each sound played
}

func newLookupWorld(t *testing.T) *lookupWorld {
	w := &lookupWorld{x: newHarness(t)}
	w.screen = &fakeScreen{word: screentext.Word{Text: "serendipitous", Line: "The serendipitous discovery of penicillin.", Index: 4,
		Box: image.Rect(400, 300, 520, 318), Source: screentext.Recognized}}
	before := newLookupAdapter
	newLookupAdapter = func() screentext.Adapter { return w.screen }
	t.Cleanup(func() { newLookupAdapter = before })
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &body)
		w.mu.Lock()
		w.asked = append(w.asked, body.Messages[len(body.Messages)-1].Content)
		w.mu.Unlock()
		rw.Header().Set("Content-Type", "text/event-stream")
		last := body.Messages[len(body.Messages)-1].Content
		pieces := []string{"WORD: serendipitous /ˌserənˈdɪpɪtəs/ adj.\n", "HERE: 意外发现的\n", "ALSO: 侥幸的；机缘巧合的"}
		if _, rest, ok := strings.Cut(last, "⟦"); ok && !strings.HasPrefix(rest, "serendipitous⟧") {
			word, _, _ := strings.Cut(rest, "⟧")
			_, line, _ := strings.Cut(last, "Line: ")
			pieces = []string{"WORD: " + word + "\n", "HERE: the meaning of " + word + " in “" + strings.SplitN(line, "\n", 2)[0] + "”\n", "ALSO: -"}
		}
		for _, piece := range pieces {
			chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": piece}}}})
			rw.Write([]byte("data: " + string(chunk) + "\n\n"))
			rw.(http.Flusher).Flush()
		}
		rw.Write([]byte("data: [DONE]\n\n"))
	}))
	t.Cleanup(srv.Close)
	a := w.x.a
	a.ai.config = &ai.Config{Providers: []ai.Provider{{ID: "svc", Name: localeText("Example AI"), BaseURL: srv.URL,
		Models: []ai.RemoteModel{{ID: "m", Name: localeText("Example Mini"), Model: "m"}}}}}
	if err := a.ai.keys.Set("svc", "key"); err != nil {
		t.Fatal(err)
	}
	a.settings.Lookup.Model = "svc/m" // a service only ever by the user's choice
	w.x.h.overlaysOn = true
	// A voice of its own, and the words said heard by the test rather than the speakers.
	w.voice = &fakeVoice{}
	beforeSay, beforePlay := newSayAdapter, lookupPlay
	newSayAdapter = func() sayaloud.Adapter { return w.voice }
	lookupPlay = func(pcm []byte, stop <-chan struct{}) error {
		w.mu.Lock()
		w.played = append(w.played, len(pcm))
		w.mu.Unlock()
		return nil
	}
	t.Cleanup(func() { newSayAdapter, lookupPlay = beforeSay, beforePlay })
	return w
}

// fakeVoice says every text as a tenth of a second of a tone, and counts what it was asked to say.
type fakeVoice struct {
	mu   sync.Mutex
	said []string
}

func (v *fakeVoice) Voices() []sayaloud.Voice {
	return []sayaloud.Voice{{ID: "en-voice", Name: "Example English", Lang: "en-US"}, {ID: "zh-voice", Name: "Example Chinese", Lang: "zh-CN"}}
}

func (v *fakeVoice) Render(text, voice string, speed float64) ([]byte, error) {
	v.mu.Lock()
	v.said = append(v.said, voice+":"+text)
	v.mu.Unlock()
	var pcm []byte
	for i := range sayaloud.Rate / 10 {
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(6000*math.Sin(float64(i)/5))))
	}
	return pcm, nil
}

func (v *fakeVoice) Supported() bool { return true }
func (v *fakeVoice) Close()          {}

func (v *fakeVoice) count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.said)
}

func (w *lookupWorld) plays() []int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]int(nil), w.played...)
}

// lookAt points at word in line and waits for its answer to show.
func (w *lookupWorld) lookAt(word, line string) *lookupShown {
	w.x.t.Helper()
	w.screen.mu.Lock()
	w.screen.word = screentext.Word{Text: word, Line: line, Index: strings.Index(line, word), Box: image.Rect(400, 300, 520, 318), Source: screentext.Recognized}
	w.screen.mu.Unlock()
	w.screen.point(image.Pt(900, 700), screentext.Keys{})
	w.x.pump(5*time.Second, func() bool { return w.x.a.look.shown == nil })
	w.screen.point(image.Pt(450, 310), screentext.Keys{})
	a := w.x.a
	w.x.pump(10*time.Second, func() bool {
		sh := a.look.shown
		return sh != nil && sh.word.Text == word && sh.status == "" && sh.entry.Here != ""
	})
	return a.look.shown
}

func (w *lookupWorld) questions() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.asked...)
}

func TestPointingAtAWordShowsWhatItMeansBesideIt(t *testing.T) {
	w := newLookupWorld(t)
	x, a := w.x, w.x.a
	if into := a.lookupInto(); into.Code != "en" {
		t.Fatalf("someone using the app in English reads answers in %s by default", into.Name)
	}
	a.settings.Lookup.Into = "zh-Hans"
	a.settings.Lookup.On = true
	a.lookupApply()
	w.screen.point(image.Pt(450, 310), screentext.Keys{})
	x.pump(10*time.Second, func() bool { sh := a.look.shown; return sh != nil && sh.status == "" && sh.entry.Here != "" })
	sh := a.look.shown
	if sh.entry.Word != "serendipitous /ˌserənˈdɪpɪtəs/ adj." || sh.entry.Here != "意外发现的" || sh.entry.Also != "侥幸的；机缘巧合的" {
		t.Fatalf("%+v", sh.entry)
	}
	open := x.h.open()
	if len(open) != 1 {
		t.Fatalf("%d panels open", len(open))
	}
	pop := open[0]
	if !pop.opts.ClickThrough || !pop.opts.Excluded {
		t.Fatalf("the panel must let the mouse through and stay out of pictures of the screen: %+v", pop.opts)
	}
	if b := pop.Bounds(); b.Min.Y < 318 || b.Min.Y > 330 || b.Dx() < lookupMinWidth || b.Overlaps(w.screen.word.Box) {
		t.Fatalf("the panel is at %v for the word at %v", b, w.screen.word.Box)
	}
	if pop.shown == nil {
		t.Fatal("nothing was drawn")
	}
	q := w.questions()
	if len(q) != 1 || !strings.Contains(q[0], "The ⟦serendipitous⟧ discovery of penicillin.") || !strings.Contains(q[0], "Answer in Simplified Chinese.") {
		t.Fatalf("asked %q", q)
	}
	if len(a.look.history) != 1 || a.look.history[0].Word != "serendipitous" {
		t.Fatalf("history %+v", a.look.history)
	}

	// The pointer leaves the word: its answer goes. Coming back shows it at once, from what was kept.
	w.screen.point(image.Pt(900, 700), screentext.Keys{})
	x.pump(5*time.Second, func() bool { return a.look.shown == nil })
	if len(x.h.open()) != 0 {
		t.Fatal("the panel stayed open")
	}
	w.screen.point(image.Pt(460, 309), screentext.Keys{})
	x.pump(5*time.Second, func() bool { sh := a.look.shown; return sh != nil && sh.entry.Here != "" })
	if q := w.questions(); len(q) != 1 {
		t.Fatalf("the same word in the same line was asked again: %d questions", len(q))
	}

	// Turned off, nothing is watched and the screen is let go.
	a.settings.Lookup.On = false
	a.lookupApply()
	x.frame(Input{})
	if a.look.watch != nil || a.look.adapter != nil || !w.screen.closed || len(x.h.open()) != 0 {
		t.Fatalf("still on after turning off: watch %v adapter %v closed %v", a.look.watch, a.look.adapter, w.screen.closed)
	}
}

func TestHoldingTheChosenKeyLooksUpWhileItIsOff(t *testing.T) {
	w := newLookupWorld(t)
	x, a := w.x, w.x.a
	a.settings.Lookup.Hold = "ctrl"
	a.lookupApply()
	w.screen.point(image.Pt(450, 310), screentext.Keys{})
	time.Sleep(4 * lookupRest)
	x.frame(Input{})
	if n := w.screen.reads(); n != 0 || a.look.shown != nil {
		t.Fatalf("looked up without the key: %d reads", n)
	}
	w.screen.point(image.Pt(450, 310), screentext.Keys{Mods: screentext.Ctrl, Others: true}) // Ctrl+C
	time.Sleep(4 * lookupRest)
	x.frame(Input{})
	if n := w.screen.reads(); n != 0 {
		t.Fatalf("looked up on a shortcut: %d reads", n)
	}
	w.screen.point(image.Pt(450, 310), screentext.Keys{Mods: screentext.Ctrl})
	x.pump(10*time.Second, func() bool { sh := a.look.shown; return sh != nil && sh.entry.Here != "" })
}

func TestTheHotkeyTurnsLookingUpOnAndOff(t *testing.T) {
	w := newLookupWorld(t)
	x, a := w.x, w.x.a
	a.handleHotkeys([]int{hotkeyLookup})
	if !a.settings.Lookup.On || a.look.watch == nil {
		t.Fatal("the hotkey did not turn it on")
	}
	if sh := a.look.shown; sh == nil || sh.note != a.u.t("Translate on screen: on") || len(x.h.open()) != 1 {
		t.Fatalf("it did not say so: %+v", sh)
	}
	x.pump(5*time.Second, func() bool { return a.look.shown == nil }) // the note goes by itself
	a.handleHotkeys([]int{hotkeyLookup})
	if a.settings.Lookup.On || a.look.watch != nil {
		t.Fatal("the hotkey did not turn it off")
	}
	if got := defaultHotkeys().Lookup; got.Key == 0 {
		t.Fatal("translating on the screen has no hotkey by default")
	}
}

func TestAServiceExplainsWordsOnlyByTheUsersChoice(t *testing.T) {
	w := newLookupWorld(t)
	a := w.x.a
	a.settings.Lookup.Model = ""
	if ch, ok := a.lookupModel(); ok {
		t.Fatalf("a service was picked without a word from the user: %+v", ch)
	}
	a.settings.Lookup.On = true
	a.lookupApply()
	w.screen.point(image.Pt(450, 310), screentext.Keys{})
	w.x.pump(10*time.Second, func() bool { return a.look.shown != nil })
	if sh := a.look.shown; sh.err == "" || len(w.questions()) != 0 {
		t.Fatalf("with no model: %+v, %d questions", sh, len(w.questions()))
	}
}

func TestThePanelStaysOnTheDisplay(t *testing.T) {
	display := image.Rect(0, 0, 1920, 1080)
	size := image.Pt(300, 120)
	if got := lookupPlace(image.Rect(100, 100, 160, 120), size, 6, display); got.Min != image.Pt(100, 126) {
		t.Errorf("below: %v", got)
	}
	if got := lookupPlace(image.Rect(100, 1000, 160, 1020), size, 6, display); got.Max.Y != 994 {
		t.Errorf("above, with no room below: %v", got)
	}
	if got := lookupPlace(image.Rect(1800, 100, 1900, 120), size, 6, display); got.Max.X != 1920 {
		t.Errorf("kept inside on the right: %v", got)
	}
	if got := lookupPlace(image.Rect(-50, 100, 10, 120), size, 6, display); got.Min.X != 0 {
		t.Errorf("kept inside on the left: %v", got)
	}
}

func TestTheLookupTabIsPinnable(t *testing.T) {
	x := newHarness(t)
	x.a.openLookupTab()
	x.frame(Input{})
	if spec, ok := tabSpec(x.a.doc); !ok || spec.Kind != tabLookup {
		t.Fatalf("%+v %v", spec, ok)
	}
	x.a.openLookupTab()
	n := 0
	for _, d := range x.a.docs {
		if d.lookupTab {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d tabs", n)
	}
}

// TestLookupScreens saves the panel beside a word and the tool's tab, in each language, for looking at.
func TestLookupScreens(t *testing.T) {
	if os.Getenv("FORGE_SHOTS") == "" {
		t.Skip("set FORGE_SHOTS to a folder to render the screens")
	}
	for _, lang := range []Language{English, Chinese} {
		w := newLookupWorld(t)
		x, a := w.x, w.x.a
		a.u.lang = lang
		a.settings.Lookup.Into = "zh-Hans"
		a.settings.Lookup.From = []string{"en", "de"}
		a.settings.Lookup.Speak = true
		a.settings.Lookup.On = true
		a.lookupApply()
		w.lookAt("cogent", "Her argument was cogent, yet the committee remained skeptical.")
		w.lookAt("Meilenstein", "Die Entdeckung war ein Meilenstein der Wissenschaft.")
		w.lookAt("serendipitous", "The serendipitous discovery of penicillin.")
		x.shotOverlay(x.h.open()[0], string(lang)+"-lookup-panel")
		a.settings.Lookup.Size = "large"
		a.look.dirtyShown()
		x.frame(Input{})
		x.shotOverlay(x.h.open()[0], string(lang)+"-lookup-panel-large")
		a.settings.Lookup.Size = ""
		x.settle(5 * time.Second)
		x.shot(string(lang) + "-lookup-start")
		a.openLookupTab()
		x.pump(5*time.Second, func() bool { return len(a.lookupVoices()) > 0 })
		x.settle(5 * time.Second)
		x.shot(string(lang) + "-lookup-tab")
		a.look.side = 1e6
		x.frame(Input{})
		x.frame(Input{})
		x.shot(string(lang) + "-lookup-tab-end")
		a.settings.Lookup.On = false
		a.lookupApply()
		x.frame(Input{})
	}
}

func TestOnlyWordsOfTheLanguagesChosenAreLookedUp(t *testing.T) {
	w := newLookupWorld(t)
	x, a := w.x, w.x.a
	a.settings.Lookup.From = []string{"en"}
	a.settings.Lookup.Into = "zh-Hans"
	a.settings.Lookup.On = true
	a.lookupApply()
	// A Chinese word is read, and left alone: no panel, no question.
	w.screen.mu.Lock()
	w.screen.word = screentext.Word{Text: "评估", Line: "我们需要评估风险。", Index: 12, Box: image.Rect(400, 300, 440, 318)}
	w.screen.mu.Unlock()
	w.screen.point(image.Pt(410, 310), screentext.Keys{})
	x.pump(3*time.Second, func() bool { return w.screen.reads() > 0 })
	read := time.Now()
	x.pump(2*time.Second, func() bool { return time.Since(read) > 500*time.Millisecond })
	if a.look.shown != nil || len(w.questions()) != 0 || len(x.h.open()) != 0 {
		t.Fatalf("a Chinese word was looked up with only English chosen: %d questions", len(w.questions()))
	}
	// An English word is, and the model is told it is English.
	w.lookAt("cogent", "Her argument was cogent, yet the committee remained skeptical.")
	q := w.questions()
	if len(q) != 1 || !strings.Contains(q[0], "The word is English.") {
		t.Fatalf("asked %q", q)
	}
}

func TestAnswersAndSoundsAreKeptOnDisk(t *testing.T) {
	w := newLookupWorld(t)
	x, a := w.x, w.x.a
	a.settings.Lookup.Into = "zh-Hans"
	a.settings.Lookup.Speak = true
	a.settings.Lookup.On = true
	a.lookupApply()
	line := "The cogent argument won."
	w.lookAt("cogent", line)
	x.pump(10*time.Second, func() bool { s := a.lookupStore().size(); return s.Answers == 1 && s.Sounds == 1 })
	if s := a.lookupStore().size(); s.Answers != 1 || s.Sounds != 1 {
		t.Fatalf("kept %+v", s)
	}
	if w.voice.count() != 1 || len(w.plays()) != 1 {
		t.Fatalf("said %d, played %d", w.voice.count(), len(w.plays()))
	}
	// Said in a voice of the word's language, as the voice was left to it.
	if said := w.voice.said[0]; said != "en-voice:cogent" {
		t.Fatalf("said %q", said)
	}

	// The app starts again: the answer and the sound come from the disk, the model and the voice are not asked.
	a.lookupClose()
	a.look = lookupState{}
	a.lookupApply()
	w.lookAt("cogent", line)
	x.pump(5*time.Second, func() bool { return len(w.plays()) == 2 })
	if q := w.questions(); len(q) != 1 {
		t.Fatalf("asked again: %d questions", len(q))
	}
	if w.voice.count() != 1 {
		t.Fatalf("the voice said it again: %d", w.voice.count())
	}
	plays := w.plays()
	if len(plays) != 2 || plays[1] < plays[0]*8/10 {
		t.Fatalf("played %v: the kept sound must be the word, decoded", plays)
	}
	// And the history lasted too.
	if len(a.look.history) != 1 || a.look.history[0].Line != line {
		t.Fatalf("history %+v", a.look.history)
	}
}

func TestAWordFromAnotherLineIsShownWhileItIsAskedAgain(t *testing.T) {
	w := newLookupWorld(t)
	a := w.x.a
	a.settings.Lookup.On = true
	a.lookupApply()
	w.lookAt("bank", "We sat on the bank of the river.")
	// In another line the answer of the first is shown at once, and asked for this line.
	sh := w.lookAt("bank", "She went to the bank for a loan.")
	if q := w.questions(); len(q) != 2 || !strings.Contains(sh.entry.Here, "for a loan") {
		t.Fatalf("%d questions, shown %q", len(q), sh.entry.Here)
	}
	// Chosen to be reused, it is not asked again in a third line.
	a.settings.Lookup.Reuse = true
	sh = w.lookAt("Bank", "Bank holidays are on Mondays.")
	if q := w.questions(); len(q) != 2 || !strings.Contains(sh.entry.Here, "for a loan") {
		t.Fatalf("%d questions, shown %q", len(q), sh.entry.Here)
	}
}

func TestTheRestChosenIsWaited(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	tr := &lookupTrigger{since: start}
	pt := image.Pt(5, 5)
	tr.step(at(0), pt, screentext.Keys{}, true, 0, time.Second)
	if a := tr.step(at(700), pt, screentext.Keys{}, true, 0, time.Second); a.kind != lookupNone {
		t.Fatalf("asked before the rest chosen: %+v", a)
	}
	if a := tr.step(at(1050), pt, screentext.Keys{}, true, 0, time.Second); a.kind != lookupAsk {
		t.Fatalf("not asked after the rest chosen: %+v", a)
	}
	if (lookupSettings{}).rest() != lookupRest || (lookupSettings{Rest: 99999}).rest() != 5*time.Second {
		t.Fatal("rests")
	}
}

func TestNumbersAreGrouped(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 100000: "100,000", 1234567: "1,234,567", -4200: "-4,200"} {
		if got := groupDigits(n); got != want {
			t.Errorf("groupDigits(%d) = %q, want %q", n, got, want)
		}
	}
}
