package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

const (
	letterGroupSize = 10
	minWordSize     = 4
	helpTemplate    = `

You will be assigned a random collection of letters.

Use these letters to make English words.

Words must be at least %d characters long.

Press:

* backspace - delete a character
* enter - submit
* ctrl-s - shuffle the letters
* ctrl-n - start a new game
* ctrl-q - quit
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

	leftPadding = 1
	minHeight   = 40
	width       = 78

	inputWidth        = 15
	progressBarMargin = 4
	scoreColumnWidth  = 5
	lettersPerVowel   = 3
	wordColumnWidth   = 20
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

type model struct {
	dictionary *map[string]struct{}
	err        error
	game       game
	input      string
	page       string
	weight     map[rune]int
	confirm    *huh.Confirm
}

// dictionaryLoadedMsg reports the result of loading the dictionary.
type dictionaryLoadedMsg struct {
	dictionary *map[string]struct{}
	err        error
}

type game struct {
	historyTable   table.Model
	latestScore    int
	latestWord     string
	letters        []rune
	maximumMatches int
	maximumScore   int
	progress       progress.Model
	reaction       string
	score          int
	words          map[string]int
}

var leftStyle = lipgloss.NewStyle().
	Bold(true).
	Foreground(lipgloss.Color("#FAFAFA")).
	Background(lipgloss.Color("#7D56F4")).
	PaddingTop(0).
	PaddingLeft(leftPadding).
	PaddingBottom(0).
	Width(width).
	Height(minHeight)

var rightStyle = leftStyle.Background(lipgloss.Color("#9B79F4"))

func (m *model) ResetGame() {
	m.input = ""
	m.page = mainPage
	m.game = game{words: make(map[string]int)}
	columns := []table.Column{
		{Title: "Word", Width: wordColumnWidth},
		{Title: "Score", Width: scoreColumnWidth},
	}

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FAFAFA")).
		Background(lipgloss.Color("#7D56F4"))
	cellStyle := lipgloss.NewStyle().
		Bold(false).
		Foreground(lipgloss.Color("#7D56F4")).
		Background(lipgloss.Color("#FAFAFA"))
	// Apply the styles to the table
	m.game.historyTable = table.New(
		table.WithColumns(columns),
		table.WithHeight(minHeight),
		table.WithStyles(table.Styles{
			Header: headerStyle,
			Cell:   cellStyle,
		}),
	)
}

func (m *model) InitLetters() {
	m.game.letters = randomLetters(letterGroupSize)
	m.countDictionaryMatches()
	m.game.progress = progress.New(progress.WithDefaultGradient(), progress.WithWidth(width-progressBarMargin))
}

func initialModel() *model {
	m := model{weight: letterWeights}
	m.ResetGame()
	m.page = splashPage
	return &m
}

func randomLetters(size int) []rune {
	vowels := []rune("aeiou")
	consonants := []rune("bcdfghjklmnpqrstvwxyz")

	numVowels := size / lettersPerVowel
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
	return func() tea.Msg {
		dictionary, err := loadDictionary()
		return dictionaryLoadedMsg{dictionary: dictionary, err: err}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.String() == "ctrl+c" || keyMsg.String() == "ctrl+q" {
			return m, tea.Quit
		}
	}
	if msg, ok := msg.(dictionaryLoadedMsg); ok {
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		m.dictionary = msg.dictionary
		return m, nil
	}
	switch m.page {
	case confirmationPage:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "y", "Y":
				m.ResetGame()
				m.InitLetters()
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
		// The letters can't be scored until the dictionary has loaded.
		if _, ok := msg.(tea.KeyMsg); ok && m.dictionary != nil {
			m.page = mainPage
			m.InitLetters()
		}
	default:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "enter":
				if len(m.input) >= minWordSize {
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
				rand.Shuffle(len(m.game.letters), func(i, j int) {
					m.game.letters[i], m.game.letters[j] = m.game.letters[j], m.game.letters[i]
				})
			case "ctrl+h":
				m.page = helpPage
			case "ctrl+c":
				return m, tea.Quit
			default:
				if len(msg.String()) == 1 && strings.ContainsRune(string(m.game.letters), rune(msg.String()[0])) {
					m.input += msg.String()
				}
			}
		}
	}

	return m, nil
}

func (m model) View() string {
	switch m.page {
	case helpPage:
		postfix := `
Press any letter key to exit this screen
`
		return renderView(
			fmt.Sprintf(helpTemplate, minWordSize)+postfix,
			"",
		)

	case confirmationPage:
		return renderView(m.confirm.View(), "")
	case splashPage:
		postfix := `Press any letter key to begin your game`
		if m.dictionary == nil {
			postfix = `Loading dictionary...`
		}
		return renderView(splashTemplate+fmt.Sprintf(
			helpTemplate, minWordSize)+"\n"+postfix, "")
	}

	reactionStyle := lipgloss.NewStyle()
	// Foreground(lipgloss.Color("#000000")).
	// Background(lipgloss.Color("#FFFFFF"))

	spacedLetters := fmt.Sprintf(
		`
%s  %s  %s
%s     %s
%s     %s
%s  %s  %s
	`, convertRunesToStrings(m.game.letters)...,
	)

	centerStyle := lipgloss.NewStyle().
		Align(lipgloss.Center).
		Width(width).Background(lipgloss.Color("#000000"))

	centeredLetters := centerStyle.Render(spacedLetters)
	previousWord := ""
	if m.game.latestWord != "" {
		previousWord = fmt.Sprintf(
			"Previous word: %s (%d) %s",
			m.game.latestWord,
			m.game.latestScore,
			reactionStyle.Render(m.game.reaction),
		)
	}

	progressPercent := 0.0
	if m.game.maximumScore > 0 {
		progressPercent = float64(m.game.score) / float64(m.game.maximumScore)
	}
	scoreboard := fmt.Sprintf(
		`
Letters:
%s

%s

%s

Words found: %d / %d
Total score: %d / %d

 %s

Press:

* ctrl+h for help
`,
		centeredLetters,
		lipgloss.NewStyle().
			Width(inputWidth).
			Bold(true).
			Background(lipgloss.Color("#000000")).
			MarginLeft(1).
			Render(m.input),
		previousWord,
		len(m.game.words),
		m.game.maximumMatches,
		m.game.score,
		m.game.maximumScore,
		m.game.progress.ViewAs(progressPercent),
	)

	scoredWords := sortedKeys(m.game.words)
	scoreHistory := ""

	rows := []table.Row{}
	for i, word := range scoredWords {
		scoreHistory += fmt.Sprintf("%s (%d)\n", word, m.game.words[word])
		rows = append(rows, table.Row{word, fmt.Sprintf("%d", m.game.words[word])})
		if word == m.game.latestWord {
			m.game.historyTable.SetCursor(i)
		}
	}
	m.game.historyTable.SetRows(rows)

	history := rightStyle.Render("\n" + m.game.historyTable.View())

	return renderView(scoreboard, history)
}

func renderView(left, right string) string {
	height := int(math.Max(
		float64(lipgloss.Height(left)),
		float64(lipgloss.Height(right)),
	))
	height = int(math.Max(float64(height), float64(minHeight)))

	// Join the two left and right panes together
	main := lipgloss.JoinHorizontal(
		lipgloss.Top,
		leftStyle.PaddingLeft(0).Height(height).Render(left),
		rightStyle.PaddingLeft(0).Height(height).Render(right),
	)

	return main
}

func main() {
	p := tea.NewProgram(initialModel())
	final, err := p.Run()
	if err == nil {
		if m, ok := final.(*model); ok {
			err = m.err
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

const fallbackWordList = "/usr/share/dict/words"

// loadDictionary reads the aspell en_US master word list, falling back to
// fallbackWordList if aspell is missing or yields no usable words.
func loadDictionary() (*map[string]struct{}, error) {
	output, err := exec.Command("aspell", "-d", "en_US", "dump", "master").Output()
	if err == nil {
		dictionary, err := parseWords(bytes.NewReader(output))
		if err != nil {
			return nil, fmt.Errorf("reading aspell output: %w", err)
		}
		if len(*dictionary) > 0 {
			return dictionary, nil
		}
	}
	return loadWordFile(fallbackWordList)
}

// loadWordFile reads a word list with one word per line.
func loadWordFile(path string) (*map[string]struct{}, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("loading dictionary: %w", err)
	}
	defer file.Close()

	dictionary, err := parseWords(file)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return dictionary, nil
}

// parseWords reads one word per line. It keeps only words made entirely of
// the lowercase letters a to z, which drops proper nouns, abbreviations,
// possessives and accented words. The letters in play are always a to z, so
// none of those could be played anyway.
func parseWords(r io.Reader) (*map[string]struct{}, error) {
	dictionary := make(map[string]struct{})
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		word := strings.TrimSpace(scanner.Text())
		if isLowerASCII(word) {
			dictionary[word] = struct{}{}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scanning words: %w", err)
	}
	return &dictionary, nil
}

func (m *model) isValidWord(word string) bool {
	m.game.latestWord = word
	if _, alreadyScored := m.game.words[word]; alreadyScored {
		m.game.reaction = "(╯°□°）╯︵ ┻━┻"
		m.game.latestScore = 0
		return false
	}
	_, exists := (*m.dictionary)[strings.TrimSpace(word)]
	m.game.latestScore = 0
	// we don't ever want to score a correct guess twice
	if exists {
		m.game.words[word] = m.scoreWord(word)
		m.game.reaction = "\\o/"
		m.game.latestScore = m.game.words[word]
	} else {
		m.game.reaction = "(✖╭╮✖)"
		m.game.latestScore = 0
	}
	m.game.score += m.game.latestScore
	return exists
}

func isLowerASCII(word string) bool {
	if word == "" {
		return false
	}
	for _, r := range word {
		if r < 'a' || r > 'z' {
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
	for _, letter := range m.game.letters {
		lettersMap[letter] = struct{}{}
	}

	var matches []string
	for word := range *m.dictionary {
		if canFormWord(word, lettersMap) {
			matches = append(matches, word)
			m.game.maximumMatches++
			m.game.maximumScore += m.scoreWord(word)
		}
	}

	// The word list is debug output only. A failure to write it must not
	// affect the game, and printing while the TUI owns the screen would
	// corrupt it, so the error is ignored.
	_ = writeWordList(filepath.Join(os.TempDir(), "words.txt"), matches)
}

const wordListPerm = 0o600

func writeWordList(path string, words []string) error {
	sort.Strings(words)
	if err := os.WriteFile(path, []byte(strings.Join(words, "\n")+"\n"), wordListPerm); err != nil {
		return fmt.Errorf("writing word list: %w", err)
	}
	return nil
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
