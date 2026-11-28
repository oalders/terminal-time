// Package ui is the Bubble Tea front end for the game.
package ui

import (
	"unicode"

	"github.com/charmbracelet/bubbles/help"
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
	// summaryPage sums up a round once the player has chosen to end it.
	summaryPage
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
	// Feedback on the board, and the generations that tell a current timer
	// from a stale one; see feedback.go.
	toast              *toast
	flash              flash
	toastGen, flashGen int
	confirm            *huh.Confirm
	footer             help.Model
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
		footer:     newFooter(),
	}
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
	// Timers still running for these find nothing to do: see updateFeedback.
	m.toast = nil
	m.flash = noFlash
	m.confirm = nil
	m.page = mainPage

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
		return m, nil
	}
	if cmd, ok := m.updateFeedback(msg); ok {
		return m, cmd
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
	case summaryPage:
		// Only enter moves on, so a key pressed too often on the way here,
		// such as a second y, can't skip the summary.
		if key.String() == keyEnter {
			m.newRound()
		}
	case splashPage:
		// The letters can't be scored until the dictionary has loaded.
		if m.dict != nil {
			m.newRound()
		}
	case mainPage:
		return m, m.updateMain(key)
	}
	return m, nil
}

func (m *Model) updateConfirmation(key tea.KeyMsg) {
	switch key.String() {
	case "y", "Y":
		// Keep the round, so the summary can show what was missed.
		m.page = summaryPage
		m.confirm = nil
	case "n", "N":
		m.page = mainPage
		m.confirm = nil
	case "left", "right":
		m.confirm.Update(key)
	}
}

func (m *Model) updateMain(key tea.KeyMsg) tea.Cmd {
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
		cmd := m.showToast(resultToast(result))
		switch {
		case result.Pangram:
			return tea.Batch(cmd, m.startFlash(pangramFlash))
		case result.Outcome == game.Accepted:
			return tea.Batch(cmd, m.startFlash(wordFlash))
		}
		return cmd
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
		if key.Type == tea.KeyRunes && !key.Alt {
			return m.typeLetters(key.Runes)
		}
	}
	return nil
}

// typeLetters adds the letters in play to the input, from one key press or
// a paste. An ASCII letter that isn't in play is dropped with a nudge, for
// the last such letter in a paste; anything else, or a letter past
// maxInputLength, is dropped silently.
func (m *Model) typeLetters(runes []rune) tea.Cmd {
	var nudge rune
	for _, r := range runes {
		// The game's letters are lowercase, so lowercase the key to let
		// shift or caps lock still type them. Only ASCII letters count:
		// unicode.ToLower maps some other runes, such as the Kelvin sign, to
		// an ASCII letter.
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			continue
		}
		r = unicode.ToLower(r)
		switch {
		case !m.game.HasLetter(r):
			nudge = r
		case len(m.input) < maxInputLength:
			m.input += string(r)
		}
	}
	if nudge == 0 {
		return nil
	}
	return m.showToast(nudgeToast(nudge))
}
