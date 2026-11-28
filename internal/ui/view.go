package ui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/game"
)

const (
	helpTemplate = `

You will be assigned a random collection of letters.

Use these letters to make English words.

Words must be at least %d characters long.

Press:

* backspace - delete a character
* enter - submit
* ctrl-s - shuffle the letters
* ctrl-n - start a new game
* ctrl-q - quit
	`
	splashTemplate = `
▗▄▄▄▖▗▄▄▄▖▗▄▄▖ ▗▖  ▗▖▗▄▄▄▖▗▖  ▗▖ ▗▄▖ ▗▖       ▗▄▄▄▖▗▄▄▄▖▗▖  ▗▖▗▄▄▄▖
  █  ▐▌   ▐▌ ▐▌▐▛▚▞▜▌  █  ▐▛▚▖▐▌▐▌ ▐▌▐▌         █    █  ▐▛▚▞▜▌▐▌
  █  ▐▛▀▀▘▐▛▀▚▖▐▌  ▐▌  █  ▐▌ ▝▜▌▐▛▀▜▌▐▌         █    █  ▐▌  ▐▌▐▛▀▀▘
  █  ▐▙▄▄▖▐▌ ▐▌▐▌  ▐▌▗▄█▄▖▐▌  ▐▌▐▌ ▐▌▐▙▄▄▖      █  ▗▄█▄▖▐▌  ▐▌▐▙▄▄▖
`
	// lettersTemplate arranges the letters. It has one %s per letter, so it
	// must change if game.LetterCount does.
	lettersTemplate = `
%s  %s  %s
%s     %s
%s     %s
%s  %s  %s
	`

	leftPadding = 1
	minHeight   = 40
	width       = 78

	inputWidth        = maxInputLength + 1
	progressBarMargin = 4
	scoreColumnWidth  = 5
	wordColumnWidth   = 20
)

var (
	leftStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(lipgloss.Color("#7D56F4")).
			PaddingLeft(leftPadding).
			Width(width).
			Height(minHeight)
	rightStyle  = leftStyle.Background(lipgloss.Color("#9B79F4"))
	centerStyle = lipgloss.NewStyle().
			Align(lipgloss.Center).
			Width(width).
			Background(lipgloss.Color("#000000"))
	inputStyle = lipgloss.NewStyle().
			Width(inputWidth).
			Bold(true).
			Background(lipgloss.Color("#000000")).
			MarginLeft(1)
)

var reactions = map[game.Outcome]string{
	game.Accepted:     `\o/`,
	game.AlreadyFound: "(╯°□°）╯︵ ┻━┻",
	game.NotAWord:     "(✖╭╮✖)",
	game.TooShort:     "(・_・;)",
}

// reasons says why a word didn't score. Accepted has none.
var reasons = map[game.Outcome]string{
	game.AlreadyFound: "already found",
	game.NotAWord:     "not in the word list",
	game.TooShort:     fmt.Sprintf("too short, needs at least %d letters", game.MinWordLength),
}

func newHistoryTable() table.Model {
	return table.New(
		table.WithColumns([]table.Column{
			{Title: "Word", Width: wordColumnWidth},
			{Title: "Score", Width: scoreColumnWidth},
		}),
		table.WithHeight(minHeight),
		table.WithStyles(table.Styles{
			Header: lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FAFAFA")).
				Background(lipgloss.Color("#7D56F4")),
			Cell: lipgloss.NewStyle().
				Foreground(lipgloss.Color("#7D56F4")).
				Background(lipgloss.Color("#FAFAFA")),
		}),
	)
}

// View renders the current page.
func (m *Model) View() string {
	switch m.page {
	case helpPage:
		return renderView(
			fmt.Sprintf(helpTemplate, game.MinWordLength)+"\nPress any letter key to exit this screen\n",
			"",
		)
	case confirmationPage:
		return renderView(m.confirm.View(), "")
	case splashPage:
		postfix := "Press any letter key to begin your game"
		if m.dict == nil {
			postfix = "Loading dictionary..."
		}
		return renderView(splashTemplate+fmt.Sprintf(helpTemplate, game.MinWordLength)+"\n"+postfix, "")
	case mainPage:
	}
	return m.mainView()
}

func (m *Model) mainView() string {
	letters := m.game.Letters()
	args := make([]any, len(letters))
	for i, r := range letters {
		args[i] = string(r)
	}

	progressPercent := 0.0
	if m.game.MaxScore() > 0 {
		progressPercent = float64(m.game.Score()) / float64(m.game.MaxScore())
	}

	scoreboard := fmt.Sprintf(`
Letters:
%s

%s

%s

Words found: %d / %d
Total score: %d / %d

 %s

Press:

* ctrl+h for help
`,
		centerStyle.Render(fmt.Sprintf(lettersTemplate, args...)),
		inputStyle.Render(m.input),
		m.previousWord(),
		m.game.FoundCount(), m.game.AnswerCount(),
		m.game.Score(), m.game.MaxScore(),
		m.progress.ViewAs(progressPercent),
	)
	if m.answerErr != nil {
		scoreboard += fmt.Sprintf("\nError %v\n", m.answerErr)
	}

	return renderView(scoreboard, rightStyle.Render("\n"+m.history.View()))
}

// previousWord describes the last submitted word: its points, a reaction and,
// if it didn't score, why not.
func (m *Model) previousWord() string {
	if m.last == nil {
		return ""
	}
	s := fmt.Sprintf("Previous word: %s (%d) %s", m.last.Word, m.last.Points, reactions[m.last.Outcome])
	if reason, ok := reasons[m.last.Outcome]; ok {
		s += " " + reason
	}
	return s
}

// renderView joins two panes side by side, each at least minHeight lines
// tall.
func renderView(left, right string) string {
	height := max(lipgloss.Height(left), lipgloss.Height(right), minHeight)
	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		leftStyle.PaddingLeft(0).Height(height).Render(left),
		rightStyle.PaddingLeft(0).Height(height).Render(right),
	)
}
