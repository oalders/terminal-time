package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/game"
)

// How long feedback stays on screen. A toast shows in colour for toastFor,
// then muted for fadeFor, then goes. The tiles flash for flashFor after a
// word scores, or pangramFlashFor after a pangram.
const (
	toastFor        = 2 * time.Second
	fadeFor         = time.Second
	flashFor        = 300 * time.Millisecond
	pangramFlashFor = 900 * time.Millisecond
)

// toast is a short message on the board about the last thing the player did.
type toast struct {
	head  string
	style lipgloss.Style
	notes []note
	faded bool
}

// note is a styled remark below a toast's head.
type note struct {
	text  string
	style lipgloss.Style
}

// flash is how the tiles light up after a word scores.
type flash int

const (
	noFlash flash = iota
	wordFlash
	pangramFlash
)

// The timers' messages carry the generation of the toast or flash that
// started them, so a timer left over from an earlier one does nothing.
type (
	toastFadeMsg  struct{ gen int }
	toastClearMsg struct{ gen int }
	flashDoneMsg  struct{ gen int }
)

// The effects that move after a word scores: the header's score counts up
// to the new one, and a pangram's tiles run through the neon colours. Both
// are drawn from a frame count that fxTickMsg advances every fxFrameFor.
// The timer runs only while one of them has something left to show, so the
// board is still while the player thinks.
const (
	fxFrameFor = 40 * time.Millisecond
	// rollShare is the share of the points still to count that the score
	// takes each frame, so it starts fast and slows as it arrives.
	rollShare = 4
	// shakeFrames is how long the input box shakes after a word is turned
	// down, a cell to each side in turn.
	shakeFrames = 6
	// rankGlowFrames is how long the marker of a rank just reached blinks,
	// changing every glowBlink frames.
	rankGlowFrames = 18
	glowBlink      = 3
)

type fxTickMsg struct{}

func fxTick() tea.Cmd {
	return tea.Tick(fxFrameFor, func(time.Time) tea.Msg { return fxTickMsg{} })
}

// startFx starts the effects' timer, unless it is already going.
func (m *Model) startFx() tea.Cmd {
	if m.fxRunning {
		return nil
	}
	m.fxRunning = true
	return fxTick()
}

// stepFx shows the next frame of the effects, and stops their timer once
// the score has arrived and nothing is flashing, shaking or blinking.
func (m *Model) stepFx() tea.Cmd {
	m.fxFrame++
	score := 0
	if m.game != nil {
		score = m.game.Score()
	}
	if left := score - m.shownScore; left > 0 {
		m.shownScore += (left + rollShare - 1) / rollShare
	} else {
		m.shownScore = score
	}
	m.shake = max(m.shake-1, 0)
	m.rankGlow = max(m.rankGlow-1, 0)
	if m.shownScore != score || m.flash == pangramFlash || m.shake > 0 || m.rankGlow > 0 {
		return fxTick()
	}
	m.fxRunning = false
	return nil
}

// showToast replaces the toast and starts the timer that fades it.
func (m *Model) showToast(t toast) tea.Cmd {
	m.toastGen++
	m.toast = &t
	gen := m.toastGen
	return tea.Tick(toastFor, func(time.Time) tea.Msg { return toastFadeMsg{gen} })
}

// startFlash lights the tiles up and starts the timer that puts them back.
func (m *Model) startFlash(f flash) tea.Cmd {
	m.flashGen++
	m.flash = f
	gen := m.flashGen
	return tea.Tick(flashDuration(f), func(time.Time) tea.Msg { return flashDoneMsg{gen} })
}

// flashDuration is how long the tiles stay lit after f starts.
func flashDuration(f flash) time.Duration {
	if f == pangramFlash {
		return pangramFlashFor
	}
	return flashFor
}

// updateFeedback handles the timers' messages. Its second result is false for any
// other message.
func (m *Model) updateFeedback(msg tea.Msg) (tea.Cmd, bool) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case toastFadeMsg:
		if msg.gen == m.toastGen && m.toast != nil {
			m.toast.faded = true
			gen := msg.gen
			cmd = tea.Tick(fadeFor, func(time.Time) tea.Msg { return toastClearMsg{gen} })
		}
	case toastClearMsg:
		if msg.gen == m.toastGen {
			m.toast = nil
		}
	case flashDoneMsg:
		if msg.gen == m.flashGen {
			m.flash = noFlash
		}
	case fxTickMsg:
		cmd = m.stepFx()
	default:
		return nil, false
	}
	return cmd, true
}

// resultToast describes a submitted word: its points and a cheer if it
// scored, with any of a pangram banner, the centre letter bonus and a new
// rank below; or why it didn't score.
func resultToast(r game.Result) toast {
	if r.Outcome != game.Accepted {
		return toast{
			head:  fmt.Sprintf("%s: %s %s", r.Word, reasons[r.Outcome], reactions[r.Outcome]),
			style: badStyle,
		}
	}
	t := toast{head: fmt.Sprintf("+%d %s %s", r.Points, r.Word, reactions[r.Outcome]), style: goodStyle}
	// Every pangram uses the centre letter, so its banner stands for both
	// bonuses. Noting the centre too would push "rank up!" off a narrow
	// board.
	switch {
	case r.Pangram:
		t.notes = append(t.notes, note{pangramBanner, pangramStyle})
	case r.Centre:
		t.notes = append(t.notes, note{centreNote, centreStyle})
	}
	if r.RankUp {
		t.notes = append(t.notes, note{"rank up!", rankUpStyle})
	}
	return t
}

// nudgeToast tells the player that a letter they typed isn't in play.
func nudgeToast(letter rune) toast {
	return toast{head: fmt.Sprintf("%c is not one of the letters", letter), style: reasonStyle}
}

// toastView renders the toast, its notes on a line below its head, muted
// once it fades. With no toast it is two blank lines, so the board doesn't
// jump. Each line is cut to width, so a long word can't wrap it onto more.
func (m *Model) toastView(width int) string {
	if m.toast == nil {
		return "\n"
	}
	style := func(s lipgloss.Style) lipgloss.Style {
		if m.toast.faded {
			return mutedStyle
		}
		return s
	}
	notes := make([]string, len(m.toast.notes))
	for i, n := range m.toast.notes {
		notes[i] = style(n.style).Render(n.text)
	}
	cut := lipgloss.NewStyle().MaxWidth(width)
	return cut.Render(style(m.toast.style).Render(m.toast.head)) + "\n" + cut.Render(strings.Join(notes, " "))
}

// tileStyle is the style for a letter tile, or the centre letter's, lit up
// while the tiles flash. Big tiles have a border; small ones are a coloured
// block. The centre tile keeps its fill when the tiles flash, so it can't be
// lost among them; a big one lights up its border. After a pangram, the
// tile at index i of the letters takes its turn of the neon colours.
func (m *Model) tileStyle(big, centre bool, i int) lipgloss.Style {
	var style lipgloss.Style
	switch {
	case big && centre:
		style = bigCentreTileStyle
	case big:
		style = bigTileStyle
	case centre:
		style = smallCentreTileStyle
	default:
		style = smallTileStyle
	}
	var c lipgloss.AdaptiveColor
	switch m.flash {
	case noFlash:
		return style
	case wordFlash:
		c = good
	case pangramFlash:
		c = neon[floorMod(i+m.fxFrame, len(neon))]
	}
	switch {
	case centre && big:
		return style.BorderForeground(c)
	case centre:
		return style
	case big:
		return style.BorderForeground(c).Foreground(c)
	}
	return style.UnsetBackground().Reverse(true).Foreground(c)
}

// clockTickMsg is a second gone by in a game with a time limit.
type clockTickMsg struct{}

func clockTick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return clockTickMsg{} })
}

// stepClock takes a second off the round and ends it when none is left. The
// clock keeps ticking for the rounds to come, but it stands still on the
// summary page, where no round is in play. It runs on the help and hints
// pages, so they can't be used to stop it. For a second after it runs out,
// the summary ignores keys: see Model.grace.
func (m *Model) stepClock() tea.Cmd {
	if m.page == summaryPage || m.page == quitPage {
		m.grace = max(m.grace-1, 0)
	} else if m.timeLeft > 0 {
		m.timeLeft--
		if m.timeLeft == 0 {
			m.timeUp, m.grace = true, 1
			m.openSummary()
		}
	}
	return clockTick()
}

// clock is the time left, as minutes and seconds.
func (m *Model) clock() string {
	return fmt.Sprintf("%d:%02d", m.timeLeft/secondsPerMinute, m.timeLeft%secondsPerMinute)
}
