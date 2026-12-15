package ui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/btelolabs/btelo-forge/internal/project"
)

// ProductName is the name of the app in every language.
const ProductName = "Btelo Forge"

// Repository is where the source lives.
const Repository = "https://github.com/btelolabs/btelo-forge"

// settings are the preferences kept between runs.
type settings struct {
	Language     Language            `json:"language"`
	Theme        Theme               `json:"theme,omitempty"` // light, dark or system (default)
	Export       project.Export      `json:"export"`
	ExportDir    string              `json:"exportDir"`              // where videos are exported, when not to the resource folder
	ExportBeside bool                `json:"exportBeside,omitempty"` // videos are exported beside their originals
	ResourceDir  string              `json:"resourceDir,omitempty"`  // the folder the user's work is kept in; none is the default one
	Exported     []exportRecord      `json:"exported"`
	MCP          bool                `json:"mcp"`
	Phone        bool                `json:"phone"`
	PhoneKey     string              `json:"phoneKey"`
	VerticalTabs bool                `json:"verticalTabs,omitempty"` // the tabs run down the left side instead of along the top
	Zoom         float32             `json:"zoom,omitempty"`         // the window's zoom; none is its own size
	Record       recordSettings      `json:"record"`
	Live         liveSettings        `json:"live"`
	Camera       cameraSettings      `json:"camera"`
	Hotkeys      hotkeySettings      `json:"hotkeys"`
	Keys         map[string][]Hotkey `json:"keys,omitempty"`      // the in-window shortcuts chosen, by command id; none means the defaults
	FileTypes    []string            `json:"fileTypes,omitempty"` // the groups of file types opened from Explorer (fileTypeGroups)
	Paint        paintSettings       `json:"paint"`
	Files        filesSettings       `json:"files"`
	Updates      updateSettings      `json:"updates"`
	PinnedTabs   []savedTab          `json:"pinnedTabs,omitempty"` // the pinned tabs, in their order, opened again with the app
	Player       playerSettings      `json:"player"`

	AIModel   string  `json:"aiModel,omitempty"`   // the model last chosen in the chat: a local model's id, or provider/model
	AIEngine  string  `json:"aiEngine,omitempty"`  // where chat models compute: an engine's id
	MailModel string  `json:"mailModel,omitempty"` // the model that reads mail; a service's only by this choice
	MailShare float64 `json:"mailShare,omitempty"` // how much of the mail not analysed the model reads; 0 is mailShareStart
	MailEvery int     `json:"mailEvery,omitempty"` // minutes between looks for new mail; 0 is 15, and -1 only when asked

	KeyboardRules bool `json:"keyboardRules,omitempty"` // the user turned the keyboard rules on; nothing else may

	Lookup lookupSettings `json:"lookup"` // translating words on the screen

	SubtitleModel    string `json:"subtitleModel"`
	SubtitleLanguage string `json:"subtitleLanguage"`
	SubtitleEngine   string `json:"subtitleEngineId"`

	SpeechModel       string `json:"speechModel,omitempty"`
	SpeechVoice       string `json:"speechVoice,omitempty"`       // a configured voice's id, or speechDescribed
	SpeechDescription string `json:"speechDescription,omitempty"` // the voice described by the user
	SpeechEngine      string `json:"speechEngine,omitempty"`
}

type exportRecord struct {
	Path string    `json:"path"`
	At   time.Time `json:"at"`
}

const maxExportRecords = 200

func (a *App) settingsPath() string { return filepath.Join(a.stateDir, "settings.json") }

func defaultSettings() settings {
	return settings{Language: English, Theme: ThemeSystem, Export: project.Export{Quality: project.Balanced}, MCP: true, Record: defaultRecordSettings(), Live: defaultLiveSettings(), Camera: defaultCameraSettings(), Hotkeys: defaultHotkeys(), Paint: defaultPaintSettings(), Updates: updateSettings{Daily: true}, Player: playerSettings{Volume: 1}}
}

func (a *App) loadSettings() {
	a.settings = defaultSettings()
	data, err := os.ReadFile(a.settingsPath())
	if errors.Is(err, os.ErrNotExist) {
		a.settings.Language = systemLanguage(a.host.Languages())
		return
	}
	s := defaultSettings()
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	if err != nil {
		a.toast(a.u.tf("Settings could not be read: %v", err), true)
		return
	}
	if !slices.Contains(languages, s.Language) {
		s.Language = English
	}
	if !slices.Contains(themes, s.Theme) {
		s.Theme = ThemeSystem
	}
	a.settings = s
}

func (a *App) saveSettings() {
	data, err := json.MarshalIndent(a.settings, "", "  ")
	if err == nil {
		if err = os.MkdirAll(a.stateDir, 0o755); err == nil {
			tmp := a.settingsPath() + ".tmp"
			if err = os.WriteFile(tmp, data, 0o600); err == nil {
				err = os.Rename(tmp, a.settingsPath())
			}
		}
	}
	if err != nil {
		a.toast(a.u.tf("Settings could not be saved: %v", err), true)
	}
}

// rememberExport records an exported file, newest first, for the phone page and the MCP tools.
func (a *App) rememberExport(path string) {
	list := slices.DeleteFunc(a.settings.Exported, func(r exportRecord) bool { return r.Path == path })
	a.settings.Exported = append([]exportRecord{{Path: path, At: time.Now()}}, list...)
	if len(a.settings.Exported) > maxExportRecords {
		a.settings.Exported = a.settings.Exported[:maxExportRecords]
	}
	a.saveSettings()
}

// exports lists the recorded exports whose files still exist.
func (a *App) exports() []exportRecord {
	var out []exportRecord
	for _, r := range a.settings.Exported {
		if _, err := os.Stat(r.Path); err == nil {
			out = append(out, r)
		}
	}
	return out
}

// setLanguage switches the interface and remembers the choice.
func (a *App) setLanguage(l Language) {
	a.settings.Language = l
	a.u.lang = l
	a.host.SetTitle(a.Title())
	a.saveSettings()
}

// setTheme switches the interface colour scheme and remembers the choice.
func (a *App) setTheme(t Theme) {
	if !slices.Contains(themes, t) {
		t = ThemeSystem
	}
	a.settings.Theme = t
	a.syncTheme()
	a.saveSettings()
}

// systemDark reports whether the OS is currently in dark mode; hosts without theme support default to dark.
func (a *App) systemDark() bool {
	if th, ok := a.host.(themeHost); ok {
		return th.SystemDark()
	}
	return true
}

// effectiveDark reports whether the interface should currently render in dark mode.
func (a *App) effectiveDark() bool {
	switch a.settings.Theme {
	case ThemeLight:
		return false
	case ThemeDark:
		return true
	default:
		return a.systemDark()
	}
}

// syncTheme aligns the active palette and native window appearance with the current setting and OS preference.
func (a *App) syncTheme() {
	dark := a.effectiveDark()
	if isDarkTheme() != dark {
		applyTheme(dark)
	}
	if !a.themeSynced || a.themeDark != dark {
		a.themeSynced, a.themeDark = true, dark
		applyTheme(dark)
		if th, ok := a.host.(themeHost); ok {
			th.SetDark(dark)
		}
	}
}

// showPanel opens the side panel on a page, for actions whose result is edited there.
func (a *App) showPanel(tab int) {
	a.tab = tab
}

// Title is the window title in the current language.
func (a *App) Title() string { return ProductName }

func newKey() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return hex.EncodeToString(b)
}

// chooseExportDir asks for the default export folder.
func (a *App) chooseExportDir() {
	a.pickDir(pickRequest{title: a.u.t("Default export folder"), dir: a.settings.ExportDir}, func(dir string) {
		a.settings.ExportDir, a.settings.ExportBeside = dir, false
		a.saveSettings()
	})
}
