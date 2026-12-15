package translate

import (
	"strings"
	"testing"

	"github.com/btelolabs/btelo-forge/internal/ai"
)

func TestParseReadsTheThreeLines(t *testing.T) {
	e := Parse("WORD: bank /bæŋk/ n.\nHERE: 河岸\nALSO: 银行；储蓄所")
	if e.Word != "bank /bæŋk/ n." || e.Here != "河岸" || e.Also != "银行；储蓄所" {
		t.Fatalf("%+v", e)
	}
}

func TestParseReadsWhatModelsDoBesides(t *testing.T) {
	cases := map[string]Entry{
		"**WORD:** cogent /ˈkəʊdʒ(ə)nt/ adj.\n**HERE:** 有说服力的\n**ALSO:** -": {Word: "cogent /ˈkəʊdʒ(ə)nt/ adj.", Here: "有说服力的"},
		"word：短暂 duǎnzàn adj.\nhere：brief\nalso：none":                       {Word: "短暂 duǎnzàn adj.", Here: "brief"},
		"WORD: run\nHERE: to manage\na business\nALSO: 无":                   {Word: "run", Here: "to manage a business"},
		"意外发现的":               {Here: "意外发现的"},
		"WORD: serendipitous": {Word: "serendipitous"}, // as much as has arrived
		"":                    {},
	}
	for in, want := range cases {
		if got := Parse(in); got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", in, got, want)
		}
	}
	if !Parse("").Empty() || Parse("HERE: x").Empty() {
		t.Error("Empty")
	}
}

func TestAWordInTheLanguageAskedForIsExplainedInAnother(t *testing.T) {
	zh := Find("zh-Hans")
	cases := []struct {
		word string
		into Language
		want string
	}{
		{"bank", zh, "zh-Hans"},
		{"暂", zh, "en"},
		{"评估", Find("zh-Hant"), "en"},
		{"カタカナ", Find("ja"), "en"},
		{"漢字", Find("ja"), "en"},
		{"слово", Find("ru"), "en"},
		{"слово", zh, "zh-Hans"},
		{"ubiquitous", Find("en"), "en"},
		{"Schadenfreude", Find("de"), "de"}, // Latin letters are not told apart
	}
	for _, c := range cases {
		if got := (Request{Word: c.word, Into: c.into}).Answer(); got.Code != c.want {
			t.Errorf("%q into %s: %s", c.word, c.into.Code, got.Code)
		}
	}
}

func TestTheQuestionMarksTheWordInItsLine(t *testing.T) {
	r := Request{Word: "bank", Line: "We sat on the bank of the bank.", Index: 14, Into: Find("zh-Hans")}
	msgs := r.Messages()
	last := msgs[len(msgs)-1]
	if last.Role != ai.User || last.Text != "Line: We sat on the ⟦bank⟧ of the bank.\nAnswer in Simplified Chinese." {
		t.Fatalf("%q", last.Text)
	}
	if msgs[0].Role != ai.System || !strings.Contains(msgs[0].Text, "WORD:") {
		t.Fatal("the rules come first")
	}
	// Every question begins the same, so that a model of this computer keeps it read between words.
	other := Request{Word: "x", Line: "y x", Index: 2, Into: Find("en")}.Messages()
	for i := range len(msgs) - 1 {
		if msgs[i].Role != other[i].Role || msgs[i].Text != other[i].Text {
			t.Fatalf("message %d differs between questions", i)
		}
	}
	// A line that does not hold the word where it says gives the word alone.
	if got := (Request{Word: "bank", Line: "elsewhere", Index: 3}).marked(); got != "⟦bank⟧" {
		t.Fatalf("%q", got)
	}
	other2 := Request{Word: "Bank", Line: "Bank of England.", Index: 0, Into: Find("zh-Hans")}
	if r.Key() == other2.Key() {
		t.Fatal("the same word in another line is kept apart")
	}
	if r.WordKey() != other2.WordKey() {
		t.Fatal("the same word in another line, capitalised, is another word")
	}
}

func TestLanguages(t *testing.T) {
	if ForInterface("zh").Code != "zh-Hans" || ForInterface("en").Code != "en" || Find("nope").Code != "zh-Hans" {
		t.Fatal("defaults")
	}
	seen := map[string]bool{}
	for _, l := range Languages {
		if seen[l.Code] || l.Name == "" || l.Native == "" {
			t.Fatalf("%+v", l)
		}
		seen[l.Code] = true
	}
	// The lookup tab says in its own words that such a word is explained in English.
	if Fallback.Code != "en" || Fallback.OwnScript() {
		t.Fatalf("fallback %+v", Fallback)
	}
	if !Find("ja").OwnScript() || Find("de").OwnScript() {
		t.Fatal("own scripts")
	}
}

func TestScriptsTellWhichLanguagesAWordMayBeIn(t *testing.T) {
	for _, c := range []struct {
		word   string
		script Script
	}{
		{"hello", Latin}, {"Schadenfreude", Latin}, {"Tiếng", Latin}, {"评估", Han}, {"食べる", Kana}, {"カタカナ", Kana},
		{"한국어", Hangul}, {"привет", Cyrillic}, {"مرحبا", Arabic}, {"नमस्ते", Devanagari}, {"γεια", OtherScript},
		{"2026", NoScript}, {"—", NoScript}, {"", NoScript}, {"3D", Latin},
	} {
		if got := ScriptOf(c.word); got != c.script {
			t.Errorf("ScriptOf(%q) = %v, want %v", c.word, got, c.script)
		}
	}
	en, de, zh, ja := Find("en"), Find("de"), Find("zh-Hans"), Find("ja")

	// Only English: a Chinese line is left alone, and the model is told the word is English.
	only := []Language{en}
	if !LookedUp(only, "fleeting") || LookedUp(only, "评估") || LookedUp(only, "2026") {
		t.Fatal("only English")
	}
	if l, ok := Source(only, "fleeting"); !ok || l.Code != "en" {
		t.Fatalf("source %+v %v", l, ok)
	}
	// English and German share their letters: the model is not told which.
	both := []Language{en, de}
	if _, ok := Source(both, "Gift"); ok {
		t.Fatal("a word in Latin letters was given one of two languages")
	}
	if l, ok := Source([]Language{de, zh}, "Gift"); !ok || l.Code != "de" {
		t.Fatalf("German and Chinese: %+v %v", l, ok)
	}
	// Han is Chinese's and Japanese's.
	if c := Candidates([]Language{zh, ja}, "評価"); len(c) != 2 {
		t.Fatalf("%+v", c)
	}
	if l, ok := Source([]Language{ja, en}, "評価"); !ok || l.Code != "ja" {
		t.Fatalf("%+v %v", l, ok)
	}
	// With none chosen every word with letters is looked up, and no language is guessed for the model.
	if !LookedUp(nil, "γεια") || !LookedUp(nil, "fleeting") || LookedUp(nil, "42") {
		t.Fatal("every language")
	}
	if _, ok := Source(nil, "привет"); ok {
		t.Fatal("a language was guessed with none chosen")
	}
	// A word is said in its language, or the most spoken of its script.
	for word, want := range map[string]string{"fleeting": "en", "评估": "zh-Hans", "食べる": "ja", "한국어": "ko", "привет": "ru"} {
		if got := Spoken(nil, word); got.Code != want {
			t.Errorf("Spoken(%q) = %s, want %s", word, got.Code, want)
		}
	}
	if got := Spoken([]Language{de}, "Gift"); got.Code != "de" {
		t.Errorf("a German word is said in %s", got.Code)
	}
}

func TestTheModelIsToldTheWordsLanguageWhenKnown(t *testing.T) {
	r := Request{Word: "Gift", Line: "Das ist ein Gift.", Index: 12, Into: Find("zh-Hans"), From: Find("de")}
	last := r.Messages()[len(r.Messages())-1].Text
	if !strings.Contains(last, "The word is German.") || !strings.Contains(last, "Das ist ein ⟦Gift⟧.") {
		t.Fatalf("%q", last)
	}
	unknown := r
	unknown.From = Language{}
	if strings.Contains(unknown.Messages()[len(unknown.Messages())-1].Text, "The word is") {
		t.Fatal("told a language that is not known")
	}
	if r.Key() == unknown.Key() {
		t.Fatal("an answer for a German word is kept as one for a word of any language")
	}
	// A Japanese word written with kana is explained in Chinese for a Chinese reader; a Chinese one in English.
	if (Request{Word: "食べる", Into: Find("zh-Hans")}).Answer().Code != "zh-Hans" || (Request{Word: "评估", Into: Find("zh-Hans")}).Answer().Code != "en" {
		t.Fatal("answers")
	}
}
