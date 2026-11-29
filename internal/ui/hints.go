package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/game"
)

// The hints page counts the words still to find, by first letter and by
// length, without spelling any of them out.

const (
	hintsTitle = "Words left to find"
	// hintColumn is the width of a column of counts, and hintLabel of the
	// column of first letters before them.
	hintColumn = 4
	hintLabel  = 2
	sum        = "Σ"
	nothing    = "·"
)

// hintsView is a grid of how many words are left: a row for each first
// letter and a column for each length, with the totals of both. In a window
// too narrow for every length, the last column counts the longer words too
// and its heading ends in a plus.
func (m *Model) hintsView() string {
	missed := m.game.Missed()
	if len(missed) == 0 {
		return titleStyle.Render(hintsTitle) + "\n\n" + m.missedHead(missed)[1]
	}
	longest := 0
	for _, w := range missed {
		longest = max(longest, len(w))
	}
	// Every length from the shortest word allowed gets a column, so the
	// grid keeps its shape as words are found. One more is for the totals.
	width := min(innerWidth(m.frame().width), summaryWidth)
	columns := min(longest-game.MinWordLength+1, (width-hintLabel)/hintColumn-1)
	last := game.MinWordLength + columns - 1

	counts := map[rune][]int{}
	totals := make([]int, columns+1)
	for _, w := range missed {
		first := rune(w[0])
		if counts[first] == nil {
			counts[first] = make([]int, columns+1)
		}
		col := min(len(w), last) - game.MinWordLength
		counts[first][col]++
		counts[first][columns]++
		totals[col]++
		totals[columns]++
	}

	head := make([]string, columns+1)
	for i := range columns {
		head[i] = fmt.Sprint(game.MinWordLength + i)
	}
	if last < longest {
		head[columns-1] += "+"
	}
	head[columns] = sum
	lines := []string{hintRow(" ", head, mutedStyle, mutedStyle), ""}
	for _, r := range m.sortedLetters() {
		if counts[r] != nil {
			lines = append(lines, hintRow(m.hintLetter(r), hintCells(counts[r]), boldStyle, mutedStyle))
		}
	}
	lines = append(lines, "", hintRow(mutedStyle.Render(sum), hintCells(totals), mutedStyle, boldStyle))

	out := titleStyle.Render(hintsTitle) + "\n\n" + strings.Join(lines, "\n")
	if left := m.game.PangramCount() - m.game.FoundPangramCount(); left > 0 {
		out += "\n\n" + pangramStyle.Render(fmt.Sprintf("%sPangrams left %d", pangramMark, left))
	}
	return out
}

// sortedLetters is the round's letters in alphabetical order.
func (m *Model) sortedLetters() []rune {
	letters := m.game.Letters()
	slices.Sort(letters)
	return letters
}

// hintLetter is a row's first letter, marked if it is the centre letter.
func (m *Model) hintLetter(r rune) string {
	style := boldStyle
	if r == m.game.Centre() {
		style = style.Underline(true).Foreground(centreBg)
	}
	return style.Render(strings.ToUpper(string(r)))
}

// hintCells shows each count, or a dot where there is nothing left.
func hintCells(counts []int) []string {
	cells := make([]string, len(counts))
	for i, n := range counts {
		cells[i] = nothing
		if n > 0 {
			cells[i] = fmt.Sprint(n)
		}
	}
	return cells
}

// hintRow lines up a label and its cells, the last of which is the total.
func hintRow(label string, cells []string, style, totalStyle lipgloss.Style) string {
	var b strings.Builder
	b.WriteString(label + strings.Repeat(" ", max(hintLabel-lipgloss.Width(label), 0)))
	for i, c := range cells {
		if i == len(cells)-1 {
			style = totalStyle
		}
		if c == nothing {
			style = emptyStyle
		}
		b.WriteString(strings.Repeat(" ", max(hintColumn-lipgloss.Width(c), 0)) + style.Render(c))
	}
	return b.String()
}
