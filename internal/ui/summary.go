package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const gameOverTitle = "GAME OVER"

// summaryView sums up the round that the player chose to end: the score and
// the rank reached, the words found, and the answers missed, grouped like
// the sidebar.
func (m *Model) summaryView() string {
	f := m.frame()
	width := min(innerWidth(f.width), summaryWidth)
	missed := m.game.Missed()
	head := []string{gameOver(), "", m.scoreLine()}
	if m.dailyRound {
		head = append(head, m.dailyLine())
	}
	if m.timeUp {
		head = append(head, reasonStyle.Render(timeUpNote))
	}
	if m.newRecord {
		head = append(head, hiScoreStyle.Render(hiScoreNote))
	}
	switch {
	case m.entering:
		head = append(head, m.initialsLine())
	case m.tablePlace != notPlaced:
		head = append(head, m.placeLine())
	}
	head = append(append(head, m.countLines(width)...), m.careerLines(width)...)
	lines := m.groupedLines(append(head, m.missedHead(missed)...), missed, width, f.paneHeight()-paneBorder)
	return block(strings.Join(lines, "\n"))
}

// gameOver is the summary's title, a letter in each neon colour.
func gameOver() string {
	var b strings.Builder
	for i, r := range gameOverTitle {
		b.WriteString(neonStyle(i).Render(string(r)))
	}
	return b.String()
}

// QuitSummary sums up the round in play, for main to print once the
// terminal is restored: the title, the score and the rank, every word found,
// grouped like the sidebar, and how many were missed. The missed words
// aren't listed, because there can be hundreds and they would push the rest
// off the screen. It is empty if no round has started.
func (m *Model) QuitSummary() string {
	if m.game == nil || m.leaving {
		return ""
	}
	width := min(m.width, summaryWidth)
	head := []string{titleStyle.Render(title), m.scoreLine()}
	if m.dailyRound {
		head = append(head, m.dailyLine())
	}
	head = append(append(head, m.countLines(width)...), m.careerLines(width)...)
	lines := m.groupedLines(head, m.game.Found(), width, math.MaxInt)
	return strings.Join(append(lines, m.missedHead(m.game.Missed())...), "\n")
}

// scoreLine gives the score out of the maximum and the rank reached.
func (m *Model) scoreLine() string {
	return mutedStyle.Render("Score ") + boldStyle.Render(fmt.Sprintf("%d / %d", m.game.Score(), m.game.MaxScore())) +
		mutedStyle.Render(" · Rank ") + boldStyle.Render(m.game.Rank().Name)
}

// missedHead introduces the words missed, or says why there are none.
func (m *Model) missedHead(missed []string) []string {
	switch {
	case m.game.AnswerCount() == 0:
		return []string{"", mutedStyle.Render("No words were possible this round.")}
	case len(missed) == 0:
		return []string{"", goodStyle.Render("You found every word!")}
	default:
		return []string{"", boldStyle.Render(fmt.Sprintf("Missed %d", len(missed)))}
	}
}

// careerLines sum up every round ever played, on one line of at most width
// cells; the longest word is left out where it doesn't fit. There are none
// before the first word scores.
func (m *Model) careerLines(width int) []string {
	s := m.scores.Stats
	if s.Words == 0 {
		return nil
	}
	short := fmt.Sprintf("%s rounds %d · words %d · %s%d", careerTitle, s.Rounds, s.Words, pangramMark, s.Pangrams)
	line := short + " · longest " + s.Longest
	if lipgloss.Width(line) > width {
		line = ansi.Truncate(short, width, "…")
	}
	return []string{mutedStyle.Render(line)}
}
