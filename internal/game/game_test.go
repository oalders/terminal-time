package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/oalders/terminal-time/internal/dictionary"
)

func TestCanForm(t *testing.T) {
	t.Parallel()
	g := New([]rune("abelt"), dictionary.New())

	tests := []struct {
		word string
		want bool
	}{
		{"table", true},
		{"babble", true}, // letters can be reused
		{"bat", false},   // shorter than MinWordLength
		{"tables", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := g.CanForm(tc.word); got != tc.want {
			t.Errorf("CanForm(%q) = %v, want %v", tc.word, got, tc.want)
		}
	}
}

func TestNewFindsAnswers(t *testing.T) {
	t.Parallel()
	g := New([]rune("xtableyzio"), dictionary.New("table", "babble", "bat", "zebra"))

	// zebra needs an r and bat is too short.
	if want := []string{"babble", "table"}; !slices.Equal(g.Answers(), want) {
		t.Errorf("Answers = %v, want %v", g.Answers(), want)
	}
	if want := Score("table") + Score("babble"); g.MaxScore() != want {
		t.Errorf("MaxScore = %d, want %d", g.MaxScore(), want)
	}
}

func TestSubmit(t *testing.T) {
	t.Parallel()
	g := New([]rune("xtableyzio"), dictionary.New("table", "zebra"))

	if r := g.Submit("table"); r.Outcome != Accepted || r.Points != 7 || g.Score() != 7 {
		t.Errorf("table: %+v, score %d; want accepted for 7", r, g.Score())
	}
	if r := g.Submit("table"); r.Outcome != AlreadyFound || r.Points != 0 || g.Score() != 7 {
		t.Errorf("repeat: %+v, score %d; want already found for 0", r, g.Score())
	}
	if r := g.Submit("bleat"); r.Outcome != NotAWord || g.Score() != 7 {
		t.Errorf("bleat: %+v, score %d; want not a word", r, g.Score())
	}
	// zebra is in the dictionary but needs an r.
	if r := g.Submit("zebra"); r.Outcome != NotAWord {
		t.Errorf("zebra: %+v; want not a word", r)
	}
	for _, word := range []string{"tab", ""} {
		if r := g.Submit(word); r.Outcome != TooShort || r.Points != 0 || g.Score() != 7 {
			t.Errorf("%q: %+v, score %d; want too short", word, r, g.Score())
		}
	}
	if !slices.Equal(g.Found(), []string{"table"}) || g.Points("table") != 7 {
		t.Errorf("Found = %v, Points(table) = %d", g.Found(), g.Points("table"))
	}
}

func TestShuffleKeepsLetters(t *testing.T) {
	t.Parallel()
	g := New([]rune("xtableyzio"), dictionary.New())
	g.Shuffle()
	if got := slices.Sorted(slices.Values(g.Letters())); string(got) != "abeilotxyz" {
		t.Errorf("letters after shuffle = %q", string(got))
	}
}

func TestScore(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]int{
		"area":       4,  // the lowest a playable word can score: four 1-point letters
		"quiz":       22, // 10 + 1 + 1 + 10
		"jazz":       29, // 8 + 1 + 10 + 10
		"nightmares": 16, // longer words add every letter
		"aaaa":       4,  // a reused letter counts each time
	} {
		if got := Score(word); got != want {
			t.Errorf("Score(%q) = %d, want %d", word, got, want)
		}
	}
}

func TestRandomLetters(t *testing.T) {
	t.Parallel()
	for range 500 {
		letters := RandomLetters(LetterCount)
		if len(letters) != LetterCount {
			t.Fatalf("got %d letters, want %d", len(letters), LetterCount)
		}

		seen := make(map[rune]bool)
		vowels := 0
		for _, r := range letters {
			if seen[r] {
				t.Fatalf("letter %q repeated in %q", r, string(letters))
			}
			seen[r] = true
			if strings.ContainsRune("aeiou", r) {
				vowels++
			}
		}
		if want := LetterCount / lettersPerVowel; vowels != want {
			t.Fatalf("got %d vowels in %q, want %d", vowels, string(letters), want)
		}
		if seen['q'] && !seen['u'] {
			t.Fatalf("got q without u in %q", string(letters))
		}
	}
}

func TestPangram(t *testing.T) {
	t.Parallel()
	g := New([]rune("hnigtmares"), dictionary.New("nightmares", "nightmare", "smearing"))

	tests := []struct {
		word string
		want bool
	}{
		{"nightmares", true},
		{"nightmarishes", true}, // letters can be reused
		{"nightmare", false},    // no s
		{"smearing", false},
		{"nightmaresx", false}, // x isn't one of the letters
		{"", false},
	}
	for _, tc := range tests {
		if got := g.IsPangram(tc.word); got != tc.want {
			t.Errorf("IsPangram(%q) = %v, want %v", tc.word, got, tc.want)
		}
	}

	if g.PangramCount() != 1 {
		t.Errorf("PangramCount = %d, want 1", g.PangramCount())
	}
	// The centre letter is h, so smearing alone misses its bonus. A pangram
	// uses every letter, the centre included, so it gets both bonuses.
	want := Score("nightmares") + PangramBonus + CentreBonus +
		Score("nightmare") + CentreBonus + Score("smearing")
	if g.MaxScore() != want {
		t.Errorf("MaxScore = %d, want %d with the bonuses", g.MaxScore(), want)
	}

	if r := g.Submit("smearing"); r.Pangram || r.Points != Score("smearing") {
		t.Errorf("smearing: %+v, want a plain word", r)
	}
	if g.FoundPangramCount() != 0 {
		t.Errorf("FoundPangramCount = %d before the pangram, want 0", g.FoundPangramCount())
	}
	r := g.Submit("nightmares")
	if !r.Pangram || !r.Centre || r.Outcome != Accepted || r.Points != Score("nightmares")+PangramBonus+CentreBonus {
		t.Errorf("nightmares: %+v, want a pangram with both bonuses", r)
	}
	if g.Points("nightmares") != r.Points || g.Score() != Score("smearing")+r.Points {
		t.Errorf("Points = %d, Score = %d; want the bonus counted", g.Points("nightmares"), g.Score())
	}
	if g.FoundPangramCount() != 1 {
		t.Errorf("FoundPangramCount = %d, want 1", g.FoundPangramCount())
	}
	if r := g.Submit("nightmares"); r.Pangram || r.Points != 0 {
		t.Errorf("repeat: %+v, a repeat earns no bonus", r)
	}
}

func TestNoPangrams(t *testing.T) {
	t.Parallel()
	g := New([]rune("xtableyzio"), dictionary.New("table"))
	if g.PangramCount() != 0 || g.MaxScore() != Score("table") {
		t.Errorf("PangramCount = %d, MaxScore = %d; want no pangrams and no bonus", g.PangramCount(), g.MaxScore())
	}
	if r := g.Submit("table"); r.Pangram || r.Points != Score("table") || g.FoundPangramCount() != 0 {
		t.Errorf("table: %+v, FoundPangramCount = %d; want a plain word", r, g.FoundPangramCount())
	}
}

func TestMissed(t *testing.T) {
	t.Parallel()
	g := New([]rune("xtableyzio"), dictionary.New("table", "babble", "bloat", "zebra"))
	if want := []string{"babble", "bloat", "table"}; !slices.Equal(g.Missed(), want) {
		t.Errorf("Missed = %v before any word, want every answer %v", g.Missed(), want)
	}
	g.Submit("bloat")
	g.Submit("zebra") // not an answer, so it changes nothing
	if want := []string{"babble", "table"}; !slices.Equal(g.Missed(), want) {
		t.Errorf("Missed = %v, want %v", g.Missed(), want)
	}
	g.Submit("babble")
	g.Submit("table")
	if got := g.Missed(); len(got) != 0 {
		t.Errorf("Missed = %v, want none once every answer is found", got)
	}
}

func TestCentreBonus(t *testing.T) {
	t.Parallel()
	g := New([]rune("tablexyzio"), dictionary.New("table", "able", "bloat"))
	if g.Centre() != 't' {
		t.Fatalf("Centre = %q, want the first letter", g.Centre())
	}
	// able has no t, so it scores no bonus but still counts.
	want := Score("table") + CentreBonus + Score("able") + Score("bloat") + CentreBonus
	if g.MaxScore() != want {
		t.Errorf("MaxScore = %d, want %d with the centre bonus", g.MaxScore(), want)
	}
	if r := g.Submit("able"); r.Outcome != Accepted || r.Centre || r.Points != Score("able") {
		t.Errorf("able: %+v, want accepted without the centre bonus", r)
	}
	if r := g.Submit("table"); r.Outcome != Accepted || !r.Centre || r.Points != Score("table")+CentreBonus {
		t.Errorf("table: %+v, want accepted with the centre bonus", r)
	}
	if g.Points("table") != Score("table")+CentreBonus || g.Score() != Score("able")+Score("table")+CentreBonus {
		t.Errorf("Points(table) = %d, Score = %d; want the bonus counted", g.Points("table"), g.Score())
	}
	if !g.UsesCentre("table") || g.UsesCentre("able") || g.UsesCentre("tatq") || g.UsesCentre("tat") {
		t.Error("UsesCentre should be true only for a playable word with a t")
	}
}

func TestShuffleKeepsCentre(t *testing.T) {
	t.Parallel()
	g := New([]rune("tablexyzio"), dictionary.New())
	for range 50 {
		g.Shuffle()
		if g.Letters()[0] != 't' || g.Centre() != 't' {
			t.Fatalf("after shuffle letters = %q, Centre = %q; want t kept first", string(g.Letters()), g.Centre())
		}
	}
}

func TestRandomCentreIsNotRare(t *testing.T) {
	t.Parallel()
	for range 500 {
		if letters := RandomLetters(LetterCount); strings.ContainsRune(rareLetters, letters[0]) {
			t.Fatalf("centre letter of %q is rare", string(letters))
		}
	}
}
