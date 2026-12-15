package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/btelolabs/btelo-forge/internal/ai"
	"github.com/btelolabs/btelo-forge/internal/gfx"
	"github.com/btelolabs/btelo-forge/internal/sayaloud"
	"github.com/btelolabs/btelo-forge/internal/screentext"
	"github.com/btelolabs/btelo-forge/internal/translate"
)

const icTranslate = "" // translate

// openLookupTab shows the tab of translating on the screen, of which there is one at most.
func (a *App) openLookupTab() {
	for i, d := range a.docs {
		if d.lookupTab {
			a.switchTab(i)
			return
		}
	}
	if a.occupied() {
		a.newTab()
	}
	a.lookupTab = true
	a.requestFrame()
}

// lookupSamples are lines to try pointing at, in the tab itself.
var lookupSamples = []string{
	"The serendipitous discovery of penicillin transformed modern medicine.",
	"Her argument was cogent, yet the committee remained skeptical.",
	"Die Entdeckung war ein Meilenstein der Wissenschaft.",
	"这项发现具有里程碑式的意义，彻底改变了人们的认知。",
}

// lookupSizeKept is how long the size of the store shown in the tab is trusted.
const lookupSizeKept = 2 * time.Second

// lookupArmed is how long the button that clears the store waits for its second click.
const lookupArmed = 4 * time.Second

// drawLookupTab is the tool's tab, laid out as the live stream's: what it does and the words looked up on the
// left, every choice of how on the right.
func (a *App) drawLookupTab(r gfx.Rect) {
	u := &a.u
	u.c.Fill(r, colPanel)
	side := u.liveSideWidth(r.W)
	stage := rectAt(r.X, r.Y, r.W-side, r.H)
	panelR := rectAt(stage.Right(), r.Y, side, r.H)
	a.drawLookupStage(stage)
	u.c.Fill(panelR, colBackground)
	u.c.Fill(rectAt(panelR.X, panelR.Y, max(1, u.px(1)), panelR.H), colBorder)
	in := panelR.Inset(u.px(liveSidePad))
	s := &a.look
	a.scrolledBy("lookup/side", rectAt(in.X, in.Y, in.W+u.px(8), in.H), &s.side, &s.sideH, a.lookupSide)
	if h := a.hotkeys.capturing; h == hotkeyLookup || h == hotkeyLookupSpeak {
		a.captureHotkey()
	}
}

// lookupStatus is what the tab's badge says, and its colours.
func (a *App) lookupStatus() (string, bool) {
	l := a.settings.Lookup
	switch {
	case l.On:
		return a.u.t("On"), true
	case l.Hold != "":
		return a.u.tf("While %s is held", lookupHoldName(&a.u, l.Hold)), true
	}
	return a.u.t("Off"), false
}

// lookupHoldName is a key that may be held, as the tab names it.
func lookupHoldName(u *ctx, key string) string {
	for _, h := range lookupHolds {
		if h.key == key {
			if key == "" {
				return u.t("None")
			}
			return h.name
		}
	}
	return key
}

// drawLookupStage is the left of the tab: the switch and its state, lines to try it on beside a preview of the
// panel, and the words looked up.
func (a *App) drawLookupStage(r gfx.Rect) {
	u := &a.u
	s := &a.look
	l := &a.settings.Lookup
	in := r.Inset(u.px(24))

	// The state, and the switch.
	title := rectAt(in.X, in.Y, in.W, u.px(32))
	u.label(u.bold(18), rectAt(title.X, title.Y, in.W/2, title.H), u.t("Translate on screen"), colText, 0)
	turn := u.t("Turn on")
	kind := primary
	if l.On {
		turn, kind = u.t("Turn off"), plain
	}
	bw := u.buttonWidth("", turn) + u.px(12)
	if u.button("lookup/turn", rectAt(in.Right()-bw, title.Y, bw, title.H), "", turn, kind, true) {
		l.On = !l.On
		a.saveSettings()
		a.lookupApply()
	}
	badgeText, active := a.lookupStatus()
	bf := u.bold(11)
	badgeW := bf.Measure(badgeText) + u.px(20)
	badge := rectAt(in.Right()-bw-u.px(10)-badgeW, title.Y+u.px(5), badgeW, u.px(22))
	bg, fg := colSurfaceHi, colText
	if active {
		bg, fg = colAccent, colWhite
	}
	u.c.Fill(badge, bg)
	u.label(bf, badge, badgeText, fg, 0.5)
	y := title.Bottom() + u.px(10)
	y = a.paragraph(in.X, y, in.W, u.t("Point at a word in any program, a web page, a PDF, a picture or a video, and what it means in its line appears beside it. A model of this computer explains it, so nothing leaves the computer unless you choose a service's model."), 12.5, colDim) + u.px(8)
	if s.adapter != nil && !s.adapter.Supported() {
		y = a.paragraph(in.X, y, in.W, u.t("Translating on the screen works on Windows for now"), 12.5, colDangerText) + u.px(8)
	}
	if s.failed != "" {
		y = a.paragraph(in.X, y, in.W, u.tf("The screen could not be read: %s", s.failed), 12, colDangerText) + u.px(8)
	}
	y += u.px(8)

	// Lines to try it on, and the panel as it looks with the choices made.
	preview := a.lookupPreview()
	pw, ph := float32(0), float32(0)
	_, pw, ph = a.lookupBlocks(u, preview)
	wide := in.W-pw-u.px(24) >= u.px(320)
	tryW := in.W
	if wide {
		tryW = in.W - pw - u.px(24)
	}
	u.label(u.bold(13), rectAt(in.X, y, tryW, u.px(20)), u.t("Try it on these lines"), colText, 0)
	if wide {
		u.label(u.bold(13), rectAt(in.Right()-pw, y, pw, u.px(20)), u.t("The panel"), colText, 0)
	}
	y += u.px(28)
	lineH := u.px(30)
	box := rectAt(in.X, y, tryW, u.px(18)+lineH*float32(len(lookupSamples)))
	u.c.Fill(box, colSurface)
	u.c.Outline(box, max(1, u.px(1)), colBorder)
	ty := y + u.px(12)
	f := u.face(15)
	for _, line := range lookupSamples {
		u.c.Text(f, in.X+u.px(14), ty, f.Ellipsize(line, tryW-u.px(28)), colText)
		ty += lineH
	}
	if wide {
		a.drawLookupPanel(u, rectAt(in.Right()-pw, y, pw, ph), preview)
		y = max(box.Bottom(), y+ph) + u.px(22)
	} else {
		y = box.Bottom() + u.px(16)
		u.label(u.bold(13), rectAt(in.X, y, in.W, u.px(20)), u.t("The panel"), colText, 0)
		y += u.px(28)
		a.drawLookupPanel(u, rectAt(in.X, y, pw, ph), preview)
		y += ph + u.px(22)
	}

	// The words looked up, newest first.
	head := rectAt(in.X, y, in.W, u.px(28))
	u.label(u.bold(13), rectAt(head.X, head.Y, head.W/2, head.H), u.tf("Looked up (%d)", len(s.history)), colText, 0)
	if len(s.history) > 0 {
		clear := u.t("Clear the list")
		cw := u.buttonWidth("", clear)
		if u.button("lookup/history/clear", rectAt(head.Right()-cw, head.Y, cw, head.H), "", clear, ghost, true) {
			a.lookupForget(-1)
		}
	}
	y += u.px(36)
	list := rectAt(in.X, y, in.W, in.Bottom()-y)
	if list.H < u.px(40) {
		return
	}
	if len(s.history) == 0 {
		a.paragraph(list.X, list.Y, list.W, u.t("The words you look up are listed here, with what they meant where you saw them."), 12.5, colFaint)
		return
	}
	a.scrolledBy("lookup/history", list, &s.scroll, &s.content, a.lookupHistoryRows)
}

// lookupRowH is the height of a word in the list.
const lookupRowH = 62

// lookupHistoryRows draws the words looked up within r and returns the bottom of them.
func (a *App) lookupHistoryRows(r gfx.Rect) float32 {
	u := &a.u
	s := &a.look
	y := r.Y
	top := r.Y + s.scroll // r reaches up by what is scrolled out of sight
	rowH := u.px(lookupRowH)
	for i := 0; i < len(s.history); i++ {
		row := rectAt(r.X, y, r.W-u.px(8), rowH)
		y += rowH
		if row.Bottom() < top || row.Y > r.Bottom() {
			continue // drawn, and clickable, only where it shows
		}
		rec := s.history[i]
		if i%2 == 0 {
			u.c.Fill(row, colSurface)
		}
		id := fmt.Sprintf("lookup/history/%d", i)
		bx := row.Right() - u.px(36)
		if u.iconButton(id+"/forget", rectAt(bx, row.Y+u.px(17), u.px(28), u.px(28)), icDelete, u.t("Take it off the list"), false, true) {
			a.lookupForget(i)
			i--
			continue
		}
		bx -= u.px(32)
		head := rec.Entry.Word
		if head == "" {
			head = rec.Word
		}
		if u.iconButton(id+"/copy", rectAt(bx, row.Y+u.px(17), u.px(28), u.px(28)), icCopy, u.t("Copy"), false, true) {
			u.setClipText(head + "\n" + rec.Entry.Here)
		}
		bx -= u.px(32)
		if u.iconButton(id+"/say", rectAt(bx, row.Y+u.px(17), u.px(28), u.px(28)), icVolume, u.t("Say it aloud"), false, true) {
			a.lookupSayWord(rec.Word)
		}
		textW := bx - row.X - u.px(18)
		u.label(u.bold(13), rectAt(row.X+u.px(10), row.Y+u.px(5), textW, u.px(18)), head, colText, 0)
		meaning := rec.Entry.Here
		if rec.Entry.Also != "" {
			meaning += " · " + rec.Entry.Also
		}
		u.label(u.face(12.5), rectAt(row.X+u.px(10), row.Y+u.px(24), textW, u.px(18)), meaning, colDim, 0)
		u.label(u.face(11.5), rectAt(row.X+u.px(10), row.Y+u.px(42), textW, u.px(16)), rec.Line, colFaint, 0)
	}
	return y
}

// lookupPreview is what the panel shows in the tab: the last word looked up, or an example in the language
// answers are given in.
func (a *App) lookupPreview() *lookupShown {
	if h := a.look.history; len(h) > 0 {
		return &lookupShown{word: lookupWord(h[0].Word), entry: h[0].Entry}
	}
	e := translate.Entry{Word: "serendipitous /ˌserənˈdɪpɪtəs/ adj.", Here: "found by happy chance", Also: "fortunate; lucky"}
	if a.lookupInto().Code == "zh-Hans" {
		e.Here, e.Also = "意外发现的", "侥幸的；机缘巧合的"
	}
	return &lookupShown{word: lookupWord("serendipitous"), entry: e}
}

// lookupSide is the right of the tab: every choice of how words are looked up, explained and said. It returns the
// bottom of them.
func (a *App) lookupSide(in gfx.Rect) float32 {
	u := &a.u
	l := &a.settings.Lookup
	x, w := in.X, in.W-u.px(8)
	y := in.Y
	changed := func() {
		a.saveSettings()
		a.lookupApply()
	}
	label := func(text string) {
		u.label(u.face(12.5), rectAt(x, y, w, u.px(20)), text, colDim, 0)
		y += u.px(24)
	}

	// How words are looked up.
	u.heading(rectAt(x, y, w, u.px(20)), u.t("Looking up"))
	y += u.px(28)
	on, h := u.checkboxWrapped("lookup/on", x, y, w, u.t("Translate the word under the pointer"), l.On)
	if on != l.On {
		l.On = on
		changed()
	}
	y += h + u.px(8)
	keyW := min(u.px(200), w-u.px(230))
	y = a.hotkeyRow("lookup/hotkey", hotkeyLookup, u.t("Turns it on and off"), x, y, w-keyW-u.px(108), keyW, w)
	label(u.t("Or look up while a key is held on its own:"))
	names := make([]string, len(lookupHolds))
	held := 0
	for i, hk := range lookupHolds {
		names[i] = lookupHoldName(u, hk.key)
		if hk.key == l.Hold {
			held = i
		}
	}
	if pick := u.chips("lookup/hold", rectAt(x, y, w, u.px(28)), names, held, true); pick != held {
		l.Hold = lookupHolds[pick].key
		changed()
	}
	y += u.px(38)
	label(u.t("Rest on a word this long before it is looked up:"))
	rests := make([]string, len(lookupRests))
	at := slices.Index(lookupRests, int(l.rest()/time.Millisecond))
	for i, ms := range lookupRests {
		rests[i] = u.tf("%s s", strconv.FormatFloat(float64(ms)/1000, 'f', -1, 64))
	}
	if pick := u.chips("lookup/rest", rectAt(x, y, w, u.px(28)), rests, at, true); pick != at && pick >= 0 {
		l.Rest = lookupRests[pick]
		changed()
	}
	y += u.px(48)

	// Which words, and into what.
	u.heading(rectAt(x, y, w, u.px(20)), u.t("Languages"))
	y += u.px(28)
	label(u.t("Look up words of these languages:"))
	options := []string{u.t("Every language")}
	chosen := []bool{len(l.From) == 0}
	for _, lang := range translate.Languages {
		options = append(options, lang.Native)
		chosen = append(chosen, slices.Contains(l.From, lang.Code))
	}
	clicked, th := u.flowToggles("lookup/from", rectAt(x, y, w, u.px(28)), options, chosen)
	switch {
	case clicked == 0:
		l.From = nil
		changed()
	case clicked > 0:
		code := translate.Languages[clicked-1].Code
		if i := slices.Index(l.From, code); i >= 0 {
			l.From = slices.Delete(l.From, i, i+1)
		} else {
			l.From = append(l.From, code)
		}
		changed()
	}
	y += th + u.px(6)
	y = a.paragraph(x, y, w, u.t("Words in other scripts are left alone. Of the languages written in Latin letters, such as English and German, the model is told which one a word is in when only one of them is chosen."), 11.5, colFaint) + u.px(12)
	label(u.t("Translate into"))
	into := a.lookupInto()
	langs := make([]string, len(translate.Languages))
	at = 0
	for i, lang := range translate.Languages {
		langs[i] = lang.Native
		if lang.Code == into.Code {
			at = i
		}
	}
	a.dropdown("lookup/into", rectAt(x, y, min(w, u.px(240)), u.px(30)), langs, at, nil, func(i int) {
		l.Into = translate.Languages[i].Code
		a.saveSettings()
	})
	y += u.px(36)
	if into.OwnScript() {
		// translate.Fallback is English (TestLanguages).
		y = a.paragraph(x, y, w, u.t("A word already in this language is explained in English."), 11.5, colFaint)
	}
	y += u.px(18)

	// What explains them.
	u.heading(rectAt(x, y, w, u.px(20)), u.t("Model"))
	y += u.px(28)
	current, ok := a.lookupModel()
	sentTo := func(service string) string { return u.tf("Each word looked up is sent to %s", service) }
	y = a.drawModelPicker("lookup/model", x, y, w, a.lookupModels(), current, ok, sentTo, func(ch ai.Choice) {
		l.Model = ch.ID
		a.saveSettings()
	})
	y += u.px(4)
	reuse, h := u.checkboxWrapped("lookup/reuse", x, y, w, u.t("Show a word looked up in another line as it was explained there, without asking again"), l.Reuse)
	if reuse != l.Reuse {
		l.Reuse = reuse
		a.saveSettings()
	}
	y += h + u.px(22)

	// How the answer shows.
	u.heading(rectAt(x, y, w, u.px(20)), u.t("Panel"))
	y += u.px(28)
	label(u.t("Size of its text"))
	sizes := make([]string, len(lookupSizes))
	at = 1
	for i, sz := range lookupSizes {
		sizes[i] = u.t(lookupSizeNames[i])
		if sz.key == l.Size {
			at = i
		}
	}
	if pick := u.chips("lookup/size", rectAt(x, y, min(w, u.px(300)), u.px(28)), sizes, at, true); pick != at {
		l.Size = lookupSizes[pick].key
		a.saveSettings()
		a.look.dirtyShown()
	}
	y += u.px(38)
	brief, h := u.checkboxWrapped("lookup/brief", x, y, w, u.t("Only what it means in its line, without its other meanings"), l.Brief)
	if brief != l.Brief {
		l.Brief = brief
		a.saveSettings()
		a.look.dirtyShown()
	}
	y += h + u.px(22)

	y = a.lookupSideVoice(x, y, w)

	// What is kept.
	u.heading(rectAt(x, y, w, u.px(20)), u.t("Kept on this computer"))
	y += u.px(28)
	s := &a.look
	if time.Since(s.sizeAt) > lookupSizeKept {
		s.size, s.sizeAt = a.lookupStore().size(), time.Now()
	}
	y = a.paragraph(x, y, w, u.tf("%s answers and %s words said, %s. Each keeps up to %s; past that, the one used longest ago goes.",
		groupDigits(s.size.Answers), groupDigits(s.size.Sounds), sizeText(s.size.Bytes), groupDigits(lookupKept)), 12, colDim) + u.px(8)
	clear := u.t("Clear what is kept")
	if time.Since(s.armed) < lookupArmed {
		clear = u.t("Click again to clear it")
	}
	cw := u.buttonWidth("", clear) + u.px(12)
	if u.button("lookup/store/clear", rectAt(x, y, cw, u.px(30)), "", clear, plain, s.size.Answers+s.size.Sounds > 0) {
		if time.Since(s.armed) < lookupArmed {
			s.armed = time.Time{}
			if err := a.lookupStore().clear(); err != nil {
				a.toast(a.describe(err), true)
			}
			s.sizeAt = time.Time{}
		} else {
			s.armed = time.Now()
			time.AfterFunc(lookupArmed, a.requestFrame)
		}
	}
	y += u.px(44)
	return y
}

// lookupSideVoice is the choices of saying words aloud, at x, y and w wide; it returns the y under them.
func (a *App) lookupSideVoice(x, y, w float32) float32 {
	u := &a.u
	l := &a.settings.Lookup
	u.heading(rectAt(x, y, w, u.px(20)), u.t("Pronunciation"))
	y += u.px(28)
	if !a.lookupCanSay() {
		return a.paragraph(x, y, w, u.t("This computer has no voice to say words with."), 12, colDim) + u.px(22)
	}
	speak, h := u.checkboxWrapped("lookup/speak", x, y, w, u.t("Say each word aloud as it is looked up"), l.Speak)
	if speak != l.Speak {
		l.Speak = speak
		a.saveSettings()
	}
	y += h + u.px(10)
	u.label(u.face(12.5), rectAt(x, y, w, u.px(20)), u.t("Voice it is said in"), colDim, 0)
	y += u.px(24)
	voices := a.lookupVoices()
	names := []string{u.t("One of the word's language")}
	at := 0
	for i, v := range voices {
		names = append(names, v.Name+" · "+v.Lang)
		if v.ID == l.Voice {
			at = i + 1
		}
	}
	a.dropdown("lookup/voice", rectAt(x, y, min(w, u.px(300)), u.px(30)), names, at, nil, func(i int) {
		l.Voice = ""
		if i > 0 {
			l.Voice = voices[i-1].ID
		}
		a.saveSettings()
	})
	y += u.px(40)
	speed := l.Rate
	if speed <= 0 {
		speed = 1
	}
	u.label(u.face(12.5), rectAt(x, y, w, u.px(20)), u.tf("Speed: %s×", strconv.FormatFloat(speed, 'f', 1, 64)), colDim, 0)
	y += u.px(22)
	if changed, done := u.slider("lookup/rate", rectAt(x, y, min(w, u.px(300)), u.px(24)), &speed, sayaloud.MinSpeed, sayaloud.MaxSpeed, true); changed || done {
		l.Rate = float64(int(speed*10+0.5)) / 10
		if done {
			a.saveSettings()
		}
	}
	y += u.px(34)
	try := u.t("Listen")
	tw := u.buttonWidth(icVolume, try) + u.px(12)
	if u.button("lookup/listen", rectAt(x, y, tw, u.px(30)), icVolume, try, plain, true) {
		a.lookupListen(voices)
	}
	y += u.px(42)
	keyW := min(u.px(200), w-u.px(230))
	y = a.hotkeyRow("lookup/sayhotkey", hotkeyLookupSpeak, u.t("Says the word again"), x, y, w-keyW-u.px(108), keyW, w)
	return y + u.px(18)
}

// lookupListenWords are what the Listen button says, by the voice's language.
var lookupListenWords = map[string]string{"zh": "发音", "ja": "発音", "ko": "발음", "de": "Aussprache", "fr": "prononciation", "es": "pronunciación"}

// lookupListen says a word in the voice chosen, or in an English one, for the person to hear it.
func (a *App) lookupListen(voices []sayaloud.Voice) {
	l := a.settings.Lookup
	lang := "en"
	if v, ok := sayaloud.Find(voices, l.Voice); ok {
		lang = v.Lang
	}
	word, ok := lookupListenWords[sayaloud.Primary(lang)]
	if !ok {
		word = "pronunciation"
	}
	a.lookupSayIn(word, l.Voice, lang, l.Rate)
}

// lookupWord is a word on its own, for the panel's preview.
func lookupWord(text string) screentext.Word { return screentext.Word{Text: strings.TrimSpace(text)} }

// groupDigits writes n with its thousands apart: 100,000.
func groupDigits(n int) string {
	digits := strconv.Itoa(n)
	if n < 0 {
		return "-" + groupDigits(-n)
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}
