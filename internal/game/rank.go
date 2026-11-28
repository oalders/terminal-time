package game

import "slices"

// Rank is a step on the ladder a round's score climbs.
type Rank struct {
	Name string
	// Percent is the share of MaxScore, from 0 to 100, needed to reach it.
	Percent int
}

const fullPercent = 100

// ranks is the ladder, lowest first. The first needs no points and the last
// needs every point.
var ranks = []Rank{
	{"Cold Boot", 0},
	{"Blinking Cursor", 5},
	{"Tab Completer", 12},
	{"Pipe Fitter", 22},
	{"Cron Jockey", 35},
	{"Daemon Wrangler", 50},
	{"Epoch Keeper", 70},
	{"Root of All Time", fullPercent},
}

// Ranks returns the ladder, lowest first.
func Ranks() []Rank { return slices.Clone(ranks) }

// rankThreshold returns the points needed for rank i when maxScore points are
// on offer, rounding up so that a rank is never reached early.
func rankThreshold(i, maxScore int) int {
	return (ranks[i].Percent*maxScore + fullPercent - 1) / fullPercent
}

// RankIndex returns the index in Ranks of the highest rank score reaches. A
// round with nothing to score stays on the first rank.
func RankIndex(score, maxScore int) int {
	if maxScore <= 0 {
		return 0
	}
	i := 0
	for j := range ranks {
		if score >= rankThreshold(j, maxScore) {
			i = j
		}
	}
	return i
}

// Rank returns the rank the round's score has reached.
func (g *Game) Rank() Rank { return ranks[RankIndex(g.score, g.maxScore)] }

// NextRank returns the next rank up and the points still needed for it. ok is
// false on the top rank, and in a round with nothing to score.
func (g *Game) NextRank() (Rank, int, bool) {
	i := RankIndex(g.score, g.maxScore)
	if g.maxScore <= 0 || i == len(ranks)-1 {
		return Rank{}, 0, false
	}
	return ranks[i+1], rankThreshold(i+1, g.maxScore) - g.score, true
}
