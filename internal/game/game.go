// Package game holds the rules and the state of one round, independent of
// how it is displayed.
package game

import (
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/oalders/terminal-time/internal/dictionary"
)

const (
	// LetterCount is the number of letters dealt for a round.
	LetterCount = 9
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
	// dealTries is how many sets of letters Deal picks the smallest round
	// from. Each costs a pass over the dictionary.
	dealTries = 8
	// dailyStream is the second half of the seed of a daily deal. Changing it
	// changes every day's letters.
	dailyStream = 9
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
func RandomLetters(size int) []rune { return randomLetters(size, global{}) }

func randomLetters(size int, src source) []rune {
	vowels := []rune("aeiou")
	consonants := []rune("bcdfghjklmnpqrstvwxyz")
	numVowels := size / lettersPerVowel

	letters := make([]rune, 0, size)
	used := make(map[rune]bool)
	for len(letters) < numVowels {
		letter := vowels[src.IntN(len(vowels))]
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}
	for len(letters) < size {
		letter := consonants[src.IntN(len(consonants))]
		if letter == 'q' && !used['u'] {
			continue
		}
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}
	// From 3 letters up, at least one is a vowel, and no vowel is rare, so
	// there is a letter that isn't rare to put first.
	return centreFirst(letters, src)
}

// Deal deals size distinct letters that are sure to make a pangram: the
// letters of a word in dict that has exactly size different ones, picked at
// random. The first is the centre letter, and it isn't one of rareLetters
// unless they all are. Without such a word, Deal falls back to
// RandomLetters, and the round has no pangram.
//
// Letters that make a pangram are common ones, which make far more words
// than random letters do: hundreds, often over a thousand. A rank is a
// share of them all, so Deal tries the letters of dealTries words and keeps
// the ones with the fewest answers.
func Deal(dict dictionary.Dictionary, size int) []rune { return deal(dict, size, global{}) }

// DealDaily deals as Deal does, but the letters depend only on the date of
// day, in its own time zone, and on dict: everyone with the same word list
// gets the same letters, in the same order, all day.
func DealDaily(dict dictionary.Dictionary, size int, day time.Time) []rune {
	year, month, date := day.Date()
	seed := uint64(year*10000 + int(month)*100 + date)                //nolint:gosec // yyyymmdd, never negative.
	return deal(dict, size, rand.New(rand.NewPCG(seed, dailyStream))) //nolint:gosec // Not security sensitive.
}

// source is the random numbers a deal draws on.
type source interface {
	IntN(n int) int
	Shuffle(n int, swap func(i, j int))
}

// global is the source that is seeded differently on every run.
type global struct{}

func (global) IntN(n int) int { return rand.IntN(n) } //nolint:gosec // Not security sensitive.

func (global) Shuffle(n int, swap func(i, j int)) { rand.Shuffle(n, swap) } //nolint:gosec // Not security sensitive.

func deal(dict dictionary.Dictionary, size int, src source) []rune {
	var words []string
	for word := range dict {
		if len(distinctLetters(word)) == size {
			words = append(words, word)
		}
	}
	if len(words) == 0 {
		return randomLetters(size, src)
	}
	// A map has no order, and a seeded source must pick the same words.
	slices.Sort(words)
	var letters []rune
	fewest := 0
	for range dealTries {
		tried := distinctLetters(words[src.IntN(len(words))])
		if n := len(New(tried, dict).answers); letters == nil || n < fewest {
			letters, fewest = tried, n
		}
	}
	return centreFirst(letters, src)
}

// distinctLetters returns the different letters of word, in order.
func distinctLetters(word string) []rune {
	var letters []rune
	for _, r := range word {
		if !slices.Contains(letters, r) {
			letters = append(letters, r)
		}
	}
	return letters
}

// centreFirst shuffles letters and then puts one that isn't rare first, if
// there is one, to be the centre letter.
func centreFirst(letters []rune, src source) []rune {
	src.Shuffle(len(letters), func(i, j int) {
		letters[i], letters[j] = letters[j], letters[i]
	})
	for i, r := range letters {
		if !strings.ContainsRune(rareLetters, r) {
			letters[0], letters[i] = letters[i], letters[0]
			break
		}
	}
	return letters
}
