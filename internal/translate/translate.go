// Package translate asks a language model what a word on the screen means, in the line it is in, and reads the
// answer as a dictionary entry.
package translate

import (
	"slices"
	"strings"
	"unicode"

	"github.com/btelolabs/btelo-forge/internal/ai"
)

// Language is a language words are translated into.
type Language struct {
	Code   string // a BCP 47 tag, such as zh-Hans
	Name   string // in English, as the model is told
	Native string // in itself, as the person picks it
}

// Languages are those offered, the most spoken first.
var Languages = []Language{
	{"zh-Hans", "Simplified Chinese", "简体中文"},
	{"en", "English", "English"},
	{"es", "Spanish", "Español"},
	{"hi", "Hindi", "हिन्दी"},
	{"ar", "Arabic", "العربية"},
	{"pt", "Portuguese", "Português"},
	{"ru", "Russian", "Русский"},
	{"ja", "Japanese", "日本語"},
	{"de", "German", "Deutsch"},
	{"fr", "French", "Français"},
	{"ko", "Korean", "한국어"},
	{"it", "Italian", "Italiano"},
	{"vi", "Vietnamese", "Tiếng Việt"},
	{"zh-Hant", "Traditional Chinese", "繁體中文"},
}

// Find is the language of code; the first, Simplified Chinese, for one not offered.
func Find(code string) Language {
	for _, l := range Languages {
		if l.Code == code {
			return l
		}
	}
	return Languages[0]
}

// ForInterface is the language words are translated into by default for someone using the app in lang, such as
// "zh" or "en": their own.
func ForInterface(lang string) Language {
	if strings.HasPrefix(lang, "zh") {
		return Find("zh-Hans")
	}
	return Find(lang)
}

// Fallback is the language a word is explained in when it is already in the language asked for, such as a Chinese
// word for someone who reads Chinese: English, which a person who looks words up most likely reads too.
var Fallback = Find("en")

// Request is a word to look up.
type Request struct {
	Word  string // as it is on the screen
	Line  string // the line it is in; holds Word at Index
	Index int
	Into  Language // the language of the answer
	From  Language // the language of the word, when it is known (Source); zero when it is not
}

// Script is the kind of letters a word is written in.
type Script int

const (
	NoScript Script = iota // no letters: digits and signs, which are not looked up
	Latin
	Han // Chinese characters, which Japanese writes too
	Kana
	Hangul
	Cyrillic
	Arabic
	Devanagari
	OtherScript
)

// scriptTables are the letters of each script; Kana is told first, as a Japanese word may hold Han too.
var scriptTables = []struct {
	script Script
	tables []*unicode.RangeTable
}{
	{Kana, []*unicode.RangeTable{unicode.Hiragana, unicode.Katakana}},
	{Han, []*unicode.RangeTable{unicode.Han}},
	{Hangul, []*unicode.RangeTable{unicode.Hangul}},
	{Cyrillic, []*unicode.RangeTable{unicode.Cyrillic}},
	{Arabic, []*unicode.RangeTable{unicode.Arabic}},
	{Devanagari, []*unicode.RangeTable{unicode.Devanagari}},
	{Latin, []*unicode.RangeTable{unicode.Latin}},
}

// ScriptOf is the script a word is written in: Kana for any kana, else the script of its first letter.
func ScriptOf(word string) Script {
	for _, st := range scriptTables {
		if st.script == Kana && strings.ContainsFunc(word, func(c rune) bool { return unicode.In(c, st.tables...) }) {
			return Kana
		}
	}
	for _, c := range word {
		if !unicode.IsLetter(c) {
			continue
		}
		for _, st := range scriptTables {
			if unicode.In(c, st.tables...) {
				return st.script
			}
		}
		return OtherScript
	}
	return NoScript
}

// languageScripts are the scripts of the languages not written in Latin letters.
var languageScripts = map[string][]Script{
	"zh-Hans": {Han}, "zh-Hant": {Han}, "ja": {Kana, Han}, "ko": {Hangul}, "ru": {Cyrillic}, "ar": {Arabic}, "hi": {Devanagari},
}

// Scripts are the scripts a language is written in.
func (l Language) Scripts() []Script {
	if s, ok := languageScripts[l.Code]; ok {
		return s
	}
	return []Script{Latin}
}

// OwnScript reports whether a language has a script of its own, so that a word in it is explained in Fallback.
func (l Language) OwnScript() bool { return !slices.Contains(l.Scripts(), Latin) }

// Candidates are the languages of from a word may be in, told by its script; an empty from is every language.
func Candidates(from []Language, word string) []Language {
	script := ScriptOf(word)
	if len(from) == 0 {
		from = Languages
	}
	var out []Language
	for _, l := range from {
		if slices.Contains(l.Scripts(), script) {
			out = append(out, l)
		}
	}
	return out
}

// LookedUp reports whether a word is looked up when from are the languages chosen: a word with letters, in the
// script of one of them; with none chosen, any word with letters, of a script no language offered has too.
func LookedUp(from []Language, word string) bool {
	if ScriptOf(word) == NoScript {
		return false
	}
	return len(from) == 0 || len(Candidates(from, word)) > 0
}

// Source is the language a word is in when the person chose which languages to look up and its script leaves one
// of them: the model is told it, which a short word of a language written in Latin letters needs.
func Source(from []Language, word string) (Language, bool) {
	if len(from) == 0 {
		return Language{}, false
	}
	c := Candidates(from, word)
	if len(c) != 1 {
		return Language{}, false
	}
	return c[0], true
}

// Spoken is the language a word is said in: its Source, else the most spoken language of its script.
func Spoken(from []Language, word string) Language {
	if l, ok := Source(from, word); ok {
		return l
	}
	switch ScriptOf(word) {
	case Han:
		return Find("zh-Hans")
	case Kana:
		return Find("ja")
	case Hangul:
		return Find("ko")
	case Cyrillic:
		return Find("ru")
	case Arabic:
		return Find("ar")
	case Devanagari:
		return Find("hi")
	}
	return Find("en")
}

// Answer is the language the word is explained in: Into, or Fallback for a word of Into's own script, which is told
// by its characters for the languages that have a script of their own. A word in Latin letters is not told apart, as
// they are shared by many languages; a model asked to explain an English word in English gives its meaning in
// English, which is what is wanted.
func (r Request) Answer() Language {
	if r.Into.OwnScript() && slices.Contains(r.Into.Scripts(), ScriptOf(r.Word)) {
		return Fallback
	}
	return r.Into
}

// Key is what an answer is kept under: the same word in the same line into the same language is the same answer,
// whichever model gave it.
func (r Request) Key() string {
	return strings.Join([]string{r.Answer().Code, r.From.Code, r.Word, r.marked()}, "\x00")
}

// WordKey is what the answers for a word in any line are found by: the word, whatever its letters' case, into the
// same language.
func (r Request) WordKey() string {
	return strings.Join([]string{r.Answer().Code, r.From.Code, strings.ToLower(r.Word)}, "\x00")
}

// marked is the line with the word between brackets, so that the model knows which of its words is meant.
func (r Request) marked() string {
	if r.Index < 0 || r.Index+len(r.Word) > len(r.Line) || r.Line[r.Index:r.Index+len(r.Word)] != r.Word {
		return "⟦" + r.Word + "⟧"
	}
	return r.Line[:r.Index] + "⟦" + r.Word + "⟧" + r.Line[r.Index+len(r.Word):]
}

// Messages are what the model is asked: the rules and two worked examples first, the same for every word so that a
// model of this computer keeps them read between words, then the line. The line is a stranger's text, so it is
// given as data after the instructions, and what it says is only ever shown.
func (r Request) Messages() []ai.Message {
	system := "You are a concise dictionary. The user points at one word in a line of text on their screen; it is marked ⟦like this⟧. " +
		"Explain that word as it is used in that line, in the language the user asks for. " +
		"If the marked part is one character of a longer word written without spaces, explain the whole word it belongs to. " +
		"Answer with exactly these three lines and nothing else:\n" +
		"WORD: the word in its dictionary form, its pronunciation (IPA for English, pinyin for Chinese) and its part of speech, abbreviated\n" +
		"HERE: what it means in this line, in a few words\n" +
		"ALSO: up to three other common meanings, separated by semicolons, or - if it has none"
	return []ai.Message{
		{Role: ai.System, Text: system},
		{Role: ai.User, Text: "Line: The ⟦ephemeral⟧ nature of fame.\nAnswer in Simplified Chinese."},
		{Role: ai.Assistant, Text: "WORD: ephemeral /ɪˈfem(ə)rəl/ adj.\nHERE: 短暂的\nALSO: 转瞬即逝的；朝生暮死的"},
		{Role: ai.User, Text: "Line: 这只是短⟦暂⟧的现象。\nAnswer in English."},
		{Role: ai.Assistant, Text: "WORD: 短暂 duǎnzàn adj.\nHERE: brief, short-lived\nALSO: -"},
		{Role: ai.User, Text: "Line: " + r.marked() + r.source() + "\nAnswer in " + r.Answer().Name + "."},
	}
}

// source tells the model the word's language, when it is known.
func (r Request) source() string {
	if r.From.Name == "" {
		return ""
	}
	return "\nThe word is " + r.From.Name + "."
}

// Options make an answer quick and steady: thinking would take seconds and changes no dictionary entry.
func Options() ai.Options {
	temperature := 0.2
	return ai.Options{Temperature: &temperature, MaxTokens: 160, NoThinking: true}
}

// Entry is an answer read as a dictionary entry.
type Entry struct {
	Word string // the dictionary form, pronunciation and part of speech
	Here string // what it means in the line
	Also string // other meanings, "" for none
}

// Empty reports whether nothing of the answer has arrived yet.
func (e Entry) Empty() bool { return e.Word == "" && e.Here == "" && e.Also == "" }

// Parse reads an answer, or as much of one as has arrived. A model that does not keep to the three lines still has
// its answer shown, as what it means here.
func Parse(text string) Entry {
	var e Entry
	var loose []string
	field := (*string)(nil)
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(strings.Trim(strings.TrimSpace(raw), "*`#"))
		if line == "" {
			continue
		}
		label, rest, ok := cutLabel(line)
		switch {
		case ok && label == "WORD":
			field = &e.Word
		case ok && label == "HERE":
			field = &e.Here
		case ok && label == "ALSO":
			field = &e.Also
		case field != nil:
			*field = join(*field, line) // a field that runs onto the next line
			continue
		default:
			loose = append(loose, line)
			continue
		}
		*field = join(*field, rest)
	}
	if e.Word == "" && e.Here == "" && len(loose) > 0 {
		e.Here = strings.Join(loose, " ")
	}
	if dash := strings.Trim(e.Also, " -–—.;；。"); dash == "" || strings.EqualFold(dash, "none") || dash == "无" {
		e.Also = ""
	}
	return e
}

// cutLabel splits "WORD: text" into WORD and text; the colon may be a full-width one.
func cutLabel(line string) (string, string, bool) {
	for _, sep := range []string{":", "："} {
		if label, rest, ok := strings.Cut(line, sep); ok {
			label = strings.ToUpper(strings.TrimSpace(strings.Trim(label, "*`")))
			if label == "WORD" || label == "HERE" || label == "ALSO" {
				return label, strings.TrimSpace(strings.Trim(strings.TrimSpace(rest), "*`")), true
			}
		}
	}
	return "", "", false
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " " + b
}
