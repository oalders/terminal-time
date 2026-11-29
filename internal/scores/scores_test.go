package scores_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/oalders/terminal-time/internal/scores"
)

func TestSaveThenLoad(t *testing.T) {
	t.Parallel()
	// Save must create the directory.
	path := filepath.Join(t.TempDir(), "state", "scores.json")
	want := scores.Scores{High: 120, Last: 45, Initials: "OLA", Table: []scores.Entry{{"OLA", 120}, {"BOB", 7}}}
	if err := scores.Save(path, want); err != nil {
		t.Fatalf("Save() = %v", err)
	}
	got, err := scores.Load(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, %v; want %+v", got, err, want)
	}

	want.High = 200
	if err = scores.Save(path, want); err != nil {
		t.Fatalf("second Save() = %v", err)
	}
	if got, err = scores.Load(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Load() after a second Save() = %+v, %v; want %+v", got, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Errorf("the directory holds %d files (%v), want only the scores", len(entries), err)
	}
}

func TestLoadWithoutAFile(t *testing.T) {
	t.Parallel()
	got, err := scores.Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || !reflect.DeepEqual(got, scores.Scores{}) {
		t.Errorf("Load() of a missing file = %+v, %v; want no scores and no error", got, err)
	}
}

func TestLoadOfABadFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "scores.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := scores.Load(path); err == nil || !reflect.DeepEqual(got, scores.Scores{}) {
		t.Errorf("Load() of a bad file = %+v, %v; want no scores and an error", got, err)
	}
}

func TestLoadTidiesTheTable(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		file string
		want []scores.Entry
	}{
		"a high score from before the table": {
			`{"high_score":30,"last_score":4}`,
			[]scores.Entry{{"", 30}},
		},
		"out of order and too long": {
			`{"table":[{"name":"A","score":1},{"name":"B","score":9},{"name":"C","score":5},` +
				`{"name":"D","score":7},{"name":"E","score":3},{"name":"F","score":8}]}`,
			[]scores.Entry{{"B", 9}, {"F", 8}, {"D", 7}, {"C", 5}, {"E", 3}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "scores.json")
			if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := scores.Load(path); err != nil || !reflect.DeepEqual(got.Table, tc.want) {
				t.Errorf("Load() table = %+v, %v; want %+v", got.Table, err, tc.want)
			}
		})
	}
}

func TestTable(t *testing.T) {
	t.Parallel()
	var s scores.Scores
	if _, ok := s.Add("NIL", 0); ok || len(s.Table) != 0 {
		t.Error("a round that scored nothing should not get in the table")
	}
	for _, score := range []int{50, 30, 40, 20, 10} {
		s.Add("OLD", score)
	}
	// A tie goes below the round it ties with.
	if place, ok := s.Place(40); !ok || place != 2 {
		t.Errorf("Place(40) = %d, %v; want 2, true", place, ok)
	}
	if place, ok := s.Add("NEW", 45); !ok || place != 1 {
		t.Errorf("Add(45) = %d, %v; want 1, true", place, ok)
	}
	want := []scores.Entry{{"OLD", 50}, {"NEW", 45}, {"OLD", 40}, {"OLD", 30}, {"OLD", 20}}
	if !reflect.DeepEqual(s.Table, want) {
		t.Errorf("table = %+v, want %+v", s.Table, want)
	}
	if _, ok := s.Add("LOW", 20); ok || !reflect.DeepEqual(s.Table, want) {
		t.Errorf("a round that ties with the last should not get in, table = %+v", s.Table)
	}
}

func TestSaveFailure(t *testing.T) {
	t.Parallel()
	// A file where the directory should be.
	dir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := scores.Save(filepath.Join(dir, "scores.json"), scores.Scores{High: 1}); err == nil {
		t.Error("Save() under a file = nil, want an error")
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/state")
	if got, err := scores.DefaultPath(); err != nil || got != filepath.Join("/state", "terminal-time", "scores.json") {
		t.Errorf("DefaultPath() with XDG_STATE_HOME = %q, %v", got, err)
	}
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "/home/player")
	want := filepath.Join("/home/player", ".local", "state", "terminal-time", "scores.json")
	if got, err := scores.DefaultPath(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("DefaultPath() = %q, %v; want %q", got, err, want)
	}
}

func TestStatsCount(t *testing.T) {
	t.Parallel()
	var s scores.Stats
	s.Count("table", false, true)
	s.Count("nightmare", true, false)
	s.Count("bleat", false, false)
	// A word as long as the longest doesn't replace it.
	s.Count("copyright", true, true)
	if want := (scores.Stats{Rounds: 2, Words: 4, Pangrams: 2, Longest: "nightmare"}); s != want {
		t.Errorf("stats = %+v, want %+v", s, want)
	}
}
