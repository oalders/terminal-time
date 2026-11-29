// Package scores keeps the player's scores in a file between runs.
package scores

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	dirPerm  = 0o700
	filePerm = 0o600
)

// TableSize is how many of the best rounds the table keeps.
const TableSize = 5

// Entry is one finished round in the table of the best ones.
type Entry struct {
	// Name is the player's initials. It is empty for a high score from
	// before the table was kept.
	Name  string `json:"name"`
	Score int    `json:"score"`
}

// Scores is what is kept between runs.
type Scores struct {
	// High is the best score of any round, finished or not.
	High int `json:"high_score"`
	// Last is the score of the last round that scored.
	Last int `json:"last_score"`
	// Initials are the ones the player entered last.
	Initials string `json:"initials,omitempty"`
	// DailyDate is the day, as yyyy-mm-dd, of the daily puzzle played last,
	// and DailyBest the best score on it.
	DailyDate string `json:"daily_date,omitempty"`
	DailyBest int    `json:"daily_best,omitempty"`
	// Stats are counted over every round ever played.
	Stats Stats `json:"stats,omitzero"`
	// Table is the best finished rounds, the best first.
	Table []Entry `json:"table,omitempty"`
}

// Place is where a round that scored score would go in the table, counting
// from 0, and whether it gets in at all. A round that scored nothing never
// does, and a round goes below the ones it ties with.
func (s *Scores) Place(score int) (int, bool) {
	if score <= 0 {
		return 0, false
	}
	place := 0
	for place < len(s.Table) && s.Table[place].Score >= score {
		place++
	}
	return place, place < TableSize
}

// Add puts a finished round in the table, if it is good enough, and reports
// where it went, as Place does.
func (s *Scores) Add(name string, score int) (int, bool) {
	place, ok := s.Place(score)
	if !ok {
		return 0, false
	}
	s.Table = slices.Insert(s.Table, place, Entry{Name: name, Score: score})
	s.Table = s.Table[:min(len(s.Table), TableSize)]
	return place, true
}

// DefaultPath is where the scores are kept unless the player says otherwise:
// terminal-time/scores.json in $XDG_STATE_HOME, or in ~/.local/state when
// that is unset.
func DefaultPath() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("finding where to keep the scores: %w", err)
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "terminal-time", "scores.json"), nil
}

// Load reads the scores from path. A file that doesn't exist yet holds no
// scores, which is not an error.
func Load(path string) (Scores, error) {
	var s Scores
	data, err := os.ReadFile(path) //nolint:gosec // the path is the player's own choice
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("reading the scores: %w", err)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Scores{}, fmt.Errorf("reading the scores in %s: %w", path, err)
	}
	// A file from before the table was kept has only the high score, and a
	// file edited by hand may be out of order or too long.
	if len(s.Table) == 0 && s.High > 0 {
		s.Table = []Entry{{Score: s.High}}
	}
	slices.SortStableFunc(s.Table, func(a, b Entry) int { return cmp.Compare(b.Score, a.Score) })
	s.Table = s.Table[:min(len(s.Table), TableSize)]
	return s, nil
}

// Save writes the scores to path, creating its directory if need be. It
// writes a new file and renames it into place, so a crash can't leave half
// a file behind.
func Save(path string, s Scores) error {
	data, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encoding the scores: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return fmt.Errorf("saving the scores: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), filePerm); err != nil {
		return fmt.Errorf("saving the scores: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("saving the scores: %w", err)
	}
	return nil
}

// Stats are a player's totals over every round.
type Stats struct {
	// Rounds is how many rounds had at least one word found.
	Rounds int `json:"rounds,omitempty"`
	// Words and Pangrams are how many were found; a pangram is also a word.
	Words    int `json:"words,omitempty"`
	Pangrams int `json:"pangrams,omitempty"`
	// Longest is the longest word found, and the first of that length.
	Longest string `json:"longest,omitempty"`
}

// Count adds a word that scored. first is whether it is the first of its
// round, and so starts a round worth counting.
func (s *Stats) Count(word string, pangram, first bool) {
	s.Words++
	if pangram {
		s.Pangrams++
	}
	if first {
		s.Rounds++
	}
	if len(word) > len(s.Longest) {
		s.Longest = word
	}
}
