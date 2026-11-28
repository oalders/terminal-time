package ui

import (
	"fmt"
	"math"
	"strings"
)

// summaryView sums up the round that the player chose to end: the score and
// the rank reached, the words found, and the answers missed, grouped like
// the sidebar.
func (m *Model) summaryView() string {
	f := m.frame()
	width := min(innerWidth(f.width), summaryWidth)
	missed := m.game.Missed()
	head := append([]string{titleStyle.Render("Round over"), "", m.scoreLine()}, m.countLines(width)...)
	lines := m.groupedLines(append(head, m.missedHead(missed)...), missed, width, f.paneHeight()-paneBorder)
	return block(strings.Join(lines, "\n"))
}

// QuitSummary sums up the round in play, for main to print once the
// terminal is restored: the title, the score and the rank, every word found,
// grouped like the sidebar, and how many were missed. The missed words
// aren't listed, because there can be hundreds and they would push the rest
// off the screen. It is empty if no round has started.
func (m *Model) QuitSummary() string {
	if m.game == nil {
		return ""
	}
	width := min(m.width, summaryWidth)
	head := append([]string{titleStyle.Render(title), m.scoreLine()}, m.countLines(width)...)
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
