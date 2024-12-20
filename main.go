package main

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"sort"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

const (
	letterGroupSize = 10
	minWordSize     = 3
	helpTemplate    = `

You will be assigned a random collection of letters.

Use these letters to make English words.

Words must be at least %d characters long.

Press:

* backspace to delete a character
* enter to submit
* ctrl-s to shuffle the letters
* ctrl-n start a new game
	`
	splashTemplate = `
▗▄▄▄▖▗▄▄▄▖▗▄▄▖ ▗▖  ▗▖▗▄▄▄▖▗▖  ▗▖ ▗▄▖ ▗▖       ▗▄▄▄▖▗▄▄▄▖▗▖  ▗▖▗▄▄▄▖
  █  ▐▌   ▐▌ ▐▌▐▛▚▞▜▌  █  ▐▛▚▖▐▌▐▌ ▐▌▐▌         █    █  ▐▛▚▞▜▌▐▌
  █  ▐▛▀▀▘▐▛▀▚▖▐▌  ▐▌  █  ▐▌ ▝▜▌▐▛▀▜▌▐▌         █    █  ▐▌  ▐▌▐▛▀▀▘
  █  ▐▙▄▄▖▐▌ ▐▌▐▌  ▐▌▗▄█▄▖▐▌  ▐▌▐▌ ▐▌▐▙▄▄▖      █  ▗▄█▄▖▐▌  ▐▌▐▙▄▄▖
`

	confirmationPage = "confirmation"
	helpPage         = "help"
	mainPage         = "main"
	splashPage       = "splash"

	leftPadding      = 1
	scoreboardHeight = 30
	width            = 78
)

type model struct {
	dictionary     *map[string]struct{}
	letters        []rune
	input          string
	latestWord     string
	latestScore    int
	maximumMatches int
	maximumScore   int
	page           string
	reaction       string
	score          int
	weight         map[rune]int
	words          map[string]int
	confirm        *huh.Confirm
}

func (m *model) Reset() {
	m.input = ""
	m.latestWord = ""
	m.latestScore = 0
	m.page = mainPage
	m.letters = randomLetters(letterGroupSize)
	m.reaction = ""
	m.score = 0
	m.words = make(map[string]int)
	m.countDictionaryMatches()
}

func initialModel() *model {
	dictionary, err := loadDictionary()
	if err != nil {
		fmt.Printf("Error: %v", err) //nolint:forbidigo
		os.Exit(1)
	}

	m := model{
		dictionary: dictionary,
		weight: map[rune]int{
			'a': 1, 'b': 3, 'c': 3, 'd': 2, 'e': 1,
			'f': 4, 'g': 2, 'h': 4, 'i': 1, 'j': 8,
			'k': 5, 'l': 1, 'm': 3, 'n': 1, 'o': 1,
			'p': 3, 'q': 10, 'r': 1, 's': 1, 't': 1,
			'u': 1, 'v': 4, 'w': 4, 'x': 8, 'y': 4,
			'z': 10,
		},
	}
	m.Reset()
	m.page = splashPage
	return &m
}

func randomLetters(size int) []rune {
	vowels := []rune("aeiou")
	consonants := []rune("bcdfghjklmnpqrstvwxyz")

	numVowels := size / 3
	// numConsonants := n - numVowels

	letters := make([]rune, 0, size) // Changed from make([]rune, size)
	used := make(map[rune]bool)

	for len(letters) < numVowels {
		letter := vowels[rand.IntN(len(vowels))] //nolint:gosec
		if !used[letter] {
			letters = append(letters, letter)
			used[letter] = true
		}
	}
	for len(letters) < size {
		letter := consonants[rand.IntN(len(consonants))] //nolint:gosec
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

	return letters
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	switch m.page {
	case confirmationPage:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "y", "Y":
				m.Reset()
			case "n", "N":
				m.page = mainPage
				m.confirm = nil
			case "left", "right":
				m.confirm.Update(msg)
			}
		}
	case helpPage:
		if _, ok := msg.(tea.KeyMsg); ok {
			m.page = mainPage
		}
	case splashPage:
		if _, ok := msg.(tea.KeyMsg); ok {
			m.page = mainPage
		}
	default:
		if msg, ok := msg.(tea.KeyMsg); ok {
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
			case "ctrl+n":
				m.page = confirmationPage
				m.confirm = huh.NewConfirm().
					Title("Are you sure you want to start a new game? Your progress will be lost. (y/n)").
					Affirmative("Yes").
					Negative("No").
					Value(new(bool))
			case "ctrl+s":
				rand.Shuffle(len(m.letters), func(i, j int) {
					m.letters[i], m.letters[j] = m.letters[j], m.letters[i]
				})
			case "ctrl+h":
				m.page = helpPage
			case "ctrl+c":
				return m, tea.Quit
			default:
				if len(msg.String()) == 1 && strings.ContainsRune(string(m.letters), rune(msg.String()[0])) {
					m.input += msg.String()
				}
			}
		}
	}

	return m, nil
}

func (m model) View() string {
	scoreboardStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FAFAFA")).
		Background(lipgloss.Color("#7D56F4")).
		PaddingTop(0).
		PaddingLeft(leftPadding).
		PaddingBottom(0).
		Width(width).
		Height(scoreboardHeight)

	switch m.page {
	case helpPage:
		postfix := `
Press any letter key to exit this screen
`
		return scoreboardStyle.Render(
			fmt.Sprintf(helpTemplate, minWordSize),
			helpTemplate+postfix,
		)
	case confirmationPage:
		return lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder()).Render(m.confirm.View())
	case splashPage:
		postfix := `Press any letter key to begin your game`
		return scoreboardStyle.Render(splashTemplate + fmt.Sprintf(
			helpTemplate, minWordSize) + "\n" + postfix)
	}

	historyStyle := scoreboardStyle.Background(lipgloss.Color("#9B79F4"))

	inputStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color("#000000")).
		PaddingTop(0).
		PaddingLeft(leftPadding).
		PaddingBottom(0).
		Width(width * 2).
		Height(1)

	reactionStyle := lipgloss.NewStyle()
	// Foreground(lipgloss.Color("#000000")).
	// Background(lipgloss.Color("#FFFFFF"))

	spacedLetters := fmt.Sprintf(
		`
%s  %s  %s
%s     %s
%s     %s
%s  %s  %s
	`, convertRunesToStrings(m.letters)...,
	)
	previousWord := ""
	if m.latestWord != "" {
		previousWord = fmt.Sprintf(
			"Previous word: %s (%d) %s",
			m.latestWord,
			m.latestScore,
			reactionStyle.Render(m.reaction),
		)
	}
	scoreboard := scoreboardStyle.Render(fmt.Sprintf(
		`
Letters:
%s

%s

Words found: %d / %d
Total score: %d / %d

Press:

* ctrl+h for help
`,
		lipgloss.
			NewStyle().
			Background(lipgloss.Color("#9B79F4")).
			Foreground(lipgloss.Color("#FFFFFF")).
			Padding(2).
			Render(spacedLetters),
		previousWord,
		len(m.words),
		m.maximumMatches,
		m.score,
		m.maximumScore,
	))

	scoredWords := sortedKeys(m.words)
	scoreHistory := ""

	for _, word := range scoredWords {
		scoreHistory += fmt.Sprintf("%s (%d)\n", word, m.words[word])
	}
	history := historyStyle.Render("\n" + scoreHistory)
	height := int(math.Max(
		float64(lipgloss.Height(scoreboard)),
		float64(lipgloss.Height(history)),
	))

	// Join the two left and right panes together
	main := lipgloss.JoinHorizontal(
		lipgloss.Top,
		scoreboardStyle.PaddingLeft(0).Height(height).Render(scoreboard),
		historyStyle.PaddingLeft(0).Height(height).Render(history),
	)

	// Add an input bar to the top
	layout := lipgloss.JoinVertical(
		lipgloss.Center,
		inputStyle.PaddingTop(1).PaddingBottom(1).Width(lipgloss.Width(main)).Render(
			m.input,
		),
		main,
	)

	game := lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder()).Render(layout)

	return game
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
	m.latestWord = word
	if _, alreadyScored := m.words[word]; alreadyScored {
		m.reaction = "(╯°□°）╯︵ ┻━┻"
		m.latestScore = 0
		return false
	}
	_, exists := (*m.dictionary)[strings.TrimSpace(word)]
	m.latestScore = 0
	// we don't ever want to score a correct guess twice
	if exists {
		m.words[word] = m.scoreWord(word)
		m.reaction = "\\o/"
		m.latestScore = m.words[word]
	} else {
		m.reaction = "(✖╭╮✖)"
		m.latestScore = 0
	}
	m.score += m.latestScore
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

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func convertRunesToStrings(runes []rune) []interface{} {
	strs := make([]interface{}, len(runes))
	for i, r := range runes {
		strs[i] = string(r)
	}
	return strs
}

func (m *model) countDictionaryMatches() {
	lettersMap := make(map[rune]any)
	for _, letter := range m.letters {
		lettersMap[letter] = struct{}{}
	}

	for word := range *m.dictionary {
		if canFormWord(word, lettersMap) {
			m.maximumMatches++
			m.maximumScore += m.scoreWord(word)
		}
	}
}

func canFormWord(word string, lettersMap map[rune]any) bool {
	if len(word) < minWordSize {
		return false
	}
	for _, letter := range word {
		if _, ok := lettersMap[letter]; !ok {
			return false
		}
	}
	return true
}

func (m *model) scoreWord(word string) int {
	score := 0
	for _, v := range word {
		score += m.weight[v]
	}
	return score
}
