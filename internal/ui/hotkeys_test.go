package ui

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btelolabs/btelo-forge/internal/screentext"
)

func TestHotkeyNames(t *testing.T) {
	for _, c := range []struct {
		key  Hotkey
		want string
	}{
		{Hotkey{Ctrl: true, Shift: true, Key: 0x78}, "Ctrl+Shift+F9"},
		{Hotkey{Cmd: true, Shift: true, Key: '3'}, "Cmd+Shift+3"},
		{Hotkey{Cmd: true, Ctrl: true, Alt: true, Shift: true, Key: 'A'}, "Cmd+Ctrl+Alt+Shift+A"},
		{Hotkey{Ctrl: true, Alt: true, Key: 'R'}, "Ctrl+Alt+R"},
		{Hotkey{Alt: true, Key: 0x61}, "Alt+Num1"},
		{Hotkey{Ctrl: true, Key: 0xc0}, "Ctrl+`"},
		{Hotkey{Key: 0x87}, "F24"},
		{Hotkey{}, ""},
	} {
		if got := c.key.String(); got != c.want {
			t.Errorf("%+v is %q, want %q", c.key, got, c.want)
		}
	}
	for _, c := range []struct {
		key    Hotkey
		usable bool
	}{
		{Hotkey{Key: 'A'}, false}, {Hotkey{Shift: true, Key: 'A'}, false}, {Hotkey{Ctrl: true, Key: 'A'}, true},
		{Hotkey{Cmd: true, Key: 'A'}, true}, {Hotkey{Cmd: true, Shift: true, Key: '3'}, true},
		{Hotkey{Alt: true, Key: '1'}, true}, {Hotkey{Key: 0x7b}, true}, {Hotkey{}, false},
	} {
		if c.key.usable() != c.usable {
			t.Errorf("%s usable %v, want %v", c.key, !c.usable, c.usable)
		}
	}
	// The defaults number the actions in order, differ from each other and stay usable; the screenshots saved as
	// files, pausing and saying a word looked up again have none, nor has translating on the screen where the
	// screen cannot be read.
	d := defaultHotkeys()
	lookup := screentext.NewAdapter().Supported()
	seen := map[Hotkey]bool{}
	for i, k := range d.list() {
		if i == hotkeyScreenshotFile || i == hotkeyScreenshotPath || i == hotkeyPause || i == hotkeyLookupSpeak ||
			(i == hotkeyLookup && !lookup) {
			if k.Key != 0 {
				t.Errorf("default %s for %q, want none", k, hotkeyNames[i])
			}
			continue
		}
		if !k.usable() || seen[*k] {
			t.Errorf("default %s", k)
		}
		seen[*k] = true
	}
	if d.Window.String() != defaultModPrefix+"+Shift+1" || d.Draw.String() != defaultModPrefix+"+Shift+2" ||
		d.Screenshot.String() != defaultModPrefix+"+Shift+3" || d.Record.String() != defaultModPrefix+"+Shift+4" {
		t.Errorf("defaults %+v", d)
	}
}

func TestHotkeysAreRegisteredAndChosenByPressing(t *testing.T) {
	x := newHarness(t)
	a, h := x.a, x.h
	if a.recorder() == nil {
		t.Skip("hotkeys are not offered here")
	}
	wantRecord := defaultHotkeys().Record
	if len(h.hotkeys) != hotkeyCount || h.hotkeys[hotkeyRecord] != wantRecord {
		t.Fatalf("registered at start: %v", h.hotkeys)
	}
	// The Hotkeys page opens on the system-wide hotkeys, its first tab.
	if got := a.keyDomainTabs(rectAt(0, 0, 800, 34)); got != domainRecording {
		t.Errorf("the Hotkeys page opens on domain %d", got)
	}
	a.settingsOpen, a.settingsPage, a.keysDomain = true, settingsHotkeysPage, domainRecording
	x.frame(Input{})
	x.shot("settings-hotkeys")
	a.hotkeys.capturing = hotkeyScreenshot
	a.applyHotkeys()
	if len(h.hotkeys) != 0 {
		t.Fatalf("hotkeys stay registered while one is chosen: %v", h.hotkeys)
	}
	x.frame(Input{})
	x.shot("settings-hotkeys-choosing")
	// Plain typing and the record hotkey are refused; the dialog stays open.
	x.frame(Input{Keys: []Key{{Code: 'P'}}})
	if a.hotkeys.capturing != hotkeyScreenshot || !strings.Contains(a.hotkeys.refused, "P") {
		t.Fatalf("a plain key was taken: capturing %d, refused %q", a.hotkeys.capturing, a.hotkeys.refused)
	}
	x.frame(Input{Keys: []Key{{Code: wantRecord.Key, Ctrl: wantRecord.Ctrl || wantRecord.Cmd, Cmd: wantRecord.Cmd, Control: wantRecord.Ctrl, Shift: wantRecord.Shift}}})
	if a.hotkeys.capturing != hotkeyScreenshot || !strings.Contains(a.hotkeys.refused, wantRecord.String()) {
		t.Fatalf("a hotkey of another action was taken: refused %q", a.hotkeys.refused)
	}
	// Physical Cmd vs Control distinction on macOS (when Cmd or Control is set alongside Ctrl).
	x.frame(Input{Keys: []Key{{Code: 'K', Ctrl: true, Cmd: true, Shift: true}}})
	if got := a.settings.Hotkeys.Screenshot; got != (Hotkey{Cmd: true, Shift: true, Key: 'K'}) {
		t.Errorf("Cmd+Shift+K captured as %+v", got)
	}
	a.hotkeys.capturing = hotkeyScreenshot
	a.applyHotkeys()
	x.frame(Input{Keys: []Key{{Code: 'K', Ctrl: true, Control: true, Shift: true}}})
	if got := a.settings.Hotkeys.Screenshot; got != (Hotkey{Ctrl: true, Shift: true, Key: 'K'}) {
		t.Errorf("Control+Shift+K captured as %+v", got)
	}
	// Legacy Ctrl-only Key (Windows / synthetic input where Cmd and Control are both false).
	a.hotkeys.capturing = hotkeyScreenshot
	a.applyHotkeys()
	x.frame(Input{Keys: []Key{{Code: 'P', Ctrl: true, Alt: true}}})
	if a.hotkeys.capturing != -1 || !a.settingsOpen {
		t.Fatalf("capturing %d, settings open %v", a.hotkeys.capturing, a.settingsOpen)
	}
	if got := a.settings.Hotkeys.Screenshot.String(); got != "Ctrl+Alt+P" {
		t.Errorf("screenshot hotkey %q", got)
	}
	if len(h.hotkeys) != hotkeyCount || h.hotkeys[hotkeyScreenshot].String() != "Ctrl+Alt+P" {
		t.Errorf("registered after choosing: %v", h.hotkeys)
	}
	// Esc while choosing cancels without closing Settings or changing anything.
	a.hotkeys.capturing = hotkeyPause
	a.applyHotkeys()
	x.frame(Input{Keys: []Key{{Code: keyEscape}}})
	if a.hotkeys.capturing != -1 || !a.settingsOpen || a.settings.Hotkeys.Pause != defaultHotkeys().Pause {
		t.Errorf("Esc: capturing %d, settings open %v, pause %s", a.hotkeys.capturing, a.settingsOpen, a.settings.Hotkeys.Pause)
	}
	// The choice is kept between runs, and reloading a saved Ctrl-only hotkey never bleeds platform Cmd defaults.
	data, err := os.ReadFile(a.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(data, &saved); err != nil || saved.Hotkeys.Screenshot.String() != "Ctrl+Alt+P" {
		t.Errorf("saved %+v, %v", saved.Hotkeys, err)
	}
	a.loadSettings()
	if got := a.settings.Hotkeys.Screenshot; got != (Hotkey{Ctrl: true, Alt: true, Key: 'P'}) {
		t.Errorf("reloaded hotkey %+v (want Ctrl+Alt+P without Cmd bleed)", got)
	}
}

func TestScreenshotByHotkey(t *testing.T) {
	x := recordingHarness(t)
	a, h := x.a, x.h
	x.open(x.fixture())
	a.settings.Record.HideWindow = true
	a.Tick(Input{Hotkeys: []int{hotkeyScreenshotFile}})
	if !a.rec.shooting || !h.excluded {
		t.Fatalf("shooting %v, window left out %v", a.rec.shooting, h.excluded)
	}
	x.pump(time.Minute, func() bool { return !a.rec.shooting })
	if h.excluded {
		t.Error("the window stays left out of captures")
	}
	shots, _ := filepath.Glob(filepath.Join(a.settings.ResourceDir, "Tools", "Screenshot *.png"))
	if len(shots) != 1 {
		t.Fatalf("screenshots %v; toasts %+v", shots, a.toasts)
	}
	f, err := os.Open(shots[0])
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.DecodeConfig(f)
	f.Close()
	d, _ := a.chosenDisplay()
	if err != nil || img.Width != d.Width || img.Height != d.Height {
		t.Errorf("screenshot %dx%d (%v), screen %dx%d", img.Width, img.Height, err, d.Width, d.Height)
	}
	last := a.toasts[len(a.toasts)-1]
	action := func(label string) func() {
		for _, act := range last.actions {
			if act.label == label {
				return act.run
			}
		}
		t.Fatalf("the toast has no %q: %+v", label, last)
		return nil
	}
	overlays := len(a.p.Overlays[0].Items)
	action("Add to the edit")()
	if len(a.p.Overlays[0].Items) != overlays+1 {
		t.Error("the screenshot was not added to the edit")
	}
	// Edit opens it on a canvas in a new tab, to draw on.
	action("Edit")()
	x.pump(10*time.Second, func() bool { return a.art != nil })
	if a.art.d.Frame.Dx() != d.Width || filepath.Ext(a.art.path) != ".btcanvas" {
		t.Errorf("canvas %d wide at %s", a.art.d.Frame.Dx(), a.art.path)
	}
}

func TestScreenshotOntoTheClipboard(t *testing.T) {
	x := recordingHarness(t)
	a, h := x.a, x.h
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMPDIR", tmp)
	a.Tick(Input{Hotkeys: []int{hotkeyScreenshot}})
	x.pump(time.Minute, func() bool { return !a.rec.shooting })
	d, _ := a.chosenDisplay()
	if h.clipImage == nil || h.clipImage.Bounds().Dx() != d.Width || h.clipImage.Bounds().Dy() != d.Height {
		t.Fatalf("clipboard picture %v; toasts %+v", h.clipImage, a.toasts)
	}
	// It is only on the clipboard: no file is saved, and the one ffmpeg wrote is gone.
	if shots, _ := filepath.Glob(filepath.Join(a.settings.ResourceDir, "Tools", "Screenshot *.png")); len(shots) != 0 {
		t.Errorf("saved %v", shots)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("left in the temporary folder: %v", left)
	}
}

func TestScreenshotWithItsPathCopied(t *testing.T) {
	x := recordingHarness(t)
	a, h := x.a, x.h
	a.Tick(Input{Hotkeys: []int{hotkeyScreenshotPath}})
	x.pump(time.Minute, func() bool { return !a.rec.shooting })
	shots, _ := filepath.Glob(filepath.Join(a.settings.ResourceDir, "Tools", "Screenshot *.png"))
	if len(shots) != 1 || h.clip != shots[0] {
		t.Fatalf("screenshots %v, clipboard %q; toasts %+v", shots, h.clip, a.toasts)
	}
	if h.clipImage != nil {
		t.Error("the picture went onto the clipboard instead of its path")
	}
}

func TestPauseHotkeyWhileRecording(t *testing.T) {
	x := recordingHarness(t)
	a := x.a
	a.settings.Record.Minimize, a.settings.Record.SystemAudio = false, false
	a.Tick(Input{Hotkeys: []int{hotkeyRecord}})
	x.pump(time.Minute, func() bool { return a.rec.rec != nil || !a.rec.starting })
	if a.rec.rec == nil {
		t.Fatalf("the record hotkey did not start a recording; toasts %+v", a.toasts)
	}
	time.Sleep(time.Second)
	a.Tick(Input{Hotkeys: []int{hotkeyPause}})
	x.pump(30*time.Second, func() bool { return !a.rec.busy })
	if !a.rec.rec.Status().Paused {
		t.Fatal("the pause hotkey did not pause")
	}
	a.Tick(Input{Hotkeys: []int{hotkeyPause}})
	x.pump(30*time.Second, func() bool { return !a.rec.busy })
	if a.rec.rec.Status().Paused {
		t.Fatal("the pause hotkey did not resume")
	}
	time.Sleep(time.Second)
	a.Tick(Input{Hotkeys: []int{hotkeyRecord}})
	path := x.recordingWatched().path
	if !strings.HasPrefix(filepath.Base(path), "Screen recording") {
		t.Errorf("opened %s", path)
	}
	x.clickToastAction("Copy the path")
	if x.h.clip != path {
		t.Errorf("copied %q, want %q", x.h.clip, path)
	}
	if !x.toastSays(filepath.Base(path)) {
		t.Errorf("copying said nothing: %+v", a.toasts)
	}
}

func TestWindowHotkeyHidesAndBringsBack(t *testing.T) {
	x := newHarness(t)
	a, h := x.a, x.h
	if a.recorder() == nil {
		t.Skip("hotkeys are not offered here")
	}
	if got := h.hotkeys[hotkeyWindow].String(); got != defaultModPrefix+"+Shift+1" {
		t.Fatalf("registered %q for the window", got)
	}
	a.Tick(Input{Hotkeys: []int{hotkeyWindow}})
	if !h.hidden {
		t.Fatal("the window in front was not hidden")
	}
	a.Tick(Input{Hotkeys: []int{hotkeyWindow}})
	if h.hidden {
		t.Fatal("the hidden window did not come back")
	}
	// A minimized window comes back rather than being hidden.
	h.minimized = true
	a.Tick(Input{Hotkeys: []int{hotkeyWindow}})
	if h.minimized || h.hidden {
		t.Errorf("minimized %v, hidden %v", h.minimized, h.hidden)
	}
}
