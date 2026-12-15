package ui

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/btelolabs/btelo-forge/internal/ai"
	"github.com/btelolabs/btelo-forge/internal/sayaloud"
	"github.com/btelolabs/btelo-forge/internal/screentext"
	"github.com/btelolabs/btelo-forge/internal/translate"
)

// Translating on the screen: pointing at a word anywhere, in any program, shows what it means in its line, worked
// out by a language model. It looks words up while it is on, turned on and off with its hotkey or in its tab, or
// while a key chosen for it is held on its own. Reading the word is the system's (screentext.Adapter); the answer
// is a model's, asked through the runtime as the chat's are.

// lookupSettings are the choices of translating on the screen, kept between runs.
type lookupSettings struct {
	On    bool     `json:"on,omitempty"`    // pointing at a word looks it up
	Hold  string   `json:"hold,omitempty"`  // a key of lookupHolds held on its own looks words up while it is off; "" none
	Rest  int      `json:"rest,omitempty"`  // milliseconds the pointer rests on a word before it is looked up; 0 is lookupRest
	From  []string `json:"from,omitempty"`  // the languages whose words are looked up; none is every language
	Into  string   `json:"into,omitempty"`  // the language of the answers; "" is the interface's
	Model string   `json:"model,omitempty"` // the model chosen; a service's only by this choice
	Size  string   `json:"size,omitempty"`  // the panel's text: one of lookupSizes; "" is the middle one
	Brief bool     `json:"brief,omitempty"` // the panel shows the meaning in the line only, without the other meanings
	Reuse bool     `json:"reuse,omitempty"` // a word looked up in another line is shown as it was, without asking again
	Speak bool     `json:"speak,omitempty"` // each word is said aloud as it is looked up
	Voice string   `json:"voice,omitempty"` // the voice it is said in; "" is one of the word's language
	Rate  float64  `json:"rate,omitempty"`  // how fast it is said, times the usual; 0 is the usual
}

// lookupRests are the times to rest on a word offered, in milliseconds.
var lookupRests = []int{150, 350, 600, 1000}

// lookupSize is a size of the panel's text.
type lookupSize struct {
	key   string
	scale float32
}

// lookupSizes are the sizes offered, the usual one second, named by lookupSizeNames.
var lookupSizes = []lookupSize{{"small", 0.85}, {"", 1}, {"large", 1.2}}

var lookupSizeNames = msgs("Small", "Medium", "Large")

// lookupScale is how much larger than usual the panel's text is.
func (l lookupSettings) lookupScale() float32 {
	for _, sz := range lookupSizes {
		if sz.key == l.Size {
			return sz.scale
		}
	}
	return 1
}

// rest is how long the pointer rests on a word before it is looked up.
func (l lookupSettings) rest() time.Duration {
	if l.Rest <= 0 {
		return lookupRest
	}
	return time.Duration(min(l.Rest, 5000)) * time.Millisecond
}

// from are the languages chosen whose words are looked up; none is every language.
func (l lookupSettings) from() []translate.Language {
	var out []translate.Language
	for _, code := range l.From {
		if i := slices.IndexFunc(translate.Languages, func(x translate.Language) bool { return x.Code == code }); i >= 0 {
			out = append(out, translate.Languages[i])
		}
	}
	return out
}

// lookupHold is a key that may be held to look words up.
type lookupHold struct {
	key  string
	mods screentext.Mods
	name string
}

// lookupHolds are the keys offered, none first.
var lookupHolds = []lookupHold{{"", 0, "None"}, {"ctrl", screentext.Ctrl, "Ctrl"}, {"alt", screentext.Alt, "Alt"}, {"shift", screentext.Shift, "Shift"}}

func holdMods(key string) screentext.Mods {
	for _, h := range lookupHolds {
		if h.key == key {
			return h.mods
		}
	}
	return 0
}

const (
	// lookupBestModel answered the words of TestRealModelTranslates best of the small models tried, and soonest:
	// the right sense of each English word, its first words in a third of a second.
	lookupBestModel = "qwen3-4b"
	lookupRest      = 350 * time.Millisecond // how long the pointer rests on a word before it is looked up
	lookupPoll      = 30 * time.Millisecond  // how often the pointer and the keys are looked at
	lookupSlack     = 6                      // pixels around a word the pointer may stray before its answer goes
	lookupReadLimit = 3 * time.Second        // a program that does not say what is under the pointer is given up on
	lookupIdle      = 10 * time.Minute       // a model loaded for looking words up is let go after this long unused
	lookupKept      = 100000                 // answers kept on disk, and sounds of words said: past it the least recently used go
	lookupHistory   = 200                    // words looked up kept and shown in the tab
)

// newLookupAdapter is the system's way to read words on the screen; tests give one of their own.
var newLookupAdapter = screentext.NewAdapter

// newSayAdapter is the system's way to say words aloud; tests give one of their own.
var newSayAdapter = sayaloud.NewAdapter

// lookupState is translating on the screen while the app runs.
type lookupState struct {
	adapter screentext.Adapter // made when first needed, closed when nothing looks words up
	watch   *lookupWatch       // looks at the pointer and keys while words are looked up
	store   lookupStore
	pop     *surface     // the answer over the screen
	shown   *lookupShown // what it shows; nil when it is not shown
	popAt   image.Rectangle
	cancel  context.CancelFunc // ends the reading and the answer under way
	seq     int                // the lookup under way; a result of another is dropped
	history []lookupRecord     // the newest first, kept between runs in lookupHistoryFile
	read    bool               // the history was read from its file
	loaded  string             // a model this loaded, which it lets go when it is no longer needed
	used    time.Time          // when a word was last looked up
	idle    *time.Timer        // fires lookupIdle after it, to let the model go
	failed  string             // why the last word could not be read, for the tab
	say     lookupSay
	size    translate.StoreSize // what the store holds, as the tab last asked
	sizeAt  time.Time
	armed   time.Time // when the button that clears the store was first clicked
	scroll  float32   // the tab's history, scrolled
	content float32
	side    float32 // the tab's choices, scrolled
	sideH   float32
}

// lookupShown is what the answer over the screen shows.
type lookupShown struct {
	seq    int
	word   screentext.Word
	entry  translate.Entry
	status string // what is being done, such as loading the model; "" once the answer is in
	prior  bool   // entry is the word's answer in another line, shown until this line's arrives
	err    string
	note   string // a word of its own instead of an answer, such as that looking up was turned on
	dirty  bool
	// display is the desktop's area of the display the word is on, where the panel is kept.
	display image.Rectangle
}

// lookupRecord is a word looked up, for the tab.
type lookupRecord struct {
	Word  string          `json:"word"`
	Line  string          `json:"line"`
	Entry translate.Entry `json:"entry"`
	Model string          `json:"model"`
	At    time.Time       `json:"at"`
}

// lookupHistoryFile is where the words looked up are kept between runs.
func (a *App) lookupHistoryFile() string { return filepath.Join(a.stateDir, "lookup-history.json") }

// lookupReadHistory reads the words looked up in earlier runs, once.
func (a *App) lookupReadHistory() {
	s := &a.look
	if s.read {
		return
	}
	s.read = true
	data, err := os.ReadFile(a.lookupHistoryFile())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var list []lookupRecord
	if err == nil {
		err = json.Unmarshal(data, &list)
	}
	if err != nil {
		a.logError("lookup", "the words looked up could not be read", err)
		return
	}
	s.history = append(s.history, list[:min(len(list), lookupHistory)]...)
}

// lookupSaveHistory keeps the words looked up for the next run.
func (a *App) lookupSaveHistory() {
	data, err := json.MarshalIndent(a.look.history, "", "  ")
	if err == nil {
		if err = os.MkdirAll(a.stateDir, 0o755); err == nil {
			tmp := a.lookupHistoryFile() + ".tmp"
			if err = os.WriteFile(tmp, data, 0o600); err == nil {
				err = os.Rename(tmp, a.lookupHistoryFile())
			}
		}
	}
	if err != nil {
		a.logError("lookup", "the words looked up could not be saved", err)
	}
}

// lookupForget takes a word out of the history; i < 0 takes them all.
func (a *App) lookupForget(i int) {
	s := &a.look
	if i < 0 {
		s.history = nil
	} else if i < len(s.history) {
		s.history = slices.Delete(s.history, i, i+1)
	}
	a.lookupSaveHistory()
}

// lookupActive reports whether anything looks words up: the switch, or a key to hold.
func (a *App) lookupActive() bool {
	return a.settings.Lookup.On || holdMods(a.settings.Lookup.Hold) != 0
}

// lookupApply starts or stops looking at the pointer to match the settings; it is called when they change.
func (a *App) lookupApply() {
	s := &a.look
	a.lookupReadHistory()
	if !a.lookupActive() {
		if s.watch != nil {
			s.watch.close()
			s.watch = nil
		}
		a.lookupCancel()
		if s.shown != nil && s.shown.note == "" {
			a.lookupHide()
		}
		if s.adapter != nil {
			s.adapter.Close()
			s.adapter = nil
		}
		a.lookupRelease()
		return
	}
	if s.adapter == nil {
		s.adapter = newLookupAdapter()
	}
	if !s.adapter.Supported() {
		return
	}
	if s.watch == nil {
		s.watch = startLookupWatch(s.adapter, func(act lookupAct) { a.post(func() { a.lookupAct(act) }) })
	}
	s.watch.set(a.settings.Lookup.On, holdMods(a.settings.Lookup.Hold), a.settings.Lookup.rest())
}

// lookupToggle turns looking up words on or off, as its hotkey does, and says so beside the pointer.
func (a *App) lookupToggle() {
	l := &a.settings.Lookup
	l.On = !l.On
	a.saveSettings()
	a.lookupApply()
	note := a.u.t("Translate on screen: off")
	if l.On {
		note = a.u.t("Translate on screen: on")
	}
	if l.On && !a.look.adapter.Supported() {
		note = a.u.t("Translating on the screen works on Windows for now")
	}
	a.lookupNote(note)
}

// dirtyShown has the panel drawn again, as a choice of how it looks changed.
func (s *lookupState) dirtyShown() {
	if s.shown != nil {
		s.shown.dirty = true
	}
}

// lookupNote shows a few words beside the pointer for a moment.
func (a *App) lookupNote(text string) {
	s := &a.look
	pt := image.Point{}
	if host, ok := a.host.(overlayHost); ok {
		pt = host.Pointer()
	}
	s.seq++
	seq := s.seq
	s.shown = &lookupShown{seq: seq, word: screentext.Word{Box: image.Rectangle{Min: pt, Max: pt.Add(image.Pt(1, 18))}}, note: text, dirty: true}
	time.AfterFunc(1500*time.Millisecond, func() {
		a.post(func() {
			if sh := a.look.shown; sh != nil && sh.seq == seq && sh.note != "" {
				a.lookupHide()
			}
		})
	})
	a.lookupDraw()
}

// lookupCancel ends the reading and the answer under way, if any.
func (a *App) lookupCancel() {
	if s := &a.look; s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

// lookupAct does what watching the pointer found to do.
func (a *App) lookupAct(act lookupAct) {
	if a.look.watch == nil {
		return // turned off meanwhile
	}
	switch act.kind {
	case lookupAsk:
		a.lookupAsk(act.at)
	case lookupLeave:
		a.lookupCancel()
		a.lookupHide()
	}
}

// lookupAsk reads the word at pt and has it explained.
func (a *App) lookupAsk(pt image.Point) {
	s := &a.look
	a.lookupCancel()
	s.seq++
	seq := s.seq
	ctx, cancel := context.WithCancel(a.life)
	s.cancel = cancel
	ad := s.adapter
	a.background(func(context.Context) {
		read, stop := context.WithTimeout(ctx, lookupReadLimit)
		w, err := ad.WordAt(read, pt)
		stop()
		a.post(func() { a.lookupRead(ctx, seq, w, err) })
	})
}

// lookupRead shows the word read and asks for its meaning, which may be kept from before.
func (a *App) lookupRead(ctx context.Context, seq int, w screentext.Word, err error) {
	s := &a.look
	if seq != s.seq || ctx.Err() != nil {
		return
	}
	if err != nil {
		if !errors.Is(err, screentext.ErrNoText) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			s.failed = err.Error()
		}
		return
	}
	s.failed = ""
	from := a.settings.Lookup.from()
	if !translate.LookedUp(from, w.Text) {
		return // a word of a language not chosen, or no word at all
	}
	if s.watch != nil {
		s.watch.shown(w.Box)
	}
	sh := &lookupShown{seq: seq, word: w, dirty: true}
	s.shown = sh
	if a.settings.Lookup.Speak {
		a.lookupSayWord(w.Text)
	}
	req := translate.Request{Word: w.Text, Line: w.Line, Index: w.Index, Into: a.lookupInto()}
	req.From, _ = translate.Source(from, w.Text)
	ch, ok := a.lookupModel()
	if !ok {
		sh.err = a.u.t("Download a language model or add an API key in Settings → AI models first")
		a.lookupDraw()
		return
	}
	store := a.lookupStore()
	if answer, kept := store.answer(req); kept {
		sh.entry = translate.Parse(answer)
		a.lookupDone(sh, req, ch)
		a.lookupDraw()
		return
	}
	sh.status = a.u.t("Translating…")
	if answer, kept := store.recent(req); kept {
		// The word as it was explained in another line: shown at once, and kept when asked to; else asked again
		// for this line, and shown until the new answer says what it means here.
		sh.entry, sh.prior = translate.Parse(answer), true
		if a.settings.Lookup.Reuse {
			a.lookupDone(sh, req, ch)
			a.lookupDraw()
			return
		}
		sh.status = a.u.t("Checking what it means in this line…")
	}
	a.lookupDraw()
	cfg, engine := a.ai.config, a.settings.AIEngine
	loading := a.u.tf("Loading %s…", a.mailModelName(ch))
	_, ready := a.ai.rt.Endpoint(ch.ID)
	a.background(func(context.Context) {
		ep, err := a.lookupEndpoint(ctx, cfg, ch, engine, ready, func() {
			a.post(func() {
				if sh := a.look.shown; sh != nil && sh.seq == seq {
					sh.status, sh.dirty = loading, true
				}
			})
		})
		if err == nil {
			a.post(func() {
				if sh := a.look.shown; sh != nil && sh.seq == seq && sh.entry.Empty() {
					sh.status, sh.dirty = a.u.t("Translating…"), true
				}
			})
			var text strings.Builder
			_, err = ep.Chat(ctx, req.Messages(), translate.Options(), func(c ai.Chunk) {
				text.WriteString(c.Text)
				so := text.String()
				a.post(func() { a.lookupAnswer(seq, so) })
			})
			if err == nil {
				store.putAnswer(req, ch.ID, text.String())
			}
		}
		a.post(func() { a.lookupFinished(seq, req, ch, err) })
	})
}

// lookupAnswer shows as much of the answer as has arrived; an answer from another line stays until this one says
// what the word means here.
func (a *App) lookupAnswer(seq int, text string) {
	sh := a.look.shown
	if sh == nil || sh.seq != seq {
		return
	}
	e := translate.Parse(text)
	if sh.prior && e.Here == "" {
		return
	}
	sh.entry, sh.prior, sh.dirty = e, false, true
}

// lookupFinished is the end of an answer, or why there is none.
func (a *App) lookupFinished(seq int, req translate.Request, ch ai.Choice, err error) {
	s := &a.look
	if seq == s.seq {
		s.cancel = nil
	}
	sh := s.shown
	if sh == nil || sh.seq != seq {
		return
	}
	switch {
	case errors.Is(err, context.Canceled):
		return
	case err != nil:
		sh.status, sh.err = "", a.describeAI(err)
	default:
		a.lookupDone(sh, req, ch)
	}
	sh.dirty = true
}

// lookupDone records a word whose answer is in.
func (a *App) lookupDone(sh *lookupShown, req translate.Request, ch ai.Choice) {
	s := &a.look
	sh.status = ""
	if sh.entry.Empty() {
		sh.err = a.u.t("The model gave no answer")
		return
	}
	rec := lookupRecord{Word: req.Word, Line: req.Line, Entry: sh.entry, Model: ch.ID, At: time.Now()}
	s.history = slices.DeleteFunc(s.history, func(r lookupRecord) bool { return r.Word == rec.Word && r.Line == rec.Line })
	s.history = append([]lookupRecord{rec}, s.history...)
	if len(s.history) > lookupHistory {
		s.history = s.history[:lookupHistory]
	}
	a.lookupSaveHistory()
	s.used = time.Now()
	if s.idle == nil {
		s.idle = time.AfterFunc(lookupIdle, func() { a.post(a.lookupIdleCheck) })
	} else {
		s.idle.Reset(lookupIdle)
	}
	a.requestFrame()
}

// lookupEndpoint is where the model is asked: a service, or a model of this computer, loaded beside any other in
// memory rather than in its place, as the chat or the mail may be using one. onLoading is called when it has to be
// loaded first.
func (a *App) lookupEndpoint(ctx context.Context, cfg *ai.Config, ch ai.Choice, engine string, ready bool, onLoading func()) (ai.Endpoint, error) {
	if ch.Online() {
		return a.aiEndpoint(ctx, cfg, ch, engine, &aiAnswer{})
	}
	if ep, ok := a.ai.rt.Endpoint(ch.ID); ok {
		return ep, nil
	}
	e, ok := cfg.Engine(*ch.Local, engine)
	if !ok {
		return ai.Endpoint{}, errors.New("no engine for this model runs on this computer")
	}
	onLoading()
	if err := a.ai.rt.Load(cfg, ch.ID, e.ID, false); err != nil {
		return ai.Endpoint{}, err
	}
	if !ready {
		a.post(func() { a.look.loaded = ch.ID })
	}
	if err := a.ai.rt.Wait(ctx, ch.ID); err != nil {
		return ai.Endpoint{}, err
	}
	ep, ok := a.ai.rt.Endpoint(ch.ID)
	if !ok {
		return ai.Endpoint{}, errors.New("the model was unloaded")
	}
	return ep, nil
}

// lookupModels are the models that may explain words: those of the chat, which are language models of this
// computer that are downloaded and those of services with a key.
func (a *App) lookupModels() []ai.Choice { return a.mailModels() }

// lookupModel is the model that explains words: the user's choice; else a language model of this computer already
// in memory, which costs nothing more; else lookupBestModel; else the first downloaded. A service's is only ever the
// user's choice, as the words on the screen then leave this computer.
func (a *App) lookupModel() (ai.Choice, bool) {
	models := a.lookupModels()
	if i := slices.IndexFunc(models, func(ch ai.Choice) bool { return ch.ID == a.settings.Lookup.Model }); i >= 0 {
		return models[i], true
	}
	local := slices.DeleteFunc(slices.Clone(models), func(ch ai.Choice) bool { return ch.Online() })
	for _, ch := range local {
		if _, ready := a.ai.rt.Endpoint(ch.ID); ready {
			return ch, true
		}
	}
	if i := slices.IndexFunc(local, func(ch ai.Choice) bool { return ch.ID == lookupBestModel }); i >= 0 {
		return local[i], true
	}
	if len(local) > 0 {
		return local[0], true
	}
	return ai.Choice{}, false
}

// lookupInto is the language words are explained in.
func (a *App) lookupInto() translate.Language {
	if code := a.settings.Lookup.Into; code != "" {
		return translate.Find(code)
	}
	return translate.ForInterface(string(a.u.lang))
}

// lookupRelease lets go of a model this loaded, unless the chat or the mail is using models.
func (a *App) lookupRelease() {
	s := &a.look
	if s.loaded == "" || s.cancel != nil {
		return
	}
	if slices.ContainsFunc(a.docs, func(d *doc) bool { return d.aiTab }) || a.mail.organised || a.mail.drafting {
		return
	}
	a.ai.rt.Unload(s.loaded)
	s.loaded = ""
}

// lookupIdleCheck lets the model go once no word has been looked up for lookupIdle.
func (a *App) lookupIdleCheck() {
	if time.Since(a.look.used) >= lookupIdle {
		a.lookupRelease()
	}
}

// lookupClose ends translating on the screen with the app.
func (a *App) lookupClose() {
	s := &a.look
	if s.idle != nil {
		s.idle.Stop()
	}
	if s.watch != nil {
		s.watch.close()
		s.watch = nil
	}
	a.lookupCancel()
	a.lookupHide()
	if s.adapter != nil {
		s.adapter.Close()
		s.adapter = nil
	}
	s.say.close()
	s.store.close()
}

// The watch on the pointer and the keys, which runs on a goroutine of its own and posts what it finds to do.

type lookupActKind int

const (
	lookupNone  lookupActKind = iota
	lookupAsk                 // look up the word at the point
	lookupLeave               // the pointer left the word shown, or Esc was pressed: take its answer away
)

type lookupAct struct {
	kind lookupActKind
	at   image.Point
}

// lookupTrigger decides when to look a word up, from the pointer and the keys seen at each look.
type lookupTrigger struct {
	at    image.Point // where the pointer rests
	since time.Time   // since when
	asked bool        // the word where it rests was asked for, or is not wanted
	box   image.Rectangle
}

// step is one look: the time, where the pointer is, the keys, whether looking up is on, the key held for it and how
// long the pointer rests on a word before it is looked up.
func (t *lookupTrigger) step(now time.Time, pt image.Point, k screentext.Keys, on bool, hold screentext.Mods, rest time.Duration) lookupAct {
	if d := pt.Sub(t.at); d.X > 3 || d.X < -3 || d.Y > 3 || d.Y < -3 {
		t.at, t.since, t.asked = pt, now, false
	}
	if !t.box.Empty() && (!pt.In(t.box.Inset(-lookupSlack)) || k.Escape) {
		t.box = image.Rectangle{}
		t.asked = t.asked || k.Escape // Esc puts the word away until the pointer moves on
		return lookupAct{kind: lookupLeave}
	}
	if k.Escape {
		t.asked = true
	}
	armed := on && !k.Others && !k.Buttons || hold != 0 && k.Only(hold)
	if !armed {
		if k.Others || k.Buttons {
			t.since = now // typing or clicking is not resting on a word
		}
		return lookupAct{}
	}
	if t.asked || now.Sub(t.since) < rest || pt.In(t.box) {
		return lookupAct{}
	}
	t.asked = true
	return lookupAct{kind: lookupAsk, at: pt}
}

// lookupWatch looks at the pointer and the keys every lookupPoll.
type lookupWatch struct {
	mu   sync.Mutex
	on   bool
	hold screentext.Mods
	rest time.Duration
	box  image.Rectangle // the word whose answer is shown, or being worked out
	stop chan struct{}
	done chan struct{}
}

func startLookupWatch(ad screentext.Adapter, act func(lookupAct)) *lookupWatch {
	w := &lookupWatch{stop: make(chan struct{}), done: make(chan struct{})}
	go w.run(ad, act, time.Now)
	return w
}

func (w *lookupWatch) set(on bool, hold screentext.Mods, rest time.Duration) {
	w.mu.Lock()
	w.on, w.hold, w.rest = on, hold, rest
	w.mu.Unlock()
}

// shown says which word's answer is shown, so that the pointer leaving it takes it away.
func (w *lookupWatch) shown(box image.Rectangle) {
	w.mu.Lock()
	w.box = box
	w.mu.Unlock()
}

func (w *lookupWatch) close() {
	close(w.stop)
	<-w.done
}

func (w *lookupWatch) run(ad screentext.Adapter, act func(lookupAct), now func() time.Time) {
	defer close(w.done)
	tick := time.NewTicker(lookupPoll)
	defer tick.Stop()
	t := &lookupTrigger{since: now()}
	for {
		select {
		case <-w.stop:
			return
		case <-tick.C:
		}
		w.mu.Lock()
		on, hold, rest, box := w.on, w.hold, w.rest, w.box
		w.mu.Unlock()
		t.box = box
		a := t.step(now(), ad.Pointer(), ad.Keys(), on, hold, rest)
		if a.kind == lookupLeave {
			w.mu.Lock()
			if w.box == box {
				w.box = image.Rectangle{}
			}
			w.mu.Unlock()
		}
		if a.kind != lookupNone {
			act(a)
		}
	}
}

// lookupStore is the store of answers and sounds, opened when first needed. A store that cannot be opened keeps
// nothing, which costs time but nothing else, and says why once in the log.
type lookupStore struct {
	mu     sync.Mutex
	store  *translate.Store
	tried  bool
	failed error
}

// lookupStore is the store, opened if it is not yet.
func (a *App) lookupStore() *lookupStore {
	ls := &a.look.store
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if !ls.tried {
		ls.tried = true
		ls.store, ls.failed = translate.OpenStore(filepath.Join(a.cacheDir, "lookup", "lookup.db"), lookupKept)
		if ls.failed != nil {
			a.logError("lookup", "the store of words looked up could not be opened", ls.failed)
		}
	}
	return ls
}

func (ls *lookupStore) get() *translate.Store {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	return ls.store
}

func (ls *lookupStore) answer(r translate.Request) (string, bool) {
	if st := ls.get(); st != nil {
		return st.Answer(r)
	}
	return "", false
}

func (ls *lookupStore) recent(r translate.Request) (string, bool) {
	if st := ls.get(); st != nil {
		return st.Recent(r)
	}
	return "", false
}

func (ls *lookupStore) putAnswer(r translate.Request, model, answer string) {
	if st := ls.get(); st != nil {
		st.PutAnswer(r, model, answer)
	}
}

func (ls *lookupStore) sound(key string) ([]byte, bool) {
	if st := ls.get(); st != nil {
		return st.Sound(key)
	}
	return nil, false
}

func (ls *lookupStore) putSound(key string, sound []byte) {
	if st := ls.get(); st != nil {
		st.PutSound(key, sound)
	}
}

// size is how much the store holds; zero when it is not open.
func (ls *lookupStore) size() translate.StoreSize {
	if st := ls.get(); st != nil {
		return st.Size()
	}
	return translate.StoreSize{}
}

// clear forgets every answer and sound kept.
func (ls *lookupStore) clear() error {
	if st := ls.get(); st != nil {
		return st.Clear()
	}
	return nil
}

// close closes the store with the app.
func (ls *lookupStore) close() {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.store != nil {
		ls.store.Close()
		ls.store = nil
	}
}
