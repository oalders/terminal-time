package main

import (
	"bufio"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const letterGroup = 10

type model struct {
	dictionary  *map[string]struct{}
	letters     []rune
	input       string
	latestWord  string
	latestScore int
	score       int
	weight      map[rune]int
	words       map[string]struct{}
}

func initialModel() *model {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	letters := randomLetters(letterGroup, r)

	dictionary, err := loadDictionary()
	if err != nil {
		fmt.Printf("Error: %v", err) //nolint:forbidigo
		os.Exit(1)
	}

	return &model{
		dictionary:  dictionary,
		latestScore: 0,
		latestWord:  "",
		letters:     letters,
		input:       "",
		score:       0,
		weight: map[rune]int{
			'a': 1, 'b': 3, 'c': 3, 'd': 2, 'e': 1,
			'f': 4, 'g': 2, 'h': 4, 'i': 1, 'j': 8,
			'k': 5, 'l': 1, 'm': 3, 'n': 1, 'o': 1,
			'p': 3, 'q': 10, 'r': 1, 's': 1, 't': 1,
			'u': 1, 'v': 4, 'w': 4, 'x': 8, 'y': 4,
			'z': 10,
		},
		words: make(map[string]struct{}),
	}
}

func randomLetters(size int, r *rand.Rand) []rune {
	vowels := []rune("aeiou")
	consonants := []rune("bcdfghjklmnpqrstvwxyz")

	numVowels := size / 3
	// numConsonants := n - numVowels

	letters := make([]rune, 0, size) // Changed from make([]rune, size)
	used := make(map[rune]bool)

	for len(letters) < numVowels {
		letter := vowels[r.Intn(len(vowels))]
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}
	for len(letters) < size {
		letter := consonants[r.Intn(len(consonants))]
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}

	r.Shuffle(len(letters), func(i, j int) {
		letters[i], letters[j] = letters[j], letters[i]
	})

	return letters
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			if len(m.input) > 2 {
				m.isValidWord(m.input)
				m.input = ""
			}
		case "backspace":
			if len(m.input) > 0 {
				m.input = m.input[:len(m.input)-1]
			}
		case "ctrl+r":
			m.letters = randomLetters(letterGroup, rand.New(rand.NewSource(time.Now().UnixNano())))
			m.input = ""
		case "ctrl+s":
			rand.Shuffle(len(m.letters), func(i, j int) {
				m.letters[i], m.letters[j] = m.letters[j], m.letters[i]
			})
		case "ctrl+c":
			return m, tea.Quit
		default:
			if len(msg.String()) == 1 && strings.ContainsRune(string(m.letters), rune(msg.String()[0])) {
				m.input += msg.String()
			}
		}
	}

	return m, nil
}

func (m model) View() string {
	width := 78

	style := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FAFAFA")).
		Background(lipgloss.Color("#7D56F4")).
		PaddingTop(2).
		PaddingLeft(4).
		Width(width)

	lettersWithSpaces := strings.Join(strings.Split(string(m.letters), ""), " ")

	scoreboard := style.Render(fmt.Sprintf(
		`Letters: %s


Previous word: %s (%d)
Total score: %d

Press:
* enter to submit
* backspace to delete a character
* ctrl-s to shuffle the letters
* ctrl-r to get new letters
`,
		lettersWithSpaces,
		m.latestWord,
		m.latestScore,
		m.score,
	))

	scoreboard = style.Render(scoreboard)

	bottomStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color("#000000")).
		PaddingTop(2).
		PaddingLeft(4).
		PaddingBottom(6).
		Width(width)

	// block := lipgloss.PlaceHorizontal(width, lipgloss.Center, style.Render(m.input))
	return lipgloss.JoinVertical(lipgloss.Bottom, scoreboard, bottomStyle.Render(m.input))
}

func main() {
	p := tea.NewProgram(initialModel())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v", err) //nolint:forbidigo
		os.Exit(1)
	}
}

func loadDictionary() (*map[string]struct{}, error) {
	dictionary := make(map[string]struct{})
	file, err := os.Open("/usr/share/dict/words")
	if err != nil {
		fmt.Printf("Error loading dictionary: %v", err) //nolint:forbidigo
		os.Exit(1)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		word := strings.ToLower(strings.TrimSpace(scanner.Text()))
		if isAlpha(word) {
			dictionary[word] = struct{}{}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, errors.Join(err, fmt.Errorf("scanning dict file"))
	}
	return &dictionary, nil
}

func (m *model) isValidWord(word string) bool {
	if _, alreadyScored := m.words[word]; alreadyScored {
		return false
	}
	_, exists := (*m.dictionary)[strings.TrimSpace(word)]
	m.latestScore = 0
	// we don't ever want to score a guess twice (right or wrong)
	m.words[word] = struct{}{}
	if exists {
		for _, v := range word {
			m.latestScore += m.weight[v]
		}
	} else {
		m.latestScore = -10
	}
	m.score += m.latestScore
	m.latestWord = word
	return exists
}

func isAlpha(word string) bool {
	for _, r := range word {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}
