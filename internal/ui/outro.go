package ui

import (
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The outro is the page that ctrl+q shows before the program really quits:
// the intro's stage above a summary of the round. Like the intro, it is
// drawn from a count of frames alone, Model.outro. This is the show:
//
//   - the banner rests among the stars until leaveStart;
//   - TERMINAL then dances back out to the left, the way it came, and is
//     gone leaveFrames later, while TIME stays;
//   - from typeStart, farewell is typed where TERMINAL was, so that the
//     stage reads SEE YOU NEXT TIME;
//   - from cheerStart, and every outroLoop after, a wave runs along TIME;
//   - below the stage, the lines of the summary appear one by one from
//     revealStart.
//
// Any key then quits. The last frame stays on screen, so it is drawn at
// rest: see leave.
const (
	leaveStart  = 12
	leaveFrames = 30
	typeStart   = leaveStart + leaveFrames + 2
	farewell    = "SEE YOU NEXT"
	// farewellRow is the row of the banner that farewell is typed on, and
	// farewellGap the columns between it and TIME, one of them the cursor's.
	farewellRow = 2
	farewellGap = 3
	cheerStart  = typeStart + len(farewell) + 4
	outroLoop   = 70
	// outroSettled is the first frame with the first wave over.
	outroSettled = cheerStart + len(timeWidths)*waveStagger + waveHold

	revealStart   = 4
	revealStagger = 2

	exitPrompt = "PRESS ANY KEY TO EXIT"
	// summaryGaps is the blank lines around the summary and the prompt, and
	// the prompt itself.
	summaryGaps = 5
	// groupRoom is the fewest lines worth giving to the words found: a blank
	// one, a heading, a row of words and the count of the rest.
	groupRoom = 4
)

// outroTickMsg asks for the next frame of the outro.
type outroTickMsg struct{}

func outroTick() tea.Cmd {
	return tea.Tick(introFrameFor, func(time.Time) tea.Msg { return outroTickMsg{} })
}

// updateQuit handles the keys that quit, and every key on the outro. It
// reports whether key was one of them. ctrl+c quits at once. ctrl+q shows
// the outro first, if a round has started, and any key there quits.
func (m *Model) updateQuit(key tea.KeyMsg) (tea.Cmd, bool) {
	switch {
	case m.page == quitPage:
		m.leave()
		return tea.Quit, true
	case key.String() == "ctrl+c":
		m.closeRound()
		return tea.Quit, true
	case key.String() != "ctrl+q":
		return nil, false
	}
	m.closeRound()
	if m.game == nil {
		return tea.Quit, true
	}
	m.page = quitPage
	m.confirm = nil
	m.outro = 0
	return outroTick(), true
}

// leave puts the outro at rest for its last frame, which stays on screen
// once the program has quit: everything revealed and no prompt.
func (m *Model) leave() {
	m.leaving = true
	m.outro = outroSettled
}

// stepOutro moves the outro on a frame, until the player leaves the page.
func (m *Model) stepOutro() tea.Cmd {
	if m.page != quitPage || m.leaving {
		return nil
	}
	m.outro++
	return outroTick()
}

// outroView renders the stage above as much of the summary as fits, then
// the prompt. A window too narrow for the banner gets a plain title.
func (m *Model) outroView() string {
	f := m.frame()
	width := innerWidth(f.width)
	top := titleStyle.Render(title)
	if width >= bannerWidth {
		top = outroStage(width, m.outro).String()
	}
	prompt, keys := chevronPrompt(exitPrompt, m.outro), quitKeys
	if m.leaving {
		prompt, keys = " ", nil
	}
	room := f.paneHeight() - paneBorder - lipgloss.Height(top) - summaryGaps + 1
	summary := m.outroSummary(min(width, summaryWidth), room)
	return m.place(m.singlePane(top+"\n\n"+summary+"\n\n"+prompt), keys)
}

// outroSummary sums up the round in at most height lines: the score and the
// counts, then the words found if there is room for some, then how many
// were missed. Its lines appear one by one, in a block that is as wide from
// the first frame as it will be at the last, so nothing moves sideways.
func (m *Model) outroSummary(width, height int) string {
	head := []string{m.scoreLine()}
	if m.dailyRound {
		head = append(head, m.dailyLine())
	}
	if m.newRecord {
		head = append(head, hiScoreStyle.Render(hiScoreNote))
	}
	if m.tablePlace != notPlaced {
		head = append(head, m.placeLine())
	}
	head = append(append(head, m.countLines(width)...), m.careerLines(width)...)
	tail := m.missedHead(m.game.Missed())

	lines := head
	switch room := height - len(tail); {
	case room >= len(head)+groupRoom:
		lines = append(m.groupedLines(head, m.game.Found(), width, room), tail...)
	case room >= len(head):
		lines = append(lines, tail...)
	}
	lines = lines[:max(min(len(lines), height), 1)]

	shown := make([]string, len(lines))
	for i, l := range lines {
		if m.leaving || m.outro >= revealStart+i*revealStagger {
			shown[i] = l
		}
	}
	full := lipgloss.Width(strings.Join(lines, "\n"))
	return lipgloss.NewStyle().Width(full).Render(strings.Join(shown, "\n"))
}

// outroStage draws frame f of the outro's stars and banner, width columns
// wide.
func outroStage(width, f int) stage {
	s, left := bannerStage(width, f, glyph.leavePlace, gradient)
	drawFarewell(s, left, f)
	return s
}

// leavePlace is where the letter's top left corner is at frame f of the
// outro, when the banner rests left columns in. It is false once a letter
// of TERMINAL has left.
func (g glyph) leavePlace(f, left int) (int, int, bool) {
	if g.falls {
		// TIME stays, and hops when the wave reaches it.
		hop := 0
		if w := (f-cheerStart)%outroLoop - g.index*waveStagger; f >= cheerStart && w >= 0 && w < waveHold {
			hop = -1
		}
		return left + g.x, bannerTop + hop, true
	}
	t := f - leaveStart
	switch {
	case t < 0:
		return left + g.x, bannerTop, true
	case t >= leaveFrames:
		return 0, 0, false
	}
	// The word sets off slowly and is just off the stage at the end.
	gone := float64(t) / leaveFrames
	word := left - int(math.Round(float64(left+bannerWidth)*gone*gone))
	return word + g.x, bannerTop + danceSteps[(t/hopBeat+g.index)%len(danceSteps)], true
}

// drawFarewell types farewell to the left of TIME, a letter a frame, with
// a cursor that blinks once it is done.
func drawFarewell(s stage, left, f int) {
	typed := min(f-typeStart, len(farewell))
	if typed < 0 {
		return
	}
	const style = styleNeon + 3 // cyan
	x := left + glyphs[len(terminalWidths)].x - farewellGap - len(farewell)
	// Keep the stars off the line, so that none can be taken for part of it.
	for i := -1; i <= len(farewell)+1; i++ {
		s.set(x+i, bannerTop+farewellRow, ' ', stylePlain)
	}
	for i, r := range farewell[:typed] {
		s.set(x+i, bannerTop+farewellRow, r, style)
	}
	if typed < len(farewell) || f/blinkFor%2 == 0 {
		s.set(x+typed, bannerTop+farewellRow, []rune(cursor)[0], style)
	}
}
