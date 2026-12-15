package translate

import (
	"fmt"
	"path/filepath"
	"testing"
)

func word(w string) Request {
	return Request{Word: w, Line: "The " + w + " here.", Index: 4, Into: Find("zh-Hans")}
}

func TestTheStoreForgetsTheLeastRecentlyUsedPastItsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lookup.db")
	s, err := OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"a", "b", "c"} {
		if err := s.PutAnswer(word(w), "m", "HERE: "+w); err != nil {
			t.Fatal(err)
		}
	}
	// Reading a makes b the one used longest ago, which the fourth answer pushes out.
	if got, ok := s.Answer(word("a")); !ok || got != "HERE: a" {
		t.Fatalf("%q %v", got, ok)
	}
	if err := s.PutAnswer(word("d"), "m", "HERE: d"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Answer(word("b")); ok {
		t.Fatal("b was kept past the limit")
	}
	for _, w := range []string{"a", "c", "d"} {
		if _, ok := s.Answer(word(w)); !ok {
			t.Fatalf("%s was forgotten", w)
		}
	}
	// Writing a word again changes it and counts nothing more.
	if err := s.PutAnswer(word("d"), "m2", "HERE: d2"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Answer(word("d")); got != "HERE: d2" || s.Size().Answers != 3 {
		t.Fatalf("%q, %d kept", got, s.Size().Answers)
	}
	// Sounds are kept apart, within a limit of their own.
	for i := range 5 {
		if err := s.PutSound(fmt.Sprint(i), []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := s.Sound("1"); ok {
		t.Fatal("a sound was kept past the limit")
	}
	if got, ok := s.Sound("4"); !ok || got[0] != 4 {
		t.Fatal("the newest sound was forgotten")
	}
	if size := s.Size(); size.Answers != 3 || size.Sounds != 3 || size.Bytes <= 0 {
		t.Fatalf("%+v", size)
	}
	s.Close()

	// Kept between runs, in the order of their use; a smaller limit applies at once.
	s, err = OpenStore(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if size := s.Size(); size.Answers != 2 || size.Sounds != 2 {
		t.Fatalf("%+v", size)
	}
	if _, ok := s.Answer(word("d")); !ok {
		t.Fatal("the most recently used answer did not last")
	}
	if _, ok := s.Answer(word("a")); ok {
		t.Fatal("the least recently used answer outlived the smaller limit")
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if size := s.Size(); size.Answers != 0 || size.Sounds != 0 {
		t.Fatalf("%+v after clearing", size)
	}
	if _, err := OpenStore(path, 0); err == nil {
		t.Fatal("a store that keeps nothing")
	}
}

func TestAWordIsFoundInAnyLine(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "lookup.db"), 100)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	river := Request{Word: "bank", Line: "We sat on the bank.", Index: 14, Into: Find("zh-Hans")}
	money := Request{Word: "Bank", Line: "Bank of England.", Index: 0, Into: Find("zh-Hans")}
	if err := s.PutAnswer(river, "m", "HERE: 河岸"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Answer(money); ok {
		t.Fatal("an answer for one line was given for another")
	}
	if got, ok := s.Recent(money); !ok || got != "HERE: 河岸" {
		t.Fatalf("%q %v", got, ok)
	}
	// Into another language it is another word.
	english := money
	english.Into = Find("ja")
	if _, ok := s.Recent(english); ok {
		t.Fatal("found in another language")
	}
}

// TestTheStoreHoldsAHundredThousand fills a store to its limit, as it is used, and takes the time of a look-up.
func TestTheStoreHoldsAHundredThousand(t *testing.T) {
	if testing.Short() {
		t.Skip("fills a large store")
	}
	const limit = 100000
	s, err := OpenStore(filepath.Join(t.TempDir(), "lookup.db"), limit)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range limit {
		r := word(fmt.Sprintf("w%06d", i))
		if _, err := tx.Exec("INSERT INTO answers (key, word, answer, model, used) VALUES (?, ?, ?, ?, ?)", r.Key(), r.WordKey(), "HERE: x", "m", s.use()); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s.counts[answersTable] = limit
	if err := s.PutAnswer(word("new"), "m", "HERE: new"); err != nil {
		t.Fatal(err)
	}
	if n := s.Size().Answers; n != limit {
		t.Fatalf("%d kept", n)
	}
	if _, ok := s.Answer(word("w000000")); ok {
		t.Fatal("the oldest outlived the limit")
	}
	if _, ok := s.Answer(word("w099999")); !ok {
		t.Fatal("a recent one went")
	}
	t.Logf("%d answers in %d kB", limit, s.Size().Bytes>>10)
}
