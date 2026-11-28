package ui

import (
	"fmt"
	"strings"
)

// summaryView sums up the round that the player chose to end: the score and
// the rank reached, the words found, and the answers missed, grouped like
// the sidebar.
func (m *Model) summaryView() string {
	f := m.frame()
	width := min(innerWidth(f.width), summaryWidth)
	head := []string{
		titleStyle.Render("Round over"),
		"",
		mutedStyle.Render("Score ") + boldStyle.Render(fmt.Sprintf("%d / %d", m.game.Score(), m.game.MaxScore())) +
			mutedStyle.Render(" · Rank ") + boldStyle.Render(m.game.Rank().Name),
	}
	head = append(head, m.countLines(width)...)
	missed := m.game.Missed()
	switch {
	case m.game.AnswerCount() == 0:
		head = append(head, "", mutedStyle.Render("No words were possible this round."))
	case len(missed) == 0:
		head = append(head, "", goodStyle.Render("You found every word!"))
	default:
		head = append(head, "", boldStyle.Render(fmt.Sprintf("Missed %d", len(missed))))
	}
	lines := m.groupedLines(head, missed, width, f.paneHeight()-paneBorder)
	return block(strings.Join(lines, "\n"))
}
