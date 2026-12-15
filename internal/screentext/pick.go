package screentext

import (
	"image"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxLine is how many runes of the line around a word are kept: enough to say what the word means there, and short
// enough that a model answers quickly.
const maxLine = 200

// piece is a word recognised in a picture, where it is on the desktop.
type piece struct {
	text string
	box  image.Rectangle
}

// pick finds the word at pt among recognised lines, with the line it is in. A point between two words, or on a
// mark of punctuation alone, has no word.
func pick(lines [][]piece, pt image.Point) (Word, bool) {
	bestLine, bestPiece, bestDist := -1, -1, 0
	for li, line := range lines {
		for pi, p := range line {
			if !near(p.box, pt) {
				continue
			}
			if d := distance(p.box, pt); bestLine < 0 || d < bestDist {
				bestLine, bestPiece, bestDist = li, pi, d
			}
		}
	}
	if bestLine < 0 {
		return Word{}, false
	}
	line := lines[bestLine]
	var b strings.Builder
	start := 0
	for i, p := range line {
		if i > 0 && spaced(line[i-1].text, p.text) {
			b.WriteByte(' ')
		}
		if i == bestPiece {
			start = b.Len()
		}
		b.WriteString(p.text)
	}
	text, off := cleanWord(line[bestPiece].text)
	if text == "" {
		return Word{}, false
	}
	full, index := clampLine(b.String(), start+off, len(text))
	return Word{Text: text, Line: full, Index: index, Box: line[bestPiece].box, Source: Recognized}, true
}

// near reports whether pt is on a word's box, allowing a little around it, as letters are drawn inside their box
// and a pointer resting on a thin letter is often a pixel or two beside it.
func near(r image.Rectangle, pt image.Point) bool {
	slack := max(2, r.Dy()/5)
	return pt.X >= r.Min.X-slack && pt.X < r.Max.X+slack && pt.Y >= r.Min.Y-slack && pt.Y < r.Max.Y+slack
}

// distance is how far pt is outside r, zero inside.
func distance(r image.Rectangle, pt image.Point) int {
	dx := max(r.Min.X-pt.X, 0, pt.X-r.Max.X+1)
	dy := max(r.Min.Y-pt.Y, 0, pt.Y-r.Max.Y+1)
	return dx*dx + dy*dy
}

// spaced reports whether two neighbouring words are written with a space between them: not between two of a
// script written without spaces, such as Chinese or Japanese.
func spaced(left, right string) bool {
	l, _ := utf8.DecodeLastRuneInString(left)
	r, _ := utf8.DecodeRuneInString(right)
	return !(unspaced(l) && unspaced(r))
}

// unspaced reports whether r is of a script written without spaces between words.
func unspaced(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef // CJK punctuation and full-width forms
}

// cleanWord takes the punctuation and spaces off both ends of s, and returns what is left with where it starts in
// s; "" when no letter is left, as a number or a mark alone is not looked up.
func cleanWord(s string) (string, int) {
	keep := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }
	start := strings.IndexFunc(s, keep)
	if start < 0 {
		return "", 0
	}
	end := strings.LastIndexFunc(s, keep)
	_, size := utf8.DecodeRuneInString(s[end:])
	word := s[start : end+size]
	if !strings.ContainsFunc(word, unicode.IsLetter) {
		return "", 0
	}
	return word, start
}

// clampLine keeps at most maxLine runes of line around the word of n bytes at index, with the spaces of the line
// made plain, and returns the word's place in what is kept.
func clampLine(line string, index, n int) (string, int) {
	line = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' || r == '\v' || r == '\f' {
			return ' '
		}
		return r
	}, line)
	if utf8.RuneCountInString(line) <= maxLine {
		return line, index
	}
	before := utf8.RuneCountInString(line[:index])
	word := utf8.RuneCountInString(line[index : index+n])
	room := max(maxLine-word, 0)
	from := max(before-room/2, 0)
	runes := []rune(line)
	to := min(from+maxLine, len(runes))
	from = max(to-maxLine, 0)
	return string(runes[from:to]), len(string(runes[from:before]))
}
