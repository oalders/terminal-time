// Package ui is the Bubble Tea front end for the game.
package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/game"
)

// maxInputLength caps the word being typed, so holding a key down can't
// grow it without bound. It is far longer than any word the letters make.
const maxInputLength = 30

// Keys that both Update and the help text name.
const (
	keyEnter     = "enter"
	keyBackspace = "backspace"
)

type page int

const (
	splashPage page = iota
	mainPage
	helpPage
	confirmationPage
)

// Loader returns the dictionary to play with.
type Loader func() (dictionary.Dictionary, error)

// dictionaryLoadedMsg reports the result of loading the dictionary.
type dictionaryLoadedMsg struct {
	dict dictionary.Dictionary
	err  error
}

// Model is the Bubble Tea model for the whole program.
type Model struct {
	load       Loader
	answerFile string
	answerErr  error
	dict       dictionary.Dictionary
	err        error
	page       page
	game       *game.Game
	input      string
	last       *game.Result
	history    table.Model
	progress   progress.Model
	confirm    *huh.Confirm
	footer     help.Model
	// The window size, from the latest tea.WindowSizeMsg.
	width, height int
}

// New returns a Model that starts on the splash page and loads its
// dictionary with load. If answerFile is not empty, every round writes its
// answers there, one per line.
func New(load Loader, answerFile string) *Model {
	m := &Model{
		load:       load,
		answerFile: answerFile,
		page:       splashPage,
		width:      defaultWidth,
		height:     defaultHeight,
		history:    newHistoryTable(),
		progress:   progress.New(progress.WithGradient("#7D56F4", "#3FB9A0")),
		footer:     newFooter(),
	}
	m.resize()
	return m
}

// Err returns the error that made the program quit, if any.
func (m *Model) Err() error { return m.err }

// Init starts loading the dictionary.
func (m *Model) Init() tea.Cmd {
	return func() tea.Msg {
		dict, err := m.load()
		return dictionaryLoadedMsg{dict: dict, err: err}
	}
}

// newRound deals new letters and clears everything from the last round.
func (m *Model) newRound() { m.startRound(game.RandomLetters(game.LetterCount)) }

// startRound starts a round with the given letters.
func (m *Model) startRound(letters []rune) {
	m.game = game.New(letters, m.dict)
	m.input = ""
	m.last = nil
	m.confirm = nil
	m.page = mainPage
	// A fresh table, so the cursor from the last round doesn't carry over.
	m.history = newHistoryTable()
	m.resize()
	m.refreshHistory()

	// A failure to write the answer file must not stop the game. Printing
	// while the TUI owns the screen would corrupt it, so the main view shows
	// the error instead.
	if m.answerFile != "" {
		m.answerErr = writeWordList(m.answerFile, m.game.Answers())
	}
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && (key.String() == "ctrl+c" || key.String() == "ctrl+q") {
		return m, tea.Quit
	}
	if msg, ok := msg.(dictionaryLoadedMsg); ok {
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		m.dict = msg.dict
		return m, nil
	}
	if msg, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch m.page {
	case confirmationPage:
		m.updateConfirmation(key)
	case helpPage:
		m.page = mainPage
	case splashPage:
		// The letters can't be scored until the dictionary has loaded.
		if m.dict != nil {
			m.newRound()
		}
	case mainPage:
		m.updateMain(key)
	}
	return m, nil
}

func (m *Model) updateConfirmation(key tea.KeyMsg) {
	switch key.String() {
	case "y", "Y":
		m.newRound()
	case "n", "N":
		m.page = mainPage
		m.confirm = nil
	case "left", "right":
		m.confirm.Update(key)
	}
}

func (m *Model) updateMain(key tea.KeyMsg) {
	switch key.String() {
	case keyEnter:
		if m.input == "" {
			break
		}
		result := m.game.Submit(m.input)
		m.last = &result
		// Keep a word that is too short, so the player can extend it.
		if result.Outcome != game.TooShort {
			m.input = ""
		}
		m.refreshHistory()
	case keyBackspace:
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
		m.game.Shuffle()
	case "ctrl+h":
		m.page = helpPage
	default:
		// The game's letters are lowercase, so lowercase the key to let shift
		// or caps lock still type them. Check the length first, so only
		// single-byte (ASCII) keys get through: strings.ToLower maps some
		// multi-byte runes, such as the Kelvin sign, to an ASCII letter.
		if s := key.String(); len(s) == 1 && len(m.input) < maxInputLength {
			if s = strings.ToLower(s); m.game.HasLetter(rune(s[0])) {
				m.input += s
			}
		}
	}
}

// refreshHistory rebuilds the found-words table and puts the cursor on the
// latest word.
func (m *Model) refreshHistory() {
	found := m.game.Found()
	rows := make([]table.Row, 0, len(found))
	cursor := -1
	for i, word := range found {
		label := word
		if m.game.IsPangram(word) {
			label = pangramMark + word
		}
		rows = append(rows, table.Row{label, fmt.Sprint(m.game.Points(word))})
		if m.last != nil && word == m.last.Word {
			cursor = i
		}
	}
	// SetCursor clamps to the current rows, so the rows must be set first.
	m.history.SetRows(rows)
	if cursor >= 0 {
		m.history.SetCursor(cursor)
	}
}
