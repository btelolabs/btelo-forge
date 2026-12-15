package sayaloud

import (
	"encoding/binary"
	"strings"
	"testing"
)

// loud counts the samples of pcm that are sound rather than silence.
func loud(pcm []byte) int {
	n := 0
	for i := 0; i+1 < len(pcm); i += 2 {
		if v := int16(binary.LittleEndian.Uint16(pcm[i:])); v > 500 || v < -500 {
			n++
		}
	}
	return n
}

// TestEveryVoiceSaysAWordOfItsLanguage lists the voices and has each say a word of its language: SAPI must be able
// to use every voice listed, the newer ones of Windows too, and none may be listed twice.
func TestEveryVoiceSaysAWordOfItsLanguage(t *testing.T) {
	a := NewAdapter()
	defer a.Close()
	if !a.Supported() {
		t.Skip("SAPI is not here")
	}
	voices := a.Voices()
	if len(voices) == 0 {
		t.Skip("this computer has no voices")
	}
	names := map[string]bool{}
	for _, v := range voices {
		t.Logf("%s · %s", v.Name, v.Lang)
		if names[v.Name] || v.Lang == "" || strings.HasSuffix(v.Name, desktopSuffix) && names[strings.TrimSuffix(v.Name, desktopSuffix)] {
			t.Errorf("listed twice or without a language: %+v", v)
		}
		names[v.Name] = true
		word := map[string]string{"zh": "你好", "ja": "こんにちは", "ko": "안녕하세요"}[Primary(v.Lang)]
		if word == "" {
			word = "hello"
		}
		pcm, err := a.Render(word, v.ID, 1)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		// A word is at least a fifth of a second, most of it sound.
		if len(pcm) < Rate*2/5 || loud(pcm) < len(pcm)/2/20 {
			t.Errorf("%s said %q as %d bytes, %d samples of them sound", v.Name, word, len(pcm), loud(pcm))
		}
	}
	// Faster is shorter, and the same again is the same.
	slow, err := a.Render("pronunciation", voices[0].ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	fast, _ := a.Render("pronunciation", voices[0].ID, MaxSpeed)
	again, _ := a.Render("pronunciation", voices[0].ID, 1)
	if len(fast) >= len(slow)*3/4 || len(again) != len(slow) {
		t.Fatalf("at the usual speed %d bytes, twice as fast %d, again %d", len(slow), len(fast), len(again))
	}
}

func TestTheAdapterCloses(t *testing.T) {
	a := NewAdapter()
	if sapiRate(1) != 0 || sapiRate(9) != 6 || sapiRate(MinSpeed) != -6 || sapiRate(1.5) != 4 {
		t.Fatalf("rates %d %d %d %d", sapiRate(1), sapiRate(9), sapiRate(MinSpeed), sapiRate(1.5))
	}
	a.Close()
	a.Close()
	if _, err := a.Render("x", "", 1); err == nil {
		t.Fatal("a closed adapter spoke")
	}
	if a.Voices() != nil {
		t.Fatal("a closed adapter listed voices")
	}
}
