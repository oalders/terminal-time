// Package game holds the rules and the state of one round, independent of
// how it is displayed.
package game

import (
	"math/rand/v2"
	"slices"
	"sort"
	"strings"

	"github.com/oalders/terminal-time/internal/dictionary"
)

const (
	// LetterCount is the number of letters dealt for a round.
	LetterCount = 10
	// MinWordLength is the shortest word that can be played.
	MinWordLength = 4
	// PangramBonus is added to the score of a pangram, a word that uses every
	// one of the round's letters at least once.
	PangramBonus = 10
	// CentreBonus is added to the score of a word that uses the centre
	// letter. Using it is optional. Every pangram uses it, so a pangram
	// scores both bonuses.
	CentreBonus = 2

	lettersPerVowel = 3
	// rareLetters start few words, so RandomLetters doesn't make one of
	// them the centre letter.
	rareLetters = "jqxz"
)

// letterWeights holds Scrabble-style letter values used for scoring.
//
//nolint:mnd // A lookup table of letter values.
var letterWeights = map[rune]int{
	'a': 1, 'b': 3, 'c': 3, 'd': 2, 'e': 1,
	'f': 4, 'g': 2, 'h': 4, 'i': 1, 'j': 8,
	'k': 5, 'l': 1, 'm': 3, 'n': 1, 'o': 1,
	'p': 3, 'q': 10, 'r': 1, 's': 1, 't': 1,
	'u': 1, 'v': 4, 'w': 4, 'x': 8, 'y': 4,
	'z': 10,
}

// Outcome describes what happened to a submitted word.
type Outcome int

const (
	// Accepted means the word scored.
	Accepted Outcome = iota
	// AlreadyFound means the word was played earlier this round.
	AlreadyFound
	// NotAWord means the word isn't in the dictionary or can't be made from
	// the letters.
	NotAWord
	// TooShort means the word has fewer than MinWordLength letters.
	TooShort
)

// Result reports the outcome of a submitted word.
type Result struct {
	Word    string
	Outcome Outcome
	// Points includes CentreBonus and PangramBonus where they apply.
	Points int
	// Centre is set when an Accepted word uses the centre letter.
	Centre bool
	// Pangram is set when an Accepted word uses every letter.
	Pangram bool
	// RankUp is set when an Accepted word lifts the score to a higher Rank.
	RankUp bool
}

// Game is one round: a set of letters and the words found so far.
type Game struct {
	letters       []rune
	centre        rune
	letterSet     map[rune]struct{}
	dict          dictionary.Dictionary
	found         map[string]int
	score         int
	answers       []string
	pangrams      int
	foundPangrams int
	maxScore      int
}

// New starts a round with the given letters, the first of which is the
// centre letter. It works out every answer the dictionary allows for them,
// so the maximum score is known up front.
func New(letters []rune, dict dictionary.Dictionary) *Game {
	g := &Game{
		letters:   slices.Clone(letters),
		letterSet: make(map[rune]struct{}, len(letters)),
		dict:      dict,
		found:     make(map[string]int),
	}
	if len(letters) > 0 {
		g.centre = letters[0]
	}
	for _, r := range letters {
		g.letterSet[r] = struct{}{}
	}
	for word := range dict {
		if g.CanForm(word) {
			g.answers = append(g.answers, word)
			g.maxScore += g.WordScore(word)
			if g.IsPangram(word) {
				g.pangrams++
			}
		}
	}
	sort.Strings(g.answers)
	return g
}

// Letters returns the round's letters in their current order. The centre
// letter is always first.
func (g *Game) Letters() []rune { return slices.Clone(g.letters) }

// Centre returns the centre letter, or 0 in a round without letters.
func (g *Game) Centre() rune { return g.centre }

// HasLetter reports whether r is one of the round's letters.
func (g *Game) HasLetter(r rune) bool {
	_, ok := g.letterSet[r]
	return ok
}

// Shuffle reorders the letters, keeping the centre letter first.
func (g *Game) Shuffle() {
	if len(g.letters) == 0 {
		return
	}
	rest := g.letters[1:]
	rand.Shuffle(len(rest), func(i, j int) {
		rest[i], rest[j] = rest[j], rest[i]
	})
}

// CanForm reports whether word is long enough and uses only the round's
// letters. Letters can be reused within a word, as in Spelling Bee, so this
// checks membership, not counts.
func (g *Game) CanForm(word string) bool {
	if len(word) < MinWordLength {
		return false
	}
	for _, r := range word {
		if !g.HasLetter(r) {
			return false
		}
	}
	return true
}

// Submit plays a word and reports its Outcome. A word scores once; playing it
// again scores nothing.
func (g *Game) Submit(word string) Result {
	if len(word) < MinWordLength {
		return Result{Word: word, Outcome: TooShort}
	}
	if _, ok := g.found[word]; ok {
		return Result{Word: word, Outcome: AlreadyFound}
	}
	if !g.CanForm(word) || !g.dict.Contains(word) {
		return Result{Word: word, Outcome: NotAWord}
	}
	rankBefore := RankIndex(g.score, g.maxScore)
	points := g.WordScore(word)
	pangram := g.IsPangram(word)
	centre := g.UsesCentre(word)
	g.found[word] = points
	g.score += points
	if pangram {
		g.foundPangrams++
	}
	return Result{
		Word: word, Outcome: Accepted, Points: points, Pangram: pangram, Centre: centre,
		RankUp: RankIndex(g.score, g.maxScore) > rankBefore,
	}
}

// IsPangram reports whether word can be formed and uses every one of the
// round's letters at least once. With reuse allowed, that is set coverage.
func (g *Game) IsPangram(word string) bool {
	if !g.CanForm(word) {
		return false
	}
	seen := make(map[rune]struct{}, len(g.letterSet))
	for _, r := range word {
		seen[r] = struct{}{}
	}
	return len(seen) == len(g.letterSet)
}

// UsesCentre reports whether word can be formed and uses the centre letter.
func (g *Game) UsesCentre(word string) bool {
	return g.CanForm(word) && strings.ContainsRune(word, g.centre)
}

// WordScore is what word scores in this round: its letter values, plus
// CentreBonus if it uses the centre letter and PangramBonus if it is a
// pangram. A pangram uses every letter, so it gets both. It doesn't check
// the dictionary.
func (g *Game) WordScore(word string) int {
	points := Score(word)
	if g.UsesCentre(word) {
		points += CentreBonus
	}
	if g.IsPangram(word) {
		points += PangramBonus
	}
	return points
}

// PangramCount returns how many answers are pangrams. It can be 0.
func (g *Game) PangramCount() int { return g.pangrams }

// FoundPangramCount returns how many pangrams have been scored.
func (g *Game) FoundPangramCount() int { return g.foundPangrams }

// Found returns the words scored so far, sorted.
func (g *Game) Found() []string {
	words := make([]string, 0, len(g.found))
	for w := range g.found {
		words = append(words, w)
	}
	sort.Strings(words)
	return words
}

// Points returns what a found word scored, or 0 if it hasn't been found.
func (g *Game) Points(word string) int { return g.found[word] }

// Score returns the round's total so far.
func (g *Game) Score() int { return g.score }

// MaxScore returns the total for finding every answer.
func (g *Game) MaxScore() int { return g.maxScore }

// Answers returns every word that can be made from the letters, sorted.
func (g *Game) Answers() []string { return slices.Clone(g.answers) }

// Missed returns the answers not found yet, sorted.
func (g *Game) Missed() []string {
	var missed []string
	for _, w := range g.answers {
		if _, ok := g.found[w]; !ok {
			missed = append(missed, w)
		}
	}
	return missed
}

// FoundCount returns how many words have been scored.
func (g *Game) FoundCount() int { return len(g.found) }

// AnswerCount returns how many words can be made from the letters.
func (g *Game) AnswerCount() int { return len(g.answers) }

// Score returns the sum of a word's letter values.
func Score(word string) int {
	total := 0
	for _, r := range word {
		total += letterWeights[r]
	}
	return total
}

// RandomLetters deals size distinct letters: about a third vowels, the rest
// consonants, with q only when u is also dealt. The first is the centre
// letter. From 3 letters up it is never one of rareLetters, so its bonus is
// within reach.
func RandomLetters(size int) []rune {
	vowels := []rune("aeiou")
	consonants := []rune("bcdfghjklmnpqrstvwxyz")
	numVowels := size / lettersPerVowel

	letters := make([]rune, 0, size)
	used := make(map[rune]bool)
	for len(letters) < numVowels {
		letter := vowels[rand.IntN(len(vowels))] //nolint:gosec // Not security sensitive.
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}
	for len(letters) < size {
		letter := consonants[rand.IntN(len(consonants))] //nolint:gosec // Not security sensitive.
		if letter == 'q' && !used['u'] {
			continue
		}
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}
	rand.Shuffle(len(letters), func(i, j int) {
		letters[i], letters[j] = letters[j], letters[i]
	})
	// From 3 letters up, at least one is a vowel, and no vowel is rare, so
	// there is a letter that isn't rare to put first.
	for i, r := range letters {
		if !strings.ContainsRune(rareLetters, r) {
			letters[0], letters[i] = letters[i], letters[0]
			break
		}
	}
	return letters
}
