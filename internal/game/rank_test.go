package game

import (
	"strings"
	"testing"

	"github.com/oalders/terminal-time/internal/dictionary"
)

func TestRankLadder(t *testing.T) {
	t.Parallel()
	ladder := Ranks()
	if len(ladder) < 7 || len(ladder) > 8 {
		t.Errorf("got %d ranks, want 7 or 8", len(ladder))
	}
	if ladder[0].Percent != 0 || ladder[len(ladder)-1].Percent != 100 {
		t.Errorf("ladder runs from %d%% to %d%%, want 0%% to 100%%", ladder[0].Percent, ladder[len(ladder)-1].Percent)
	}
	seen := make(map[string]bool)
	for i, r := range ladder {
		if i > 0 && r.Percent <= ladder[i-1].Percent {
			t.Errorf("rank %q (%d%%) doesn't climb above %q", r.Name, r.Percent, ladder[i-1].Name)
		}
		if r.Name == "" || seen[r.Name] {
			t.Errorf("rank %d has an empty or repeated name %q", i, r.Name)
		}
		seen[r.Name] = true
		// The names are our own, not the NYT Spelling Bee's.
		for _, nyt := range []string{
			"Beginner", "Good Start", "Moving Up", "Good", "Solid", "Nice", "Great", "Amazing", "Genius", "Queen Bee",
		} {
			if strings.EqualFold(r.Name, nyt) {
				t.Errorf("rank %q is a Spelling Bee name", r.Name)
			}
		}
	}

	// Ranks returns a copy, so callers can't change the ladder.
	ladder[0].Name = "changed"
	if Ranks()[0].Name == "changed" {
		t.Error("changing what Ranks returned changed the ladder")
	}
}

func TestRankIndex(t *testing.T) {
	t.Parallel()
	last := len(Ranks()) - 1
	tests := []struct {
		score, maxScore, want int
	}{
		// With 100 points on offer the thresholds are the percentages.
		{0, 100, 0},
		{4, 100, 0},
		{5, 100, 1},
		{49, 100, 4},
		{50, 100, 5},
		{99, 100, last - 1},
		{100, 100, last},
		// Thresholds round up, so 5% and 12% of 7 points both need 1 point.
		{0, 7, 0},
		{1, 7, 2},
		{6, 7, last - 1},
		{7, 7, last},
		// Nothing to score: stay on the first rank.
		{0, 0, 0},
	}
	for _, tc := range tests {
		if got := RankIndex(tc.score, tc.maxScore); got != tc.want {
			t.Errorf("RankIndex(%d, %d) = %d, want %d", tc.score, tc.maxScore, got, tc.want)
		}
	}
}

func TestRankThreshold(t *testing.T) {
	t.Parallel()
	last := len(Ranks()) - 1
	if got := rankThreshold(0, 74); got != 0 {
		t.Errorf("first rank needs %d points, want 0", got)
	}
	if got := rankThreshold(1, 74); got != 4 { // 5% of 74 is 3.7
		t.Errorf("second rank needs %d of 74 points, want 4", got)
	}
	if got := rankThreshold(last, 74); got != 74 {
		t.Errorf("top rank needs %d of 74 points, want all 74", got)
	}
}

func TestRankUp(t *testing.T) {
	t.Parallel()
	// MaxScore is 4 + 4 + 31 + 35 = 74.
	g := New([]rune("xtableyzio"), dictionary.New("tile", "toil", "zizz", "zizzy"))
	ladder := Ranks()
	if g.Rank() != ladder[0] {
		t.Errorf("rank = %v at the start, want %v", g.Rank(), ladder[0])
	}
	if next, need, ok := g.NextRank(); !ok || next != ladder[1] || need != 4 {
		t.Errorf("NextRank = %v, %d, %v at the start; want %v, 4", next, need, ok, ladder[1])
	}

	// need is the points still wanted for the next rank, or -1 at the top.
	steps := []struct {
		word       string
		rankUp     bool
		rank, need int
	}{
		{"tile", true, 1, 5},  // 4 points reaches 5%; 12% needs 9
		{"toil", false, 1, 1}, // 8 is still short of 9
		{"toil", false, 1, 1}, // already found
		{"zizz", true, 5, 13}, // 39 skips past several ranks to 50%; 70% needs 52
		{"zizzy", true, len(ladder) - 1, -1},
	}
	for _, s := range steps {
		r := g.Submit(s.word)
		if r.RankUp != s.rankUp || g.Rank() != ladder[s.rank] {
			t.Errorf("%s: RankUp = %v, rank = %v; want %v, %v", s.word, r.RankUp, g.Rank(), s.rankUp, ladder[s.rank])
		}
		next, need, ok := g.NextRank()
		switch {
		case s.need < 0 && ok:
			t.Errorf("%s: NextRank = %v, want none at the top", s.word, next)
		case s.need >= 0 && (!ok || next != ladder[s.rank+1] || need != s.need):
			t.Errorf("%s: NextRank = %v, %d, %v; want %v, %d", s.word, next, need, ok, ladder[s.rank+1], s.need)
		}
	}
}

func TestRankWithNothingToScore(t *testing.T) {
	t.Parallel()
	g := New([]rune("xtableyzio"), dictionary.New())
	if g.Rank() != Ranks()[0] {
		t.Errorf("rank = %v, want the first rank", g.Rank())
	}
	if _, _, ok := g.NextRank(); ok {
		t.Error("a round with nothing to score has no next rank")
	}
}
