// Package ui is the Bubble Tea front end for the game.
package ui

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/help"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/game"
	"github.com/oalders/terminal-time/internal/scores"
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
	// hintPage counts the words still to find; see hints.go.
	hintPage
	confirmationPage
	// summaryPage sums up a round once the player has chosen to end it.
	summaryPage
	// quitPage is the outro, which ctrl+q shows before the program quits; see
	// outro.go.
	quitPage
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
	// intro counts the frames of the splash page's intro; see intro.go.
	intro int
	// outro counts the frames of the quit page's outro, and leaving is whether
	// the player has pressed the key that ends it; see outro.go.
	outro   int
	leaving bool
	// The scores kept between runs, the file they are saved in, if any, and
	// the last error from reading or saving it.
	scores    scores.Scores
	scoreFile string
	scoreErr  error
	// record is the high score when the round started, and newRecord is
	// whether the round has beaten it.
	record    int
	newRecord bool
	// The table of the best rounds; see table.go. entering is whether the
	// summary is asking for the initials, which are the ones typed so far.
	// tabled is whether the round has been put to the table, and tablePlace is
	// where it went, or notPlaced.
	entering, tabled bool
	initials         string
	tablePlace       int
	// shownScore is the score in the header, which counts up to the game's
	// after a word scores. fxFrame counts the frames of that and of the
	// pangram's colours, and fxRunning is whether their timer is going; see
	// feedback.go.
	shownScore, fxFrame int
	// shake and rankGlow count down the frames left of the input box's
	// shake and of the blink of a rank just reached.
	shake, rankGlow int
	fxRunning       bool
	// daily is the day whose puzzle the first round is, if PlayDaily set one,
	// and dailyRound is whether the round in play is that puzzle.
	daily time.Time
	// timer is how long a round lasts, if PlayTimed set a limit. timeLeft is
	// the seconds left of the round in play, and timeUp whether it ran out.
	timer    time.Duration
	timeLeft int
	timeUp   bool
	// grace is the seconds for which the summary ignores keys after the time
	// ran out, so a word being typed doesn't become the initials.
	grace      int
	dailyRound bool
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

// UseScoreFile loads the scores kept in path and saves them there from now
// on. Without it, the high score lasts only as long as the program. Call it
// before the program starts.
func (m *Model) UseScoreFile(path string) {
	m.scoreFile = path
	m.scores, m.scoreErr = scores.Load(path)
}

// ScoreErr returns the last error from reading or saving the scores, if
// any. It never stops the game, so main prints it once the terminal is
// restored.
func (m *Model) ScoreErr() error { return m.scoreErr }

// recordScore keeps the round's score after a word scores, and reports
// whether it has just beaten a high score from an earlier round. A first
// ever high score isn't news, because any word would set it. An error from
// saving is kept for ScoreErr, and so is an earlier one.
func (m *Model) recordScore(word game.Result) bool {
	m.scores.Stats.Count(word.Word, word.Pangram, m.game.FoundCount() == 1)
	score := m.game.Score()
	m.scores.Last = score
	beaten := false
	if score > m.scores.High {
		m.scores.High = score
		if m.record > 0 {
			beaten = !m.newRecord
			m.newRecord = true
		}
	}
	if m.dailyRound {
		// The best score of another day's puzzle says nothing about this one.
		if day := m.daily.Format(time.DateOnly); m.scores.DailyDate != day {
			m.scores.DailyDate, m.scores.DailyBest = day, 0
		}
		m.scores.DailyBest = max(m.scores.DailyBest, score)
	}
	m.saveScores()
	return beaten
}

// saveScores saves the scores, if there is a file to keep them in. An error
// is kept for ScoreErr, and so is an earlier one.
func (m *Model) saveScores() {
	if m.scoreFile == "" {
		return
	}
	if err := scores.Save(m.scoreFile, m.scores); err != nil {
		m.scoreErr = err
	}
}

// Init starts loading the dictionary and the intro.
func (m *Model) Init() tea.Cmd { return tea.Batch(m.loadDictionary, introTick()) }

// loadDictionary is the command that loads the dictionary.
func (m *Model) loadDictionary() tea.Msg {
	dict, err := m.load()
	return dictionaryLoadedMsg{dict: dict, err: err}
}

// newRound deals new letters and clears everything from the last round.
func (m *Model) newRound() { m.startRound(game.Deal(m.dict, game.LetterCount)) }

// PlayDaily makes the first round the daily puzzle of day: its letters come
// from the date alone, so everyone with the same word list gets the same
// ones. Later rounds are dealt at random. Call it before the program starts.
func (m *Model) PlayDaily(day time.Time) { m.daily = day }

// PlayTimed makes every round end by itself after limit. Call it before the
// program starts.
func (m *Model) PlayTimed(limit time.Duration) { m.timer = limit }

// firstRound starts the first round, which is the daily puzzle if PlayDaily
// asked for it. A toast says so, because the board looks like any other.
func (m *Model) firstRound() tea.Cmd {
	// The clock, if there is one, runs from the first round on.
	var clock tea.Cmd
	if m.timer > 0 {
		clock = clockTick()
	}
	if m.daily.IsZero() {
		m.newRound()
		return clock
	}
	m.startRound(game.DealDaily(m.dict, game.LetterCount, m.daily))
	m.dailyRound = true
	return tea.Batch(m.showToast(toast{head: m.dailyLabel(), style: hiScoreStyle}), clock)
}

// dailyLabel names the daily puzzle by its day.
func (m *Model) dailyLabel() string {
	return dailyTitle + " · " + strings.ToUpper(m.daily.Format("2 Jan 2006"))
}

// dailyLine is the label and the best score on that day's puzzle so far.
func (m *Model) dailyLine() string {
	return hiScoreStyle.Render(m.dailyLabel()) + mutedStyle.Render(" · best ") +
		boldStyle.Render(strconv.Itoa(m.scores.DailyBest))
}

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
	m.record = m.scores.High
	m.newRecord = false
	m.shownScore = 0
	m.shake, m.rankGlow = 0, 0
	m.entering, m.tabled = false, false
	m.initials = ""
	m.tablePlace = notPlaced
	m.dailyRound = false
	m.timeUp = false
	m.grace = 0
	m.timeLeft = 0
	if m.timer > 0 {
		m.timeLeft = max(int(m.timer/time.Second), 1)
	}

	// A failure to write the answer file must not stop the game. Printing
	// while the TUI owns the screen would corrupt it, so the main view shows
	// the error instead.
	if m.answerFile != "" {
		m.answerErr = writeWordList(m.answerFile, m.game.Answers())
	}
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		if cmd, quits := m.updateQuit(key); quits {
			return m, cmd
		}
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
	if _, ok := msg.(outroTickMsg); ok {
		return m, m.stepOutro()
	}
	if _, ok := msg.(clockTickMsg); ok {
		return m, m.stepClock()
	}
	if _, ok := msg.(introTickMsg); ok {
		// The intro stops for good once the first round starts.
		if m.page != splashPage {
			return m, nil
		}
		m.intro++
		return m, introTick()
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
	case helpPage, hintPage:
		m.page = mainPage
	case summaryPage:
		if m.grace == 0 {
			m.updateSummary(key)
		}
	case splashPage:
		// The letters can't be scored until the dictionary has loaded.
		if m.dict != nil {
			return m, m.firstRound()
		}
	case mainPage:
		return m, m.updateMain(key)
	case quitPage:
		// updateQuit has already taken every key there.
	}
	return m, nil
}

func (m *Model) updateConfirmation(key tea.KeyMsg) {
	switch key.String() {
	case "y", "Y":
		// Keep the round, so the summary can show what was missed.
		m.openSummary()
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
		t := resultToast(result)
		if result.Outcome != game.Accepted {
			m.shake = shakeFrames
			return tea.Batch(m.showToast(t), m.startFx())
		}
		if m.recordScore(result) {
			t.notes = append(t.notes, note{hiScoreNote, hiScoreStyle})
		}
		if result.RankUp {
			m.rankGlow = rankGlowFrames
		}
		f := wordFlash
		if result.Pangram {
			f = pangramFlash
		}
		return tea.Batch(m.showToast(t), m.startFlash(f), m.startFx())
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
	case "ctrl+t":
		m.page = hintPage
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
