package screentext

import (
	"image"
	"strings"
	"testing"
	"unicode/utf8"
)

func line(y int, words ...string) []piece {
	var out []piece
	x := 10
	for _, w := range words {
		width := 8 * utf8.RuneCountInString(w)
		out = append(out, piece{text: w, box: image.Rect(x, y, x+width, y+14)})
		x += width + 6
	}
	return out
}

func TestPickFindsTheWordUnderThePointWithItsLine(t *testing.T) {
	lines := [][]piece{line(0, "First", "line."), line(30, "The", "ephemeral", "nature,", "isn't", "it?")}
	ephemeral := lines[1][1].box
	w, ok := pick(lines, image.Pt(ephemeral.Min.X+5, ephemeral.Min.Y+7))
	if !ok || w.Text != "ephemeral" || w.Box != ephemeral || w.Source != Recognized {
		t.Fatalf("got %+v, %v", w, ok)
	}
	if w.Line != "The ephemeral nature, isn't it?" || w.Line[w.Index:w.Index+len(w.Text)] != "ephemeral" {
		t.Fatalf("line %q at %d", w.Line, w.Index)
	}
	nature := lines[1][2].box
	if w, ok := pick(lines, image.Pt(nature.Max.X-2, nature.Min.Y+3)); !ok || w.Text != "nature" || w.Line[w.Index:w.Index+len(w.Text)] != "nature" {
		t.Fatalf("punctuation is kept on the word: %+v", w)
	}
	if w, _ := pick(lines, image.Pt(lines[1][3].box.Min.X+2, lines[1][3].box.Min.Y+2)); w.Text != "isn't" {
		t.Fatalf("an apostrophe inside a word is part of it: %q", w.Text)
	}
}

func TestPickFindsNothingBetweenWordsOrOnAMarkAlone(t *testing.T) {
	lines := [][]piece{line(0, "one", "—", "two", "42")}
	gap := image.Pt(lines[0][0].box.Max.X+3, 7) // the middle of the 6 pixels between two words, beyond the slack
	if w, ok := pick(lines, gap); ok {
		t.Fatalf("a word between words: %+v", w)
	}
	if w, ok := pick(lines, lines[0][1].box.Min.Add(image.Pt(3, 3))); ok {
		t.Fatalf("a dash is not a word: %+v", w)
	}
	if w, ok := pick(lines, lines[0][3].box.Min.Add(image.Pt(3, 3))); ok {
		t.Fatalf("a number is not looked up: %+v", w)
	}
	if _, ok := pick(lines, image.Pt(500, 500)); ok {
		t.Fatal("a word far from any")
	}
}

func TestPickChoosesTheNearerOfTwoWordsWhoseSlackOverlaps(t *testing.T) {
	lines := [][]piece{{{text: "left", box: image.Rect(0, 0, 40, 20)}, {text: "right", box: image.Rect(42, 0, 90, 20)}}}
	if w, _ := pick(lines, image.Pt(40, 10)); w.Text != "left" {
		t.Fatalf("got %q", w.Text)
	}
	if w, _ := pick(lines, image.Pt(43, 10)); w.Text != "right" {
		t.Fatalf("got %q", w.Text)
	}
}

func TestPickJoinsCharactersWithoutSpaces(t *testing.T) {
	lines := [][]piece{line(0, "使", "用", "Kubernetes", "部", "署", "很", "方", "便")}
	w, ok := pick(lines, lines[0][4].box.Min.Add(image.Pt(2, 2)))
	if !ok || w.Text != "署" {
		t.Fatalf("got %+v", w)
	}
	if w.Line != "使用 Kubernetes 部署很方便" || w.Line[w.Index:w.Index+len(w.Text)] != "署" {
		t.Fatalf("line %q at %d", w.Line, w.Index)
	}
}

func TestCleanWord(t *testing.T) {
	for in, want := range map[string]string{
		"(hello),": "hello", "«ça»": "ça", "co-operate.": "co-operate", "naïve": "naïve", "“短暂”": "短暂",
		"...": "", "2024": "", "": "", " A4 ": "A4",
	} {
		got, off := cleanWord(in)
		if got != want || (got != "" && in[off:off+len(got)] != got) {
			t.Errorf("cleanWord(%q) = %q at %d, want %q", in, got, off, want)
		}
	}
}

func TestClampLineKeepsTheWordAndItsNeighbourhood(t *testing.T) {
	long := strings.Repeat("a ", 300) + "target" + strings.Repeat(" b", 300)
	at := strings.Index(long, "target")
	line, index := clampLine(long, at, len("target"))
	if utf8.RuneCountInString(line) != maxLine || line[index:index+6] != "target" {
		t.Fatalf("%d runes, %q at %d", utf8.RuneCountInString(line), line[index:min(index+6, len(line))], index)
	}
	start, index := clampLine("target\r\nnext"+strings.Repeat("x", 400), 0, 6)
	if index != 0 || !strings.HasPrefix(start, "target  next") {
		t.Fatalf("at the start: %q at %d", start[:20], index)
	}
	end := strings.Repeat("y", 400) + "中文目标"
	got, index := clampLine(end, 400, len("中文目标"))
	if !strings.HasSuffix(got, "中文目标") || got[index:] != "中文目标" || utf8.RuneCountInString(got) != maxLine {
		t.Fatalf("at the end: %q at %d", got[len(got)-20:], index)
	}
}

func TestKeysOnlyIsAModifierHeldAlone(t *testing.T) {
	cases := []struct {
		k    Keys
		m    Mods
		want bool
	}{
		{Keys{Mods: Ctrl}, Ctrl, true},
		{Keys{Mods: Ctrl | Shift}, Ctrl, false},
		{Keys{Mods: Ctrl, Others: true}, Ctrl, false},  // Ctrl+C
		{Keys{Mods: Ctrl, Buttons: true}, Ctrl, false}, // Ctrl+click
		{Keys{Mods: Alt}, Ctrl, false},
		{Keys{}, 0, false},
	}
	for _, c := range cases {
		if got := c.k.Only(c.m); got != c.want {
			t.Errorf("%+v.Only(%v) = %v", c.k, c.m, got)
		}
	}
}
