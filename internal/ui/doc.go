package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/btelolabs/btelo-forge/internal/project"
)

type selKind int

const (
	selNone selKind = iota
	selClip
	selMusic
	selOverlay
	selTrack
)

// group is a kind of track.
type group int

const (
	groupVideo group = iota
	groupOverlay
	groupMusic
)

// selection is what the user picked: an item by id, or a whole track by group and index.
type selection struct {
	kind  selKind
	id    int
	group group
	track int
}

// doc is one tab: an edit with its own history, playhead, selection and view. An empty tab has no project.
type doc struct {
	p           *project.Project
	hist        project.History
	dragBefore  *project.Project
	bodyBefore  *project.Project
	dirty       bool
	savedAt     time.Time
	playhead    float64
	sel         selection
	picked      map[int]bool // items selected besides sel
	marquee     *marquee
	view        timelineView
	shown       shownFrame
	times       timeFields
	opening     string
	file        string     // the edit file it was saved to or opened from, if any
	art         *artDoc    // a canvas tab instead of an edit
	files       *filesDoc  // a file manager tab instead of an edit
	board       *mindDoc   // a mind map tab instead of an edit
	office      *officeDoc // a Word, Excel, PowerPoint or PDF tab instead of an edit
	liveTab     bool       // the live stream's tab instead of an edit; there is one at most
	keyboardTab bool       // the keyboard tool's tab instead of an edit; there is one at most
	aiTab       bool       // the chat with AI models instead of an edit; there is one at most
	mailTab     bool       // the mail of the mailboxes bound; there is one at most
	lookupTab   bool       // translating words on the screen; there is one at most
	model       *modelDoc  // a 3D tab instead of an edit
	movie       *movieDoc  // a video played as it is, in the player, instead of an edit
	// editing makes a tab with no edit yet the video editor, waiting for videos to be added or dropped.
	editing bool
	queued  []queuedVideo // videos to open in this tab once the one opening is in

	pinned    bool      // kept at the left of the strip, and opened again with the app
	restoring *savedTab // what a pinned tab is opening again as the app starts, until it is in
	tabShift  float32   // how far the tab still is from its place on the strip, sliding there
}

func (d *doc) title(a *App) string {
	switch {
	case d.art != nil:
		return a.artTitle(d.art)
	case d.files != nil:
		return d.files.title(&a.u)
	case d.board != nil:
		return d.board.title()
	case d.office != nil:
		return d.office.title()
	case d.liveTab:
		return a.u.t("Live stream")
	case d.keyboardTab:
		return a.u.t("Keyboard")
	case d.model != nil:
		return d.model.title(a)
	case d.aiTab:
		return a.u.t("Local models")
	case d.mailTab:
		return a.u.t("Mail")
	case d.lookupTab:
		return a.u.t("Translate on screen")
	case d.movie != nil:
		return filepath.Base(d.movie.path)
	case d.p != nil && d.file != "":
		return strings.TrimSuffix(filepath.Base(d.file), project.EditExt)
	case d.p != nil:
		return filepath.Base(d.p.Sources[0].Path)
	case d.opening != "":
		return filepath.Base(d.opening)
	case d.editing:
		return a.u.t("Edit a video")
	}
	return a.u.t("New tab")
}

// glyph is the symbol on the tab: its kind of work's symbol from the new tab's cards, or a plus while it is still
// a new tab.
func (d *doc) glyph() string {
	switch {
	case d.restoring != nil:
		return d.restoring.glyph()
	case d.art != nil:
		return icBrush
	case d.files != nil:
		return icFmFiles
	case d.board != nil:
		return icMind
	case d.office != nil:
		return d.office.format.glyph
	case d.liveTab:
		return icLive
	case d.keyboardTab:
		return icKeyboard
	case d.model != nil:
		return icModel
	case d.aiTab:
		return icAI
	case d.mailTab:
		return icMail
	case d.lookupTab:
		return icTranslate
	case d.movie != nil:
		return icPlay
	case d.p != nil || d.opening != "" || d.editing:
		return icVideo
	}
	return icAdd
}

// save writes the edit when it has unsaved changes.
func (d *doc) save(dir string) error {
	if d.p == nil || !d.dirty {
		return nil
	}
	d.dirty, d.savedAt = false, time.Now()
	return project.Save(project.SavePath(dir, d.p.Sources[0].Path), d.p)
}

// newTab opens an empty tab and switches to it.
func (a *App) newTab() {
	a.docs = append(a.docs, &doc{})
	a.switchTab(len(a.docs) - 1)
}

func (a *App) switchTab(i int) {
	if a.doc == a.docs[i] {
		return
	}
	a.player.Stop()
	a.leaveMovie(a.doc)
	a.leaveFiles(a.doc, false)
	a.u.focus = ""
	a.doc = a.docs[i]
	a.requestFrame()
}

// closeTab saves and closes tab i; the last tab is replaced by an empty one.
func (a *App) closeTab(i int) {
	d := a.docs[i]
	if err := d.save(a.saveDir); err != nil {
		a.toast(a.u.tf("The edit could not be saved: %v", err), true)
	}
	if d.art != nil {
		if d.art.stroke != nil {
			d.art.stroke.End()
		}
		if err := a.saveArt(d.art, true); err != nil {
			a.toast(a.u.tf("The canvas could not be saved: %s", a.describe(err)), true)
		}
	}
	if d.board != nil {
		a.closeMind(d.board)
	}
	if d.office != nil {
		a.closeOffice(d.office)
	}
	a.keepModel(d.model)
	if d.aiTab {
		a.aiClosed()
	}
	if d.mailTab {
		a.mailClosed()
	}
	a.closeMovie(d)
	if a.doc == d {
		a.player.Stop()
	}
	a.leaveFiles(d, true)
	a.docs = slices.Delete(a.docs, i, i+1)
	a.stopModelCard()
	if len(a.docs) == 0 {
		a.doc = nil
		a.newTab()
		return
	}
	if a.doc == d {
		a.doc = nil
		a.switchTab(min(i, len(a.docs)-1))
	}
}

// change applies an edit and records it for undo when it changed anything.
func (a *App) change(edit func()) {
	before := a.p.Clone()
	edit()
	a.committed(before)
}

// committed records before as an undo step when the project differs from it.
func (a *App) committed(before *project.Project) {
	if before == nil || a.p == nil || project.Equal(before, a.p) {
		return
	}
	a.hist.Commit(before)
	a.edited()
}

// edited reacts to any project change: clamps the view, saves later and refreshes what is shown or heard.
func (a *App) edited() {
	a.dirty = true
	a.playhead = min(a.playhead, a.p.Duration())
	if !a.selectionExists() {
		a.sel = selection{}
	}
	a.pruneSelection()
	if a.player.Playing() {
		a.play(a.playhead)
	}
	a.requestFrame()
}

func (a *App) selectionExists() bool {
	switch a.sel.kind {
	case selClip:
		_, _, ok := a.p.FindClip(a.sel.id)
		return ok
	case selMusic:
		_, _, ok := a.p.FindMusic(a.sel.id)
		return ok
	case selOverlay:
		_, _, ok := a.p.FindOverlay(a.sel.id)
		return ok
	case selTrack:
		return a.sel.track < a.trackCount(a.sel.group)
	}
	return true
}

func (a *App) trackCount(g group) int {
	switch g {
	case groupVideo:
		return len(a.p.Video)
	case groupOverlay:
		return len(a.p.Overlays)
	}
	return len(a.p.Music)
}

func (a *App) undo() {
	if a.p == nil {
		return
	}
	if prev := a.hist.Undo(a.p); prev != nil {
		a.p = prev
		a.edited()
	}
}

func (a *App) redo() {
	if a.p == nil {
		return
	}
	if next := a.hist.Redo(a.p); next != nil {
		a.p = next
		a.edited()
	}
}

// videoSaveInterval is the least time between two saves of a video's edit while it keeps changing.
const videoSaveInterval = 3 * time.Second

func (a *App) autosave() {
	for _, d := range a.docs {
		if d.p == nil || !d.dirty || time.Since(d.savedAt) < videoSaveInterval {
			continue
		}
		if err := d.save(a.saveDir); err != nil {
			a.toast(a.u.tf("The edit could not be saved: %v", err), true)
		}
	}
}
