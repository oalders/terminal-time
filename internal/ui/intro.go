package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/game"
)

// The intro is an arcade attract mode on the splash page. It is drawn from
// Model.intro alone, a count of frames, so a test can render any moment of
// it without waiting. This is the show, in frames:
//
//   - stars scroll by from the first frame to the last;
//   - from slideStart, TERMINAL dances in from the left, each letter hopping
//     out of step with its neighbours, and lands at slideEnd;
//   - from dropStart, the letters of TIME fall in one by one and bounce;
//   - at impactFrame the last of them lands: the banner flashes, sparks fly
//     and TERMINAL jumps;
//   - from settledFrame it loops every loopFrames: a wave runs along the
//     letters, then a glint crosses them, while a prompt types taglines.
const (
	introFrameFor = 60 * time.Millisecond

	// The stage is the rows the stars and the banner share. The banner
	// rests at bannerTop, which leaves room above and below it for a hop.
	stageHeight = 8
	bannerTop   = 2
	glyphHeight = 4
	// wordGap is the columns between TERMINAL and TIME in splashTemplate.
	wordGap = 4

	slideStart  = 6
	slideFrames = 34
	slideEnd    = slideStart + slideFrames
	// hopBeat is the frames a dancing letter holds each step of danceSteps.
	hopBeat = 2

	dropStart   = slideEnd + 2
	dropStagger = 4
	// fallImpact is the step of fallPath at which a letter first lands.
	fallImpact  = 5
	impactFrame = dropStart + (len(timeWidths)-1)*dropStagger + fallImpact

	flashFrames   = 4
	startleFrames = 3
	burstFrames   = 16
	sparks        = 18
	// A cell is about twice as tall as it is wide, so the sparks fly
	// faster sideways to look round.
	sparkSpeedX = 1.5
	sparkSpeedY = 0.5
	sparkSpeeds = 3
	// A spark is sparkYoung, then sparkOld, then sparkDying.
	sparkOldAt   = 4
	sparkDyingAt = 9

	settledFrame = impactFrame + flashFrames + 1
	loopFrames   = 120
	waveStart    = 30
	waveStagger  = 2
	waveHold     = 3
	glintStart   = 80
	glintSpeed   = 5
	glintWidth   = 3

	// gradientBand is how many half columns each neon colour covers.
	gradientBand = 6

	// A row of the stage has a star every starSpacing columns or so. The
	// far, middle and near stars move a column every so many frames.
	starSpacing = 14
	starLayers  = 3
	farStarFor  = 8
	midStarFor  = 4
	nearStarFor = 2
	// One near star in twinkleOdds is a twinkle, which changes every
	// twinkleFor frames.
	twinkleOdds = 5
	twinkleFor  = 6

	blinkFor = 8
	dotsFor  = 5

	taglineStart = impactFrame + flashFrames
	taglineHold  = 45
	taglinePause = 8
	// eraseSpeed is the letters a tagline loses each frame once it has
	// been read.
	eraseSpeed    = 3
	taglinePrompt = "> "
	cursor        = "█"

	hiScoreLabel = "HI-SCORE"
	onePlayer    = "1UP"

	startPrompt   = "PRESS ANY KEY TO START"
	loadingPrompt = "LOADING DICTIONARY"
	maxChevrons   = 3
)

// The widths of the letters of each word in splashTemplate.
var (
	terminalWidths = [...]int{5, 5, 5, 6, 5, 6, 5, 5}
	timeWidths     = [...]int{5, 5, 6, 5}
)

var (
	// danceSteps is a dancing letter's rows above or below its place, a
	// step at a time.
	danceSteps = [...]int{0, -1, 0, 1}
	// fallPath is a falling letter's rows above its place, a frame at a
	// time: it falls, lands at fallImpact and bounces once.
	fallPath = [...]int{-8, -6, -4, -2, -1, 0, -1, -1, 0}
	// notes float above a letter in mid hop.
	notes = [...]rune{'♪', '♫'}
)

// taglines are typed below the banner, one after another.
var taglines = []string{
	fmt.Sprintf("%d LETTERS. INFINITE GLORY.", game.LetterCount),
	"FIND THE PANGRAM. BECOME LEGEND.",
	"THE CENTRE LETTER PAYS EXTRA.",
	"NO QUARTERS REQUIRED.",
	"WINNERS DON'T USE ANAGRAM SOLVERS.",
	"YOUR THESAURUS CANNOT SAVE YOU.",
}

// A cell's style, as an index into stageStyles. A neon colour is styleNeon
// plus its index in neon.
const (
	stylePlain = iota
	styleFarStar
	styleMidStar
	styleNearStar
	styleFlash
	styleNeon
)

var stageStyles = func() []lipgloss.Style {
	styles := []lipgloss.Style{
		stylePlain:    lipgloss.NewStyle(),
		styleFarStar:  lipgloss.NewStyle().Foreground(subtle),
		styleMidStar:  mutedStyle,
		styleNearStar: titleStyle,
		styleFlash:    lipgloss.NewStyle().Bold(true).Foreground(flashFg),
	}
	for _, c := range neon {
		styles = append(styles, lipgloss.NewStyle().Bold(true).Foreground(c))
	}
	return styles
}()

// neonStyle is the style of the neon colour at index i, which wraps around.
func neonStyle(i int) lipgloss.Style { return stageStyles[styleNeon+floorMod(i, len(neon))] }

// introTickMsg asks for the next frame of the intro.
type introTickMsg struct{}

func introTick() tea.Cmd {
	return tea.Tick(introFrameFor, func(time.Time) tea.Msg { return introTickMsg{} })
}

// glyph is one letter of the banner, cut from splashTemplate.
type glyph struct {
	// falls is true for the letters of TIME, which fall in, and false for
	// those of TERMINAL, which dance in.
	falls bool
	// index counts the letter within its word and n within the banner.
	index, n int
	// x is the letter's first column in the banner.
	x, width int
	rows     [glyphHeight][]rune
}

var (
	bannerWidth = lipgloss.Width(splashTemplate)
	glyphs      = cutGlyphs()
)

// cutGlyphs cuts splashTemplate into its letters.
func cutGlyphs() []glyph {
	var rows [glyphHeight][]rune
	for i, line := range strings.Split(splashTemplate, "\n") {
		// Not every line of the template reaches the banner's last column.
		rows[i] = []rune(line + strings.Repeat(" ", bannerWidth-lipgloss.Width(line)))
	}
	var cut []glyph
	x := 0
	add := func(widths []int, falls bool) {
		for i, w := range widths {
			g := glyph{falls: falls, index: i, n: len(cut), x: x, width: w}
			for r := range rows {
				g.rows[r] = rows[r][x : x+w]
			}
			cut = append(cut, g)
			x += w
		}
	}
	add(terminalWidths[:], false)
	x += wordGap
	add(timeWidths[:], true)
	return cut
}

// place is where the letter's top left corner is on the stage at frame f,
// when the banner rests left columns in. It is false before the letter
// enters.
func (g glyph) place(f, left int) (int, int, bool) {
	if g.falls {
		t := f - dropStart - g.index*dropStagger
		switch {
		case t < 0:
			return 0, 0, false
		case t < len(fallPath):
			return left + g.x, bannerTop + fallPath[t], true
		}
		return left + g.x, bannerTop + g.hop(f), true
	}
	t := f - slideStart
	switch {
	case t < 0:
		return 0, 0, false
	case t >= slideFrames:
		return left + g.x, bannerTop + g.hop(f), true
	}
	// The word starts just off the stage and slows as it arrives.
	start := -(bannerWidth - wordGap)
	rest := 1 - float64(t)/slideFrames
	word := start + int(math.Round(float64(left-start)*(1-rest*rest)))
	return word + g.x, bannerTop + danceSteps[(t/hopBeat+g.index)%len(danceSteps)], true
}

// hop is the rows a letter that has arrived is off its place at frame f: up
// one when TIME lands beside it, or when the wave reaches it.
func (g glyph) hop(f int) int {
	if !g.falls && f >= impactFrame && f < impactFrame+startleFrames {
		return -1
	}
	if f < settledFrame {
		return 0
	}
	if w := (f-settledFrame)%loopFrames - waveStart - g.n*waveStagger; w >= 0 && w < waveHold {
		return -1
	}
	return 0
}

// cell is one character of the stage and its style, an index into
// stageStyles.
type cell struct {
	r     rune
	style int
}

// stage is a grid of cells, drawn back to front.
type stage [][]cell

func (s stage) set(x, y int, r rune, style int) {
	if y >= 0 && y < len(s) && x >= 0 && x < len(s[y]) {
		s[y][x] = cell{r, style}
	}
}

// introStage draws frame f of the stars and the banner, width columns wide.
func introStage(width, f int) stage {
	s, left := bannerStage(width, f, glyph.place, bannerStyle)
	drawSparks(s, left, f)
	return s
}

// bannerStage draws frame f of the stars, width columns wide, and over them
// each letter of the banner where place puts it, in the style that style
// gives each of its cells. A letter in the air has a note above it. It also
// returns the column where the banner rests.
func bannerStage(
	width, f int, place func(g glyph, f, left int) (int, int, bool), style func(x, y, f int) int,
) (stage, int) {
	s := make(stage, stageHeight)
	for y := range s {
		s[y] = make([]cell, width)
		for x := range s[y] {
			s[y][x] = cell{' ', stylePlain}
		}
		drawStars(s, y, f)
	}
	left := (width - bannerWidth) / 2 //nolint:mnd // centred
	for _, g := range glyphs {
		x, y, ok := place(g, f, left)
		if !ok {
			continue
		}
		for r, row := range g.rows {
			for c, char := range row {
				// A letter hides the stars behind it, gaps and all, so
				// that none can be taken for part of it.
				s.set(x+c, y+r, char, style(x+c-left, y+r-bannerTop, f))
			}
		}
		if y < bannerTop {
			s.set(x+g.width/2, y-1, notes[(g.n+f/hopBeat)%len(notes)], styleNeon+g.n%len(neon))
		}
	}
	return s, left
}

// drawStars draws row y of the starfield. Each star keeps to its row and
// moves left at the speed of its layer, so the near ones overtake the far.
func drawStars(s stage, y, f int) {
	width := len(s[y])
	for k := range width/starSpacing + 1 {
		// A cheap hash of the row and the star, the same in every frame.
		h := y*31 + k*17 + 7             //nolint:mnd // arbitrary primes
		h = h * h * 2654435761 % 1000003 //nolint:mnd // and a big multiplier
		x := h / starLayers % width
		switch h % starLayers {
		case 0:
			s.set(floorMod(x-f/farStarFor, width), y, '.', styleFarStar)
		case 1:
			s.set(floorMod(x-f/midStarFor, width), y, '+', styleMidStar)
		default:
			char := '*'
			if (h/width+f/twinkleFor)%twinkleOdds == 0 {
				char = '✦'
			}
			s.set(floorMod(x-f/nearStarFor, width), y, char, styleNearStar)
		}
	}
}

// drawSparks draws the sparks that fly from under TIME when it lands.
func drawSparks(s stage, left, f int) {
	t := f - impactFrame
	if t < 0 || t >= burstFrames {
		return
	}
	first := glyphs[len(terminalWidths)]
	x := float64(left + first.x + (bannerWidth-first.x)/2)
	y := float64(bannerTop + glyphHeight/2)
	char := '✦'
	switch {
	case t >= sparkDyingAt:
		char = '.'
	case t >= sparkOldAt:
		char = '*'
	}
	for i := range sparks {
		angle := 2 * math.Pi * float64(i) / sparks
		reach := float64((1 + i%sparkSpeeds) * (t + 1))
		s.set(
			int(math.Round(x+math.Cos(angle)*reach*sparkSpeedX)),
			int(math.Round(y+math.Sin(angle)*reach*sparkSpeedY)),
			char, styleNeon+i%len(neon),
		)
	}
}

// bannerStyle is the style at frame f of the banner's cell x columns and y
// rows from its resting top left corner: the flash, the glint, or else the
// neon gradient, whose slanted bands drift to the right.
func bannerStyle(x, y, f int) int {
	if f >= impactFrame && f < impactFrame+flashFrames {
		return styleFlash
	}
	if f >= settledFrame {
		glint := ((f-settledFrame)%loopFrames - glintStart) * glintSpeed
		if d := x + y - glint; glint >= 0 && d >= 0 && d < glintWidth {
			return styleFlash
		}
	}
	return gradient(x, y, f)
}

// gradient is the neon colour at frame f of the banner's cell x columns and
// y rows from its top left corner: slanted bands that drift to the right.
func gradient(x, y, f int) int {
	return styleNeon + floorMod(2*(x+2*y)-f, gradientBand*len(neon))/gradientBand
}

// String renders the stage, styling each run of like cells at once.
func (s stage) String() string {
	var b strings.Builder
	for y, row := range s {
		if y > 0 {
			b.WriteByte('\n')
		}
		for start := 0; start < len(row); {
			end := start
			var run []rune
			for end < len(row) && row[end].style == row[start].style {
				run = append(run, row[end].r)
				end++
			}
			b.WriteString(stageStyles[row[start].style].Render(string(run)))
			start = end
		}
	}
	return b.String()
}

// introView renders frame m.intro of the intro, width columns wide: the
// score line, the stage and the tagline.
func (m *Model) introView(width int) string {
	return m.arcadeLine(width) + "\n" + introStage(width, m.intro).String() + "\n" + taglineView(m.intro)
}

// arcadeLine is the line across the top of an arcade screen. Loading the
// dictionary is the coin that buys a credit.
func (m *Model) arcadeLine(width int) string {
	player := onePlayer
	if m.blink() {
		player = strings.Repeat(" ", len(onePlayer))
	}
	credits := 0
	if m.dict != nil {
		credits = 1
	}
	// The scores are the player's own, from earlier rounds: see scores.
	left := playerStyle.Render(player+" ") + digitStyle.Render(arcadeScore(m.scores.Last))
	middle := hiScoreStyle.Render(hiScoreLabel+" ") + digitStyle.Render(arcadeScore(m.scores.High))
	right := rankStyle.Render(fmt.Sprintf("CREDIT %02d", credits))
	before := (width-lipgloss.Width(middle))/2 - lipgloss.Width(left) //nolint:mnd // centred
	after := width - lipgloss.Width(left) - before - lipgloss.Width(middle) - lipgloss.Width(right)
	return left + strings.Repeat(" ", max(before, 0)) + middle + strings.Repeat(" ", max(after, 0)) + right
}

// blink is true for every other blinkFor frames.
func (m *Model) blink() bool { return m.intro/blinkFor%2 == 1 }

// tagline is what the prompt below the banner has typed by frame f, and
// whether it is still typing or erasing. Each tagline is typed a letter a
// frame, held, then erased.
func tagline(f int) (string, bool) {
	f -= taglineStart
	if f < 0 {
		return "", false
	}
	total := 0
	for _, t := range taglines {
		total += taglineFrames(t)
	}
	f %= total
	for _, t := range taglines {
		if n := taglineFrames(t); f >= n {
			f -= n
			continue
		}
		switch {
		case f < len(t):
			return t[:f], true
		case f < len(t)+taglineHold:
			return t, false
		}
		erased := (f - len(t) - taglineHold) * eraseSpeed
		return t[:max(len(t)-erased, 0)], erased < len(t)
	}
	return "", false
}

// taglineFrames is the frames it takes to type, hold and erase t, and to
// pause before the next.
func taglineFrames(t string) int {
	return len(t) + taglineHold + (len(t)+eraseSpeed-1)/eraseSpeed + taglinePause
}

// taglineView renders the tagline after a prompt, as wide as the longest
// tagline so that typing doesn't move it. The cursor blinks at rest.
func taglineView(f int) string {
	width := 0
	for _, t := range taglines {
		width = max(width, len(t))
	}
	text, busy := tagline(f)
	end := cursor
	if !busy && f/blinkFor%2 == 1 {
		end = " "
	}
	return goodStyle.Render(taglinePrompt) + neonStyle(3).Render(text) + //nolint:mnd // cyan
		goodStyle.Render(end) + strings.Repeat(" ", width-len(text))
}

// splashPrompt is the line that says what the splash page is waiting for:
// the dictionary, with dots that come and go, or a key, between chevrons
// that close in on it. It blinks, but never goes, so it can always be read.
func (m *Model) splashPrompt() string {
	if m.dict == nil {
		dots := m.intro / dotsFor % (maxChevrons + 1)
		return reasonStyle.Render(loadingPrompt + strings.Repeat(".", dots) + strings.Repeat(" ", maxChevrons-dots))
	}
	return chevronPrompt(startPrompt, m.intro)
}

// chevronPrompt is text at frame f, between chevrons that close in on it.
// It blinks, but never goes, so it can always be read.
func chevronPrompt(text string, f int) string {
	n := f/dotsFor%maxChevrons + 1
	pad := strings.Repeat(" ", maxChevrons-n)
	style := neonStyle(5) //nolint:mnd // yellow
	if f/blinkFor%2 == 1 {
		style = mutedStyle
	}
	return style.Render(pad + strings.Repeat(">", n) + " " + text + " " + strings.Repeat("<", n) + pad)
}

// floorMod is a modulo n, never negative.
func floorMod(a, n int) int { return (a%n + n) % n }
