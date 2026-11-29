package ui

import (
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/scores"
)

// The table of the best rounds. A round that ends with a score good enough
// for it asks for the player's initials on the summary page, as an arcade
// machine does. A round that the player quits instead goes in under the
// initials entered last, so the table and the high score agree.

const (
	// initialsLength is how many initials a player enters.
	initialsLength = 3
	// noInitials stands for a player who has never entered any.
	noInitials = "???"
	// oldInitials stands for the high score from before the table was kept.
	oldInitials = "---"
	// notPlaced is Model.tablePlace for a round that isn't in the table.
	notPlaced = -1

	initialsPrompt = "ENTER YOUR INITIALS"
	tableTitle     = "HIGH SCORES"
	blank          = "_"
)

// ordinals name the places in the table.
var ordinals = [scores.TableSize]string{"1ST", "2ND", "3RD", "4TH", "5TH"}

// openSummary shows the summary of the round, and asks for initials if its
// score belongs in the table.
func (m *Model) openSummary() {
	m.page = summaryPage
	m.confirm = nil
	if _, ok := m.scores.Place(m.game.Score()); ok && !m.tabled {
		m.entering = true
		m.initials = m.scores.Initials
	}
}

// updateSummary handles a key on the summary page. Only enter moves on, so a
// key pressed too often on the way here, such as a second y, can't skip the
// summary. While the initials are asked for, enter saves them instead, and
// it takes another to start the next round.
func (m *Model) updateSummary(key tea.KeyMsg) {
	if !m.entering {
		if key.String() == keyEnter {
			m.newRound()
		}
		return
	}
	switch key.Type { //nolint:exhaustive // every other key is ignored
	case tea.KeyEnter:
		if m.initials != "" {
			m.tableRound(m.initials)
		}
	case tea.KeyBackspace:
		if m.initials != "" {
			m.initials = m.initials[:len(m.initials)-1]
		}
	case tea.KeyRunes:
		for _, r := range key.Runes {
			if r <= unicode.MaxASCII && unicode.IsLetter(r) && len(m.initials) < initialsLength {
				m.initials += string(unicode.ToUpper(r))
			}
		}
	}
}

// tableRound puts the round in the table under name, if it is good enough,
// and saves the scores. A round goes in only once.
func (m *Model) tableRound(name string) {
	m.entering = false
	if m.tabled {
		return
	}
	m.tabled = true
	place, ok := m.scores.Add(name, m.game.Score())
	if !ok {
		return
	}
	m.tablePlace = place
	m.scores.Initials = name
	m.saveScores()
}

// closeRound puts a round that the player is leaving in the table, under
// the initials typed so far or, failing that, the ones entered last.
func (m *Model) closeRound() {
	if m.game == nil {
		return
	}
	name := m.scores.Initials
	if m.entering && m.initials != "" {
		name = m.initials
	}
	if name == "" {
		name = noInitials
	}
	m.tableRound(name)
}

// initialsLine asks for the initials and shows the ones typed so far.
func (m *Model) initialsLine() string {
	typed := strings.Split(m.initials, "")
	for len(typed) < initialsLength {
		typed = append(typed, blank)
	}
	return hiScoreStyle.Render(initialsPrompt+"  ") + digitStyle.Render(strings.Join(typed, " "))
}

// placeLine is the round's line in the table, for the summary.
func (m *Model) placeLine() string {
	return tableLine(m.tablePlace, m.scores.Table[m.tablePlace], hiScoreStyle)
}

// tableLine is one line of the table: the place, the initials and the score.
func tableLine(place int, e scores.Entry, style lipgloss.Style) string {
	name := e.Name
	if name == "" {
		name = oldInitials
	}
	return style.Render(fmt.Sprintf("%s  %-*s  ", ordinals[place], initialsLength, name)) +
		digitStyle.Render(arcadeScore(e.Score))
}

// The splash page shows its help for helpLoops loops of the intro and then
// the table for one, and so on.
const helpLoops = 2

// attract is what the splash page shows below the intro: help, or in its
// turn the table, in as many lines so that nothing else moves. The help
// stays when there is no table yet or it is too short to hold one.
func (m *Model) attract(help string) string {
	table := m.tableView()
	height := lipgloss.Height(help)
	if table == "" || lipgloss.Height(table) > height || m.intro/loopFrames%(helpLoops+1) < helpLoops {
		return help
	}
	return lipgloss.PlaceVertical(height, lipgloss.Center, block(table))
}

// tableView is the table of the best rounds, a neon colour to each place.
// It is empty until a round is in the table.
func (m *Model) tableView() string {
	if len(m.scores.Table) == 0 {
		return ""
	}
	lines := make([]string, len(m.scores.Table))
	for i, e := range m.scores.Table {
		lines[i] = tableLine(i, e, neonStyle(i))
	}
	title := hiScoreStyle.Width(lipgloss.Width(lines[0])).Align(lipgloss.Center).Render(tableTitle)
	return title + "\n\n" + strings.Join(lines, "\n")
}
