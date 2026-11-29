package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/game"
)

const (
	helpTemplate = `Make English words from %d random letters.
Each word needs at least %d letters.
A letter can be used more than once.
A word that uses the centre letter scores %d bonus points.
A pangram uses all %d letters and scores %d bonus points.
It uses the centre letter too, so it gets both bonuses.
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
	minWidth  = 44
	minHeight = 20
	// Beyond this the layout stops growing and is centred in the window.
	maxWidth  = 110
	maxHeight = 36
	// From this width the board and the sidebar sit side by side; below it
	// they are stacked.
	wideWidth = 80

	headerHeight = 1
	footerHeight = 1
	// paneBorder is the width or height a rounded border adds to a pane.
	paneBorder = 2
	// sidebarWidth is the found-words pane in the wide layout, border
	// included.
	sidebarWidth = 34
	// minSidebarHeight is the shortest the stacked layout lets the sidebar
	// be, border included: room for its title and one line of words.
	minSidebarHeight = 4
	// columnGap separates the sidebar's columns of words.
	columnGap = 2

	// inputWidth is the cells for the word being typed and the cursor. A
	// longer word shows its end, so the box keeps its size.
	inputWidth = 20
	// tileGap separates the tiles in a row of the hive.
	tileGap        = 1
	maxLadderWidth = 48
	// maxErrorLines caps the answer-file error on the board, so a long one
	// can't push the game out of the pane.
	maxErrorLines = 2
	// summaryWidth caps the summary's width, so its columns of words stay
	// easy to read in a wide window.
	summaryWidth = 64
	// helpKeyGap separates the keys from their descriptions in the help text.
	helpKeyGap = 2
)

// hiveRows lays the letter tiles out in a 3×3 block around the centre
// letter, which is game.Letters()[0]: each row lists the index in Letters of
// its tiles, and the centre is in the middle. hiveSlots must equal
// game.LetterCount; the two array declarations below stop the build if they
// differ, and TestHiveOrder checks hiveRows.
var hiveRows = [][]int{{1, 2, 3}, {4, 0, 5}, {6, 7, 8}}

const hiveSlots = 9

var (
	_ [hiveSlots - game.LetterCount]struct{}
	_ [game.LetterCount - hiveSlots]struct{}
)

var (
	paneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(subtle).
			Padding(0, 1)
	headerStyle = lipgloss.NewStyle().Padding(0, 1)
	// The parts of the header and of the intro's score line.
	playerStyle  = lipgloss.NewStyle().Bold(true).Foreground(neonCoral)
	rankStyle    = lipgloss.NewStyle().Bold(true).Foreground(neonCyan)
	hiScoreStyle = lipgloss.NewStyle().Bold(true).Foreground(neonYellow)
	digitStyle   = lipgloss.NewStyle().Bold(true).Foreground(flashFg)
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(accent)
	mutedStyle   = lipgloss.NewStyle().Foreground(muted)
	boldStyle    = lipgloss.NewStyle().Bold(true)
	goodStyle    = lipgloss.NewStyle().Bold(true).Foreground(good)
	badStyle     = lipgloss.NewStyle().Bold(true).Foreground(bad)
	reasonStyle  = lipgloss.NewStyle().Italic(true).Foreground(warn)
	// pangramStyle marks the pangram banner; pangramWordStyle a pangram in
	// the sidebar.
	pangramStyle     = lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(warn).Padding(0, 1)
	pangramWordStyle = lipgloss.NewStyle().Bold(true).Foreground(warn)
	centreStyle      = lipgloss.NewStyle().Bold(true).Foreground(centreBg)
	latestStyle      = lipgloss.NewStyle().Bold(true).Foreground(accent)
	rankUpStyle      = lipgloss.NewStyle().Bold(true).Foreground(accent)
	errorStyle       = lipgloss.NewStyle().Foreground(bad)
	cursorStyle      = lipgloss.NewStyle().Foreground(accent)
	emptyStyle       = lipgloss.NewStyle().Foreground(subtle)
	smallTileStyle   = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(tileFg).Background(tileBg)
	bigTileStyle     = smallTileStyle.UnsetBackground().Border(lipgloss.RoundedBorder()).BorderForeground(accent)
	// The centre letter's tile is filled with the centre colour, and a big
	// one has a thick border, so it stands out even while the tiles flash.
	smallCentreTileStyle = smallTileStyle.Foreground(centreFg).Background(centreBg)
	bigCentreTileStyle   = smallCentreTileStyle.Border(lipgloss.ThickBorder()).BorderForeground(centreBg)
	// Width includes the padding, but not the border.
	inputStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1).
			Width(inputWidth + 2) //nolint:mnd // The padding on each side.
)

var reactions = map[game.Outcome]string{
	game.Accepted:     `\o/`,
	game.AlreadyFound: "(╯°□°）╯︵ ┻━┻",
	game.NotAWord:     "(✖╭╮✖)",
	game.TooShort:     "(・_・;)",
}

// pangramBanner celebrates a pangram below its toast.
var pangramBanner = fmt.Sprintf("★ PANGRAM! +%d bonus ★", game.PangramBonus)

// hiScoreNote says, below a word's toast and in the summary, that the round
// has beaten the high score.
const (
	hiScoreNote = "NEW HI-SCORE!"
	dailyTitle  = "DAILY PUZZLE"
	careerTitle = "All time:"
	timeLabel   = "TIME"
	timeUpNote  = "TIME UP!"
	// lastSeconds is how many seconds from the end the clock turns red.
	lastSeconds      = 10
	secondsPerMinute = 60
)

// centreNote notes a word's centre letter bonus below its toast.
var centreNote = fmt.Sprintf("centre letter +%d", game.CentreBonus)

// pangramMark precedes a pangram in the sidebar. ★ is three bytes but one
// cell wide, so widths are measured with lipgloss.Width rather than len.
const pangramMark = "★ "

// reasons says why a word didn't score. Accepted has none.
var reasons = map[game.Outcome]string{
	game.AlreadyFound: "already found",
	game.NotAWord:     "not in the word list",
	game.TooShort:     fmt.Sprintf("too short, needs at least %d letters", game.MinWordLength),
}

// Key hints for the footer of each page. "any key" is only a label: the
// footer shows these bindings but nothing matches keys against them.
var (
	mainKeys = []key.Binding{
		hint(keyEnter, "submit"),
		hint("ctrl+s", "shuffle"),
		hint("ctrl+n", "new"),
		hint("ctrl+t", "hints"),
		hint("ctrl+h", "help"),
		hint("ctrl+q", "quit"),
	}
	splashKeys       = []key.Binding{hint("any key", "start"), hint("ctrl+q", "quit")}
	loadingKeys      = []key.Binding{hint("ctrl+q", "quit")}
	helpKeys         = []key.Binding{hint("any key", "back to the game"), hint("ctrl+q", "quit")}
	confirmationKeys = []key.Binding{hint("y", "new game"), hint("n", "keep playing"), hint("ctrl+q", "quit")}
	quitKeys         = []key.Binding{hint("any key", "exit")}
	summaryKeys      = []key.Binding{hint(keyEnter, "next round"), hint("ctrl+q", "quit")}
	initialsKeys     = []key.Binding{hint("a-z", "initials"), hint(keyEnter, "save"), hint("ctrl+q", "quit")}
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

// frame is the size of the layout: the window, clamped to maxWidth and
// maxHeight.
type frame struct {
	width, height int
}

func (m *Model) frame() frame {
	return frame{width: min(m.width, maxWidth), height: min(m.height, maxHeight)}
}

// paneHeight is the room for a page between the footer and, on the main
// page, the header.
func (f frame) paneHeight() int { return f.height - footerHeight }
func (f frame) bodyHeight() int { return f.paneHeight() - headerHeight }
func (f frame) wide() bool      { return f.width >= wideWidth }

// innerWidth is the room for content in a pane width w wide.
func innerWidth(w int) int { return w - paneStyle.GetHorizontalFrameSize() }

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
	case hintPage:
		return m.place(m.singlePane(m.hintsView()), helpKeys)
	case helpPage:
		return m.place(m.singlePane(m.helpText()), helpKeys)
	case confirmationPage:
		return m.place(m.singlePane(m.confirm.View()), confirmationKeys)
	case summaryPage:
		keys := summaryKeys
		if m.entering {
			keys = initialsKeys
		}
		return m.place(m.singlePane(m.summaryView()), keys)
	case quitPage:
		return m.outroView()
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
	{"ctrl+t", "count the words left"},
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
	return rulesText() + "\n\n" + block(strings.Join(lines, "\n"))
}

// rulesText is the rules of the game.
func rulesText() string {
	return fmt.Sprintf(helpTemplate, game.LetterCount, game.MinWordLength, game.CentreBonus,
		game.LetterCount, game.PangramBonus)
}

// splashView renders the intro above as much of the help as fits: all of
// it, only the rules, or none. The intro alone fits a window of the minimum
// height. A window too narrow for the banner gets a plain title instead.
// The prompt comes last and is always shown.
func (m *Model) splashView() string {
	keys := splashKeys
	if m.dict == nil {
		keys = loadingKeys
	}
	prompt := m.splashPrompt()
	f := m.frame()
	width := innerWidth(f.width)
	intro := titleStyle.Render(title)
	if width >= bannerWidth {
		intro = m.introView(width)
	}
	content := intro + "\n\n" + prompt
	for _, help := range []string{m.helpText(), rulesText()} {
		with := intro + "\n\n" + help + "\n\n" + prompt
		if lipgloss.Height(centre(width, with)) <= f.paneHeight()-paneBorder {
			content = intro + "\n\n" + m.attract(help) + "\n\n" + prompt
			break
		}
	}
	return m.place(m.singlePane(content), keys)
}

// place stacks the page above its key-hint footer and centres both in the
// window.
func (m *Model) place(page string, keys []key.Binding) string {
	footer := m.footerView(keys)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center, page, footer))
}

// footerView renders as many of keys as fit in the frame. help.Model cuts
// the list at its Width only when an ellipsis fits too, and otherwise
// renders every key, so the footer's Width stays 0 and keys that don't fit
// are dropped here.
// The first and the last keys (submit and quit on the main page) matter
// most, so the ones before the last go first. When only those two are left
// and still don't fit, the last goes, then the first.
func (m *Model) footerView(keys []key.Binding) string {
	keys = slices.Clone(keys)
	for {
		v := m.footer.ShortHelpView(keys)
		if lipgloss.Width(v) <= m.frame().width || len(keys) == 0 {
			return v
		}
		// Drop the key before the last. With two keys or fewer, that would
		// be the first, so drop the last instead.
		drop := max(len(keys)-2, 0) //nolint:mnd // the one before the last
		if drop == 0 {
			drop = len(keys) - 1
		}
		keys = slices.Delete(keys, drop, drop+1)
	}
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
	return paneStyle.
		Width(width - paneBorder).
		Height(height - paneBorder).
		AlignVertical(lipgloss.Center).
		Render(cutLines(centre(innerWidth(width), content), height-paneBorder))
}

// clip wraps s to width and keeps at most n lines. A cut ends with an
// ellipsis, so it can't be mistaken for the whole of s.
func clip(s string, width, n int) string {
	lines := strings.Split(lipgloss.NewStyle().Width(width).Render(s), "\n")
	if len(lines) <= n || n < 1 || width < 2 {
		return s
	}
	lines = lines[:n]
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	lines[n-1] = lipgloss.NewStyle().MaxWidth(width-1).Render(lines[n-1]) + "…"
	return strings.Join(lines, "\n")
}

// cutLines keeps at most n lines of s.
func cutLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:max(n, 0)]
	}
	return strings.Join(lines, "\n")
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

// boardLayout is one way to arrange the board. mainView uses the first that
// fits.
type boardLayout struct {
	bigTiles bool
	spacious bool // blank lines between sections
}

var boardLayouts = []boardLayout{{bigTiles: true, spacious: true}, {bigTiles: true}, {}}

// mainView renders the header, then the board and the sidebar side by side
// in a wide window or stacked in a narrow one. The board takes the first of
// boardLayouts that fits, or the last if none does.
func (m *Model) mainView() string {
	f := m.frame()
	body := f.bodyHeight()

	var page string
	if f.wide() {
		boardWidth := f.width - sidebarWidth
		var content string
		for _, l := range boardLayouts {
			// The pane wraps long lines, so measure the content wrapped.
			content = m.board(l, innerWidth(boardWidth))
			if lipgloss.Height(centre(innerWidth(boardWidth), content)) <= body-paneBorder {
				break
			}
		}
		page = lipgloss.JoinHorizontal(lipgloss.Top,
			centredPane(boardWidth, body, content),
			m.sidebar(sidebarWidth, body))
	} else {
		var content string
		var boardHeight int
		for _, l := range boardLayouts {
			content = m.board(l, innerWidth(f.width))
			boardHeight = lipgloss.Height(centre(innerWidth(f.width), content)) + paneBorder
			if body-boardHeight >= minSidebarHeight {
				break
			}
		}
		boardHeight = min(boardHeight, body-minSidebarHeight)
		page = lipgloss.JoinVertical(lipgloss.Left,
			centredPane(f.width, boardHeight, content),
			m.sidebar(f.width, body-boardHeight))
	}
	return m.place(lipgloss.JoinVertical(lipgloss.Left, m.header(f.width), page), mainKeys)
}

// header is the line across the top of an arcade screen: the score out of
// the maximum, the rank and the high score. The score counts up to the
// game's after a word scores (see stepFx), and the high score keeps up with
// it once the round passes the record. The high score loses its full label,
// then goes, when the line is too narrow for all three.
func (m *Model) header(width int) string {
	inner := width - headerStyle.GetHorizontalFrameSize()
	left := playerStyle.Render(onePlayer+" ") + digitStyle.Render(arcadeScore(m.shownScore)) +
		mutedStyle.Render(" / "+arcadeScore(m.game.MaxScore()))
	rank := rankStyle.Render(m.game.Rank().Name)
	var right string
	// A round against the clock shows the time left where the high score is.
	labels, value, valueStyle := []string{hiScoreLabel, "HI", ""}, arcadeScore(max(m.record, m.shownScore)), digitStyle
	if m.timer > 0 {
		labels, value = []string{timeLabel, ""}, m.clock()
		if m.timeLeft <= lastSeconds {
			valueStyle = reasonStyle
		}
	}
	for _, label := range labels {
		right = ""
		if label != "" {
			right = hiScoreStyle.Render(label+" ") + valueStyle.Render(value)
		}
		if lipgloss.Width(left)+lipgloss.Width(rank)+lipgloss.Width(right)+2 <= inner {
			break
		}
	}
	// Centre the rank in the line, unless the score is in the way. Without
	// a high score, the rank may go as far right as the line does.
	free := inner - lipgloss.Width(left) - lipgloss.Width(rank) - lipgloss.Width(right)
	leftGap := min(max((inner-lipgloss.Width(rank))/2-lipgloss.Width(left), 1), free-min(lipgloss.Width(right), 1))
	line := left + strings.Repeat(" ", max(leftGap, 0)) + rank + strings.Repeat(" ", max(free-leftGap, 0)) + right
	return headerStyle.Width(width).MaxWidth(width).Render(line)
}

// arcadeScore pads a score with zeros, as an arcade machine shows it.
func arcadeScore(n int) string { return fmt.Sprintf("%06d", n) }

// board is the hive of letters, the input below it, the toast and the rank
// ladder.
func (m *Model) board(l boardLayout, width int) string {
	sections := []string{
		m.hive(l.bigTiles),
		m.inputBox(),
		m.toastView(width),
		m.ladder(min(width, maxLadderWidth)),
	}
	if m.answerErr != nil {
		msg := clip(fmt.Sprintf("Error %v", m.answerErr), width, maxErrorLines)
		sections = append(sections, errorStyle.Render(msg))
	}
	sep := "\n"
	if l.spacious {
		sep = "\n\n"
	}
	return strings.Join(sections, sep)
}

// hive draws the letters as tiles around the centre letter, in the rows of
// hiveRows.
func (m *Model) hive(big bool) string {
	letters := m.game.Letters()
	space := strings.Repeat(" ", tileGap)
	rows := make([]string, len(hiveRows))
	for i, row := range hiveRows {
		var parts []string
		for j, k := range row {
			s := m.tileStyle(big, k == 0, k)
			if j > 0 {
				parts = append(parts, space)
			}
			parts = append(parts, s.Render(strings.ToUpper(string(letters[k]))))
		}
		rows[i] = lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// inputBox shows what the player has typed, followed by a cursor. A word too
// long for the box shows its end, after an ellipsis.
func (m *Model) inputBox() string {
	shown := m.input
	if room := inputWidth - 1; len(shown) > room {
		shown = "…" + shown[len(shown)-room+1:]
	}
	s := boldStyle.Render(shown) + cursorStyle.Render("▌")
	if m.input == "" {
		s += mutedStyle.Render("type a word")
	}
	if m.shake == 0 {
		return inputStyle.Render(s)
	}
	// The board centres the box, so padding on one side moves it half as
	// far to the other.
	box := lipgloss.NewStyle().PaddingLeft(shakeShift)
	if m.shake%2 == 0 {
		box = lipgloss.NewStyle().PaddingRight(shakeShift)
	}
	return box.Render(inputStyle.BorderForeground(bad).Render(s))
}

// shakeShift is the padding that moves the shaking input box by one cell.
const shakeShift = 2

// ladder draws the rank ladder: a bar width cells wide, filled to the share
// of the maximum score, with a marker at each rank's threshold, and a label
// below it with the rank and the points to the next one.
func (m *Model) ladder(width int) string {
	// Every marker needs a cell of its own.
	width = max(width, len(game.Ranks()))
	share := 0.0
	if m.game.MaxScore() > 0 {
		share = float64(m.game.Score()) / float64(m.game.MaxScore())
	}
	filled := int(share * float64(width))
	// The filled part runs through the neon colours from one end of the
	// ladder to the other, so climbing it earns new ones.
	filledStyle := func(i int) lipgloss.Style { return neonStyle(i * len(neon) / width) }
	cells := make([]string, width)
	for i := range cells {
		if i < filled {
			cells[i] = filledStyle(i).Render("━")
		} else {
			cells[i] = emptyStyle.Render("─")
		}
	}
	reached := game.RankIndex(m.game.Score(), m.game.MaxScore())
	positions := markerPositions(width)
	for i, pos := range positions {
		switch {
		case i == reached && m.rankGlow/glowBlink%2 == 1:
			// A rank just reached blinks for a moment.
			cells[pos] = digitStyle.Render("◆")
		case i <= reached && m.game.MaxScore() > 0:
			cells[pos] = filledStyle(pos).Render("◆")
		default:
			cells[pos] = emptyStyle.Render("◇")
		}
	}

	// The header shows the rank too, so a narrow ladder drops it first.
	label := boldStyle.Render(m.game.Rank().Name)
	if next, need, ok := m.game.NextRank(); ok {
		toNext := fmt.Sprintf("%d to %s", need, next.Name)
		if full := label + mutedStyle.Render(" · ") + toNext; lipgloss.Width(full) <= width {
			label = full
		} else {
			label = toNext
		}
	}
	label = lipgloss.NewStyle().MaxWidth(width).Render(label)
	// Put the label under the current rank's marker, as far as it fits.
	offset := min(max(positions[reached]-lipgloss.Width(label)/2, 0), max(width-lipgloss.Width(label), 0))
	return block(strings.Join(cells, "") + "\n" + strings.Repeat(" ", offset) + label)
}

// markerPositions returns the cell of each rank's marker on a ladder width
// cells wide. Close thresholds would share a cell on a narrow ladder, so each
// marker is at least one cell after the last.
func markerPositions(width int) []int {
	const full = 100
	ranks := game.Ranks()
	positions := make([]int, len(ranks))
	for i, r := range ranks {
		positions[i] = r.Percent * (width - 1) / full
		if i > 0 {
			positions[i] = min(max(positions[i], positions[i-1]+1), width-1)
		}
	}
	return positions
}

// sidebar renders the found words in a pane width by height cells, border
// included.
func (m *Model) sidebar(width, height int) string {
	lines := m.foundLines(innerWidth(width), height-paneBorder)
	return paneStyle.
		Width(width - paneBorder).
		Height(height - paneBorder).
		Render(strings.Join(lines, "\n"))
}

// foundLines lists the found words for the sidebar in at most height lines
// width cells wide, after their count; see groupedLines.
func (m *Model) foundLines(width, height int) []string {
	return m.groupedLines(m.countLines(width), m.game.Found(), width, height)
}

// countLines counts the words found, and the pangrams in a round that has
// any, side by side if they fit in width.
func (m *Model) countLines(width int) []string {
	lines := []string{mutedStyle.Render("Words ") +
		boldStyle.Render(fmt.Sprintf("%d / %d", m.game.FoundCount(), m.game.AnswerCount()))}
	if m.game.PangramCount() > 0 {
		pangrams := mutedStyle.Render("Pangrams ") +
			boldStyle.Render(fmt.Sprintf("%d / %d", m.game.FoundPangramCount(), m.game.PangramCount()))
		// Big counts don't fit side by side in the sidebar.
		if both := lines[0] + "  " + pangrams; lipgloss.Width(both) <= width {
			lines[0] = both
		} else {
			lines = append(lines, pangrams)
		}
	}
	return lines
}

// groupedLines lists head, then list in a group per word length, longest
// first, each with its count and its words in alphabetical columns, in at
// most height lines width cells wide. Words that don't fit are counted on
// the last line.
func (m *Model) groupedLines(head, list []string, width, height int) []string {
	lines := slices.Clone(head)
	// words[i] is how many words lines[i] shows.
	words := make([]int, len(lines))

	byLength := map[int][]string{}
	for _, w := range list {
		byLength[len(w)] = append(byLength[len(w)], w)
	}
	lengths := make([]int, 0, len(byLength))
	for n := range byLength {
		lengths = append(lengths, n)
	}
	slices.Sort(lengths)
	slices.Reverse(lengths)

	for _, n := range lengths {
		group := byLength[n]
		lines = append(lines, "", mutedStyle.Render(fmt.Sprintf("%d letters · %d", n, len(group))))
		words = append(words, 0, 0)
		for _, row := range m.columns(group, width) {
			lines = append(lines, row.text)
			words = append(words, row.words)
		}
	}
	// The pane would wrap a line that is too wide and outgrow its height.
	for i, l := range lines {
		lines[i] = lipgloss.NewStyle().MaxWidth(width).Render(l)
	}
	if len(lines) <= height {
		return lines
	}

	keep := max(height-1, 0)
	// Don't end on a group's heading or the blank line before it.
	for keep > 1 && words[keep-1] == 0 {
		keep--
	}
	hidden := 0
	for _, n := range words[keep:] {
		hidden += n
	}
	lines = lines[:keep]
	if hidden > 0 && height > 0 {
		lines = append(lines, mutedStyle.Render(fmt.Sprintf("+%d more", hidden)))
	}
	return lines
}

type wordRow struct {
	text  string
	words int
}

// columns lays words out in as many columns as fit in width, filling each
// column top to bottom so they read alphabetically down the columns.
func (m *Model) columns(words []string, width int) []wordRow {
	labels := make([]string, len(words))
	colWidth := 0
	for i, w := range words {
		labels[i] = w
		if m.game.IsPangram(w) {
			labels[i] = pangramMark + w
		}
		colWidth = max(colWidth, lipgloss.Width(labels[i]))
	}
	cols := max((width+columnGap)/(colWidth+columnGap), 1)
	rows := (len(words) + cols - 1) / cols

	out := make([]wordRow, rows)
	for r := range rows {
		var b strings.Builder
		for c := range cols {
			i := c*rows + r
			if i >= len(words) {
				break
			}
			if c > 0 {
				b.WriteString(strings.Repeat(" ", columnGap))
			}
			b.WriteString(markCentre(labels[i], m.game.Centre(), m.wordStyle(words[i])))
			if c < cols-1 && i+rows < len(words) {
				b.WriteString(strings.Repeat(" ", colWidth-lipgloss.Width(labels[i])))
			}
			out[r].words++
		}
		out[r].text = b.String()
	}
	return out
}

// wordStyle highlights the latest word scored and marks pangrams.
func (m *Model) wordStyle(word string) lipgloss.Style {
	switch {
	case m.last != nil && m.last.Outcome == game.Accepted && word == m.last.Word:
		return latestStyle
	case m.game.IsPangram(word):
		return pangramWordStyle
	}
	return lipgloss.NewStyle()
}

// markCentre renders s in style, with each centre letter in it underlined in
// the centre colour, so a word that earned the centre bonus shows it without
// taking up a cell more.
func markCentre(s string, centre rune, style lipgloss.Style) string {
	mark := style.Underline(true).Foreground(centreBg)
	var b strings.Builder
	for i, run := range strings.Split(s, string(centre)) {
		if i > 0 {
			b.WriteString(mark.Render(string(centre)))
		}
		if run != "" {
			b.WriteString(style.Render(run))
		}
	}
	return b.String()
}
