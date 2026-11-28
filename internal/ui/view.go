package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/game"
)

const (
	helpTemplate = `Make English words from %d random letters.
Each word needs at least %d letters.
A letter can be used more than once.
A pangram uses all %d letters and scores %d bonus points.
Your rank climbs as your share of the maximum score grows.`
	splashTemplate = `▗▄▄▄▖▗▄▄▄▖▗▄▄▖ ▗▖  ▗▖▗▄▄▄▖▗▖  ▗▖ ▗▄▖ ▗▖       ▗▄▄▄▖▗▄▄▄▖▗▖  ▗▖▗▄▄▄▖
  █  ▐▌   ▐▌ ▐▌▐▛▚▞▜▌  █  ▐▛▚▖▐▌▐▌ ▐▌▐▌         █    █  ▐▛▚▞▜▌▐▌
  █  ▐▛▀▀▘▐▛▀▚▖▐▌  ▐▌  █  ▐▌ ▝▜▌▐▛▀▜▌▐▌         █    █  ▐▌  ▐▌▐▛▀▀▘
  █  ▐▙▄▄▖▐▌ ▐▌▐▌  ▐▌▗▄█▄▖▐▌  ▐▌▐▌ ▐▌▐▙▄▄▖      █  ▗▄█▄▖▐▌  ▐▌▐▙▄▄▖`
	title = "terminal time"

	// The window size assumed until the first tea.WindowSizeMsg arrives.
	defaultWidth  = 120
	defaultHeight = 40
	// Below this the layout can't fit, so View asks for a bigger terminal.
	minWidth  = 72
	minHeight = 20
	// Beyond this the layout stops growing and is centred in the window.
	maxWidth  = 110
	maxHeight = 36

	footerHeight = 1
	// paneBorder is the width or height a rounded border adds to a pane.
	paneBorder = 2
	// rightPaneWidth is the found-words pane, border included.
	rightPaneWidth   = 32
	scoreColumnWidth = 5
	// cellPadding is the padding on each side of a table cell.
	cellPadding = 1

	// inputWidth holds a word at maxInputLength and the cursor after it, so
	// the input box never wraps.
	inputWidth = maxInputLength + 1
	// inputPadding is the input box's padding, one cell on each side.
	inputPadding     = 2
	maxProgressWidth = 48
	// helpKeyGap separates the keys from their descriptions in the help text.
	helpKeyGap = 2
)

// The letter tiles form a ring: a full top and a full bottom row, and side
// rows with a tile at each end. ringSlots must equal game.LetterCount; the two
// array declarations below stop the build if they differ.
const (
	ringEdgeTiles = 3
	ringSideRows  = 2
	sideRowTiles  = 2
	ringSlots     = 2*ringEdgeTiles + sideRowTiles*ringSideRows
)

var (
	_ [ringSlots - game.LetterCount]struct{}
	_ [game.LetterCount - ringSlots]struct{}
)

// The palette. Each colour has a light and a dark terminal variant.
var (
	accent = lipgloss.AdaptiveColor{Light: "#5B3FC4", Dark: "#B9A3FF"}
	subtle = lipgloss.AdaptiveColor{Light: "#C9C2E3", Dark: "#4E4670"}
	muted  = lipgloss.AdaptiveColor{Light: "#6E6A80", Dark: "#9A96AE"}
	good   = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#56D364"}
	bad    = lipgloss.AdaptiveColor{Light: "#B42318", Dark: "#F47067"}
	warn   = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"}
	tileBg = lipgloss.AdaptiveColor{Light: "#E7E1FB", Dark: "#352D5C"}
	tileFg = lipgloss.AdaptiveColor{Light: "#3A2A8C", Dark: "#EDE7FF"}
)

var (
	paneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(subtle).
			Padding(0, 1)
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(accent)
	mutedStyle     = lipgloss.NewStyle().Foreground(muted)
	boldStyle      = lipgloss.NewStyle().Bold(true)
	goodStyle      = lipgloss.NewStyle().Bold(true).Foreground(good)
	badStyle       = lipgloss.NewStyle().Bold(true).Foreground(bad)
	reasonStyle    = lipgloss.NewStyle().Italic(true).Foreground(warn)
	pangramStyle   = lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(warn).Padding(0, 1)
	rankUpStyle    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	errorStyle     = lipgloss.NewStyle().Foreground(bad)
	cursorStyle    = lipgloss.NewStyle().Foreground(accent)
	smallTileStyle = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(tileFg).Background(tileBg)
	bigTileStyle   = smallTileStyle.UnsetBackground().Border(lipgloss.RoundedBorder()).BorderForeground(accent)
	// Width includes the padding, but not the border.
	inputStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1).
			Width(inputWidth + inputPadding)
)

var reactions = map[game.Outcome]string{
	game.Accepted:     `\o/`,
	game.AlreadyFound: "(╯°□°）╯︵ ┻━┻",
	game.NotAWord:     "(✖╭╮✖)",
	game.TooShort:     "(・_・;)",
}

// pangramBanner celebrates a pangram below the previous word.
var pangramBanner = fmt.Sprintf("★ PANGRAM! +%d bonus ★", game.PangramBonus)

// pangramMark precedes a pangram in the found-words table. It goes first so
// that the table cutting a long word short never hides it.
const pangramMark = "★ "

// reasons says why a word didn't score. Accepted has none.
var reasons = map[game.Outcome]string{
	game.AlreadyFound: "already found",
	game.NotAWord:     "not in the word list",
	game.TooShort:     fmt.Sprintf("too short, needs at least %d letters", game.MinWordLength),
}

// Key hints for the footer of each page. "any letter" is only a label: the
// footer shows these bindings but nothing matches keys against them.
var (
	mainKeys = []key.Binding{
		hint("ctrl+s", "shuffle"),
		hint("ctrl+n", "new game"),
		hint("ctrl+h", "help"),
		hint("ctrl+q", "quit"),
	}
	splashKeys       = []key.Binding{hint("any letter", "start"), hint("ctrl+q", "quit")}
	loadingKeys      = []key.Binding{hint("ctrl+q", "quit")}
	helpKeys         = []key.Binding{hint("any letter", "back to the game"), hint("ctrl+q", "quit")}
	confirmationKeys = []key.Binding{hint("y", "new game"), hint("n", "keep playing"), hint("ctrl+q", "quit")}
)

func newFooter() help.Model {
	h := help.New()
	h.Styles.ShortKey = lipgloss.NewStyle().Bold(true).Foreground(accent)
	h.Styles.ShortDesc = mutedStyle
	h.Styles.ShortSeparator = lipgloss.NewStyle().Foreground(subtle)
	h.Styles.Ellipsis = h.Styles.ShortSeparator
	return h
}

func hint(keys, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(keys), key.WithHelp(keys, desc))
}

// newHistoryTable returns an empty found-words table. resize sets its columns
// and height.
func newHistoryTable() table.Model {
	return table.New(
		table.WithStyles(table.Styles{
			Header: lipgloss.NewStyle().
				Bold(true).
				Foreground(muted).
				BorderStyle(lipgloss.NormalBorder()).
				BorderBottom(true).
				BorderForeground(subtle).
				Padding(0, cellPadding),
			Cell:     lipgloss.NewStyle().Padding(0, cellPadding),
			Selected: lipgloss.NewStyle().Bold(true).Foreground(accent),
		}),
	)
}

// frame is the size of the layout: the window, clamped to maxWidth and
// maxHeight.
type frame struct {
	width, height int
}

func (m *Model) frame() frame {
	return frame{width: min(m.width, maxWidth), height: min(m.height, maxHeight)}
}

func (f frame) paneHeight() int { return f.height - footerHeight }
func (f frame) leftWidth() int  { return f.width - rightPaneWidth }

// innerWidth is the room for content in a pane width w wide.
func innerWidth(w int) int { return w - paneStyle.GetHorizontalFrameSize() }

// resize fits the found-words table and the progress bar to the window.
func (m *Model) resize() {
	f := m.frame()
	inner := innerWidth(rightPaneWidth)
	m.history.SetColumns([]table.Column{
		// Two columns, each padded on both sides.
		{Title: "Word", Width: inner - scoreColumnWidth - 4*cellPadding},
		{Title: "Score", Width: scoreColumnWidth},
	})
	m.history.SetHeight(max(f.paneHeight()-paneBorder, 0))
	m.progress.Width = min(innerWidth(f.leftWidth()), maxProgressWidth)
	m.footer.Width = f.width
}

// tooSmall reports whether the window is below the minimum size.
func (m *Model) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

// View renders the current page.
func (m *Model) View() string {
	if m.tooSmall() {
		msg := fmt.Sprintf("Please enlarge the terminal\nto at least %d×%d (it is %d×%d)",
			minWidth, minHeight, m.width, m.height)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			reasonStyle.Width(m.width).Align(lipgloss.Center).Render(msg))
	}

	switch m.page {
	case helpPage:
		return m.place(m.singlePane(m.helpText()), helpKeys)
	case confirmationPage:
		return m.place(m.singlePane(m.confirm.View()), confirmationKeys)
	case splashPage:
		return m.splashView()
	case mainPage:
	}
	return m.mainView()
}

// keyList lists every key for the help text.
var keyList = [][2]string{
	{keyEnter, "submit a word"},
	{keyBackspace, "delete a letter"},
	{"ctrl+s", "shuffle the letters"},
	{"ctrl+n", "start a new game"},
	{"ctrl+h", "show this help"},
	{"ctrl+q", "quit"},
}

func (m *Model) helpText() string {
	keyWidth := 0
	for _, k := range keyList {
		keyWidth = max(keyWidth, len(k[0]))
	}
	keyStyle := titleStyle.Width(keyWidth + helpKeyGap)
	lines := make([]string, len(keyList))
	for i, k := range keyList {
		lines[i] = keyStyle.Render(k[0]) + k[1]
	}
	return fmt.Sprintf(helpTemplate, game.LetterCount, game.MinWordLength, game.LetterCount, game.PangramBonus) +
		"\n\n" + block(strings.Join(lines, "\n"))
}

func (m *Model) splashView() string {
	postfix, keys := "Press any letter key to begin your game", splashKeys
	if m.dict == nil {
		postfix, keys = "Loading dictionary...", loadingKeys
	}
	body := m.helpText() + "\n\n" + titleStyle.Render(postfix)
	content := block(titleStyle.Render(splashTemplate)) + "\n\n" + body
	// Drop the banner when the window is too short for it.
	if lipgloss.Height(content) > m.frame().paneHeight()-paneBorder {
		content = titleStyle.Render(title) + "\n\n" + body
	}
	return m.place(m.singlePane(content), keys)
}

// place stacks the page above its key-hint footer and centres both in the
// window.
func (m *Model) place(page string, keys []key.Binding) string {
	footer := m.footer.ShortHelpView(keys)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center, page, footer))
}

// singlePane renders content centred in one pane as wide as the frame.
func (m *Model) singlePane(content string) string {
	f := m.frame()
	return centredPane(f.width, f.paneHeight(), content)
}

// centredPane renders content in a pane width by height cells, border
// included, with each line centred. Content too tall for the pane loses its
// last lines, because Height only pads and a taller pane would overflow the
// window.
func centredPane(width, height int, content string) string {
	inner := height - paneBorder
	lines := strings.Split(centre(innerWidth(width), content), "\n")
	if len(lines) > inner {
		lines = lines[:max(inner, 0)]
	}
	return paneStyle.
		Width(width - paneBorder).
		Height(inner).
		AlignVertical(lipgloss.Center).
		Render(strings.Join(lines, "\n"))
}

// centre wraps s to width and centres each line.
func centre(width int, s string) string {
	// lipgloss wraps with ansi.Wrap, which drops spaces at the very end of
	// the string. That would shift the last line of a block, so add a line
	// for it to drop and cut that line off again.
	c := lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Render(s + "\n")
	return c[:strings.LastIndex(c, "\n")]
}

// block pads every line of s to the same width, so that centring s keeps its
// lines aligned with each other.
func block(s string) string { return lipgloss.NewStyle().Width(lipgloss.Width(s)).Render(s) }

// mainLayout is one way to arrange the main page. mainView uses the first
// that fits the window.
type mainLayout struct {
	bigTiles bool
	spacious bool // a title, and blank lines between sections
}

var mainLayouts = []mainLayout{{bigTiles: true, spacious: true}, {bigTiles: true}, {}}

func (m *Model) mainView() string {
	f := m.frame()
	innerHeight := f.paneHeight() - paneBorder

	var left string
	for _, l := range mainLayouts {
		left = m.scoreboard(l)
		// The pane wraps long lines, so measure the content wrapped.
		if lipgloss.Height(centre(innerWidth(f.leftWidth()), left)) <= innerHeight {
			break
		}
	}

	leftPane := centredPane(f.leftWidth(), f.paneHeight(), left)
	rightPane := paneStyle.
		Width(rightPaneWidth - paneBorder).
		Height(innerHeight).
		Render(m.history.View())
	return m.place(lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane), mainKeys)
}

func (m *Model) scoreboard(l mainLayout) string {
	progressPercent := 0.0
	if m.game.MaxScore() > 0 {
		progressPercent = float64(m.game.Score()) / float64(m.game.MaxScore())
	}

	sections := []string{
		m.ring(l.bigTiles),
		m.inputBox() + "\n" + m.styledPreviousWord(),
		block(m.stats()),
		m.progress.ViewAs(progressPercent),
	}
	if m.answerErr != nil {
		sections = append(sections, errorStyle.Render(fmt.Sprintf("Error %v", m.answerErr)))
	}
	sep := "\n"
	if l.spacious {
		sections = append([]string{titleStyle.Render(title)}, sections...)
		sep = "\n\n"
	}
	return strings.Join(sections, sep)
}

// stats lists the round's counts and rank. Most rounds have no pangram, so the
// pangram count is left out of those.
func (m *Model) stats() string {
	lines := []string{
		stat("Words found", m.game.FoundCount(), m.game.AnswerCount()),
		stat("Total score", m.game.Score(), m.game.MaxScore()),
	}
	if m.game.PangramCount() > 0 {
		lines = append(lines, stat("Pangrams", m.game.FoundPangramCount(), m.game.PangramCount()))
	}
	lines = append(lines, mutedStyle.Render("Rank: ")+boldStyle.Render(m.game.Rank().Name))
	if next, need, ok := m.game.NextRank(); ok {
		lines = append(lines, mutedStyle.Render("Next: ")+boldStyle.Render(next.Name)+
			mutedStyle.Render(fmt.Sprintf(" in %d", need)))
	}
	return strings.Join(lines, "\n")
}

func stat(label string, n, of int) string {
	return mutedStyle.Render(label+": ") + boldStyle.Render(fmt.Sprintf("%d / %d", n, of))
}

// ring draws the letters as tiles in a ring. Big tiles have a border; small
// ones are a coloured block.
func (m *Model) ring(big bool) string {
	style, gap := smallTileStyle, " "
	if big {
		style, gap = bigTileStyle, "  "
	}
	letters := m.game.Letters()
	tiles := make([]string, len(letters))
	for i, r := range letters {
		tiles[i] = style.Render(strings.ToUpper(string(r)))
	}

	row := func(t []string) string {
		var parts []string
		for i, tile := range t {
			if i > 0 {
				parts = append(parts, gap)
			}
			parts = append(parts, tile)
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	}

	top := row(tiles[:ringEdgeTiles])
	rows := []string{top}
	// A side row is a tile at each end with a hole between them.
	hole := strings.Repeat(" ", lipgloss.Width(top)-sideRowTiles*lipgloss.Width(tiles[0]))
	for i := range ringSideRows {
		j := ringEdgeTiles + sideRowTiles*i
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, tiles[j], hole, tiles[j+1]))
	}
	rows = append(rows, row(tiles[ringEdgeTiles+sideRowTiles*ringSideRows:]))
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// inputBox shows what the player has typed, followed by a cursor.
func (m *Model) inputBox() string {
	s := boldStyle.Render(m.input) + cursorStyle.Render("▌")
	if m.input == "" {
		s += mutedStyle.Render("type a word")
	}
	return inputStyle.Render(s)
}

// styledPreviousWord describes the last submitted word, in green if it
// scored and in red if it didn't, with its notes on a line below it.
func (m *Model) styledPreviousWord() string {
	if m.last == nil {
		return ""
	}
	head, notes := m.previousWordParts()
	s := badStyle.Render(head)
	if m.last.Outcome == game.Accepted {
		s = goodStyle.Render(head)
	}
	if len(notes) == 0 {
		return s
	}
	styled := make([]string, len(notes))
	for i, n := range notes {
		styled[i] = n.style.Render(n.text)
	}
	return s + "\n" + strings.Join(styled, " ")
}

// note is a styled remark below the previous word.
type note struct {
	text  string
	style lipgloss.Style
}

// previousWordParts returns the last submitted word with its points and
// reaction, and its notes: the reason a word didn't score, or for one that
// did, a pangram banner, a new rank, both or neither.
func (m *Model) previousWordParts() (string, []note) {
	if m.last == nil {
		return "", nil
	}
	head := fmt.Sprintf("Previous word: %s (%d) %s", m.last.Word, m.last.Points, reactions[m.last.Outcome])
	if m.last.Outcome != game.Accepted {
		return head, []note{{reasons[m.last.Outcome], reasonStyle}}
	}
	var notes []note
	if m.last.Pangram {
		notes = append(notes, note{pangramBanner, pangramStyle})
	}
	if m.last.RankUp {
		notes = append(notes, note{"rank up! " + m.game.Rank().Name, rankUpStyle})
	}
	return head, notes
}
