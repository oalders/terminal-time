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
		// Thresholds round up, so 5% of 7 points needs 1 point, not 0.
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
	if got := RankThreshold(0, 74); got != 0 {
		t.Errorf("first rank needs %d points, want 0", got)
	}
	if got := RankThreshold(1, 74); got != 4 { // 5% of 74 is 3.7
		t.Errorf("second rank needs %d of 74 points, want 4", got)
	}
	if got := RankThreshold(last, 74); got != 74 {
		t.Errorf("top rank needs %d of 74 points, want all 74", got)
	}
}

func TestRankUp(t *testing.T) {
	t.Parallel()
	// MaxScore is 4 + 4 + 31 + 35 = 74.
	g := New([]rune("tablexyzio"), dictionary.New("tile", "toil", "zizz", "zizzy"))
	ladder := Ranks()
	if g.Rank() != ladder[0] {
		t.Errorf("rank = %v at the start, want %v", g.Rank(), ladder[0])
	}
	if next, need, ok := g.NextRank(); !ok || next != ladder[1] || need != 4 {
		t.Errorf("NextRank = %v, %d, %v at the start; want %v, 4", next, need, ok, ladder[1])
	}

	steps := []struct {
		word   string
		rankUp bool
		rank   int
	}{
		{"tile", true, 1},  // 4 points reaches 5%
		{"toil", false, 1}, // 8 is short of 12%, which needs 9
		{"toil", false, 1}, // already found
		{"zizz", true, 5},  // 39 skips past several ranks to 50%
		{"zizzy", true, len(ladder) - 1},
	}
	for _, s := range steps {
		r := g.Submit(s.word)
		if r.RankUp != s.rankUp || g.Rank() != ladder[s.rank] {
			t.Errorf("%s: RankUp = %v, rank = %v; want %v, %v", s.word, r.RankUp, g.Rank(), s.rankUp, ladder[s.rank])
		}
		if s.word == "toil" && r.Outcome == Accepted {
			if next, need, ok := g.NextRank(); !ok || next != ladder[2] || need != 1 {
				t.Errorf("NextRank = %v, %d, %v at 8 points; want %v, 1", next, need, ok, ladder[2])
			}
		}
	}
	if _, _, ok := g.NextRank(); ok {
		t.Error("there should be no next rank once every point is scored")
	}
}

func TestRankWithNothingToScore(t *testing.T) {
	t.Parallel()
	g := New([]rune("tablexyzio"), dictionary.New())
	if g.Rank() != Ranks()[0] {
		t.Errorf("rank = %v, want the first rank", g.Rank())
	}
	if _, _, ok := g.NextRank(); ok {
		t.Error("a round with nothing to score has no next rank")
	}
}
