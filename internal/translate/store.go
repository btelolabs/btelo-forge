package translate

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite" // the database/sql driver "sqlite", in Go
)

// Store keeps on disk what words were explained as and how they sound, so that a word looked up again is shown and
// said at once, and no model is asked twice. Each of the two keeps at most its limit: past it, the one used longest
// ago goes. Nothing goes for its age alone.
type Store struct {
	db  *sql.DB
	max int

	mu     sync.Mutex
	used   int64 // the last use given out; each use is one more, so a use's number orders it
	counts map[string]int
}

// The tables: an answer under its Key, with its word's WordKey to find answers for the word in other lines, and a
// sound under the caller's key. used orders them by when they were last read or written.
const storeSchema = `
CREATE TABLE IF NOT EXISTS answers (key TEXT PRIMARY KEY, word TEXT NOT NULL, answer TEXT NOT NULL, model TEXT NOT NULL, used INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS answers_used ON answers(used);
CREATE INDEX IF NOT EXISTS answers_word ON answers(word, used);
CREATE TABLE IF NOT EXISTS sounds (key TEXT PRIMARY KEY, sound BLOB NOT NULL, used INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS sounds_used ON sounds(used);
`

// The two kinds of things kept.
const (
	answersTable = "answers"
	soundsTable  = "sounds"
)

// OpenStore opens or makes the store at path, keeping up to max answers and max sounds.
func OpenStore(path string, max int) (*Store, error) {
	if max < 1 {
		return nil, fmt.Errorf("a store must keep at least one of each, not %d", max)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, max: max, counts: map[string]int{}}
	if err := s.open(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) open() error {
	if _, err := s.db.Exec(storeSchema); err != nil {
		return err
	}
	for _, table := range []string{answersTable, soundsTable} {
		var n int
		var used sql.NullInt64
		if err := s.db.QueryRow("SELECT COUNT(*), MAX(used) FROM "+table).Scan(&n, &used); err != nil {
			return err
		}
		s.counts[table] = n
		s.used = max(s.used, used.Int64)
	}
	// A limit made smaller since the last run is kept from now on.
	for _, table := range []string{answersTable, soundsTable} {
		if err := s.trim(table); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the store.
func (s *Store) Close() error { return s.db.Close() }

// use is the number of a use now.
func (s *Store) use() int64 {
	s.used++
	return s.used
}

// Answer is the answer kept for r, if any; reading it makes it the most recently used.
func (s *Store) Answer(r Request) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var answer string
	err := s.db.QueryRow("UPDATE answers SET used = ? WHERE key = ? RETURNING answer", s.use(), r.Key()).Scan(&answer)
	return answer, err == nil
}

// Recent is the answer kept last for r's word in any line, if any.
func (s *Store) Recent(r Request) (answer string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var key string
	if err := s.db.QueryRow("SELECT key, answer FROM answers WHERE word = ? ORDER BY used DESC LIMIT 1", r.WordKey()).Scan(&key, &answer); err != nil {
		return "", false
	}
	_, err := s.db.Exec("UPDATE answers SET used = ? WHERE key = ?", s.use(), key)
	return answer, err == nil
}

// PutAnswer keeps the answer model gave for r.
func (s *Store) PutAnswer(r Request, model, answer string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.put(answersTable, r.Key(), func(used int64) error {
		_, err := s.db.Exec(`INSERT INTO answers (key, word, answer, model, used) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET answer = excluded.answer, model = excluded.model, used = excluded.used`,
			r.Key(), r.WordKey(), answer, model, used)
		return err
	})
}

// Sound is the sound kept under key, if any; reading it makes it the most recently used.
func (s *Store) Sound(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sound []byte
	err := s.db.QueryRow("UPDATE sounds SET used = ? WHERE key = ? RETURNING sound", s.use(), key).Scan(&sound)
	return sound, err == nil
}

// PutSound keeps a sound under key.
func (s *Store) PutSound(key string, sound []byte) error {
	if len(sound) == 0 {
		return errors.New("no sound to keep")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.put(soundsTable, key, func(used int64) error {
		_, err := s.db.Exec(`INSERT INTO sounds (key, sound, used) VALUES (?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET sound = excluded.sound, used = excluded.used`, key, sound, used)
		return err
	})
}

// put writes a row of table under key with write, counts it when it is a new one, and lets the least recently used
// go past the limit.
func (s *Store) put(table, key string, write func(used int64) error) error {
	var one int
	isNew := errors.Is(s.db.QueryRow("SELECT 1 FROM "+table+" WHERE key = ?", key).Scan(&one), sql.ErrNoRows)
	if err := write(s.use()); err != nil {
		return err
	}
	if isNew {
		s.counts[table]++
	}
	return s.trim(table)
}

// trim lets the least recently used of a table go until it holds at most max.
func (s *Store) trim(table string) error {
	over := s.counts[table] - s.max
	if over <= 0 {
		return nil
	}
	if _, err := s.db.Exec("DELETE FROM "+table+" WHERE key IN (SELECT key FROM "+table+" ORDER BY used LIMIT ?)", over); err != nil {
		return err
	}
	s.counts[table] = s.max
	return nil
}

// StoreSize is how much a store holds.
type StoreSize struct {
	Answers, Sounds int
	Bytes           int64 // of the file on disk
}

// Size is how much the store holds.
func (s *Store) Size() StoreSize {
	s.mu.Lock()
	defer s.mu.Unlock()
	size := StoreSize{Answers: s.counts[answersTable], Sounds: s.counts[soundsTable]}
	var pages, pageSize int64
	if s.db.QueryRow("PRAGMA page_count").Scan(&pages) == nil && s.db.QueryRow("PRAGMA page_size").Scan(&pageSize) == nil {
		size.Bytes = pages * pageSize
	}
	return size
}

// Clear forgets everything kept, and gives the space back.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec("DELETE FROM answers; DELETE FROM sounds;"); err != nil {
		return err
	}
	s.counts[answersTable], s.counts[soundsTable] = 0, 0
	_, err := s.db.Exec("VACUUM")
	return err
}
