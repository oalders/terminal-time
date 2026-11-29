package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/oalders/terminal-time/internal/dictionary"
)

// newSplashModel returns a model on the splash page with its dictionary
// loaded.
func newSplashModel(t *testing.T) *Model {
	t.Helper()
	m := New(func() (dictionary.Dictionary, error) { return dictionary.New("table"), nil }, "")
	m.Update(m.loadDictionary())
	return m
}

// isBannerRune reports whether r is one of the block characters the banner
// is drawn with. Nothing else on the stage uses them.
func isBannerRune(r rune) bool {
	return strings.ContainsRune(splashTemplate, r) && r != ' ' && r != '\n'
}

func TestGlyphsMakeUpTheBanner(t *testing.T) {
	t.Parallel()
	if want := len(terminalWidths) + len(timeWidths); len(glyphs) != want {
		t.Fatalf("got %d glyphs, want %d", len(glyphs), want)
	}
	for r, line := range strings.Split(splashTemplate, "\n") {
		var got strings.Builder
		for i, g := range glyphs {
			if i == len(terminalWidths) {
				got.WriteString(strings.Repeat(" ", wordGap))
			}
			got.WriteString(string(g.rows[r]))
		}
		if strings.TrimRight(got.String(), " ") != strings.TrimRight(line, " ") {
			t.Errorf("row %d of the glyphs is %q, want %q", r, got.String(), line)
		}
	}
}

func TestIntroTicksOnlyOnTheSplashPage(t *testing.T) {
	t.Parallel()
	m := newSplashModel(t)
	if _, cmd := m.Update(introTickMsg{}); m.intro != 1 || cmd == nil {
		t.Fatalf("after a tick on the splash page: frame %d, command %v; want frame 1 and the next tick", m.intro, cmd)
	}

	m.Update(keyPress("a"))
	if m.page != mainPage {
		t.Fatalf("page = %d, want the main page after a key press during the intro", m.page)
	}
	if _, cmd := m.Update(introTickMsg{}); m.intro != 1 || cmd != nil {
		t.Errorf("after a tick on the main page: frame %d, command %v; want frame 1 and no more ticks", m.intro, cmd)
	}
}

func TestIntroStartsWithAnEmptyStage(t *testing.T) {
	t.Parallel()
	for y, row := range introStage(bannerWidth, 0) {
		for x, c := range row {
			if isBannerRune(c.r) {
				t.Fatalf("frame 0 has %q of the banner at %d,%d, want only stars", c.r, x, y)
			}
		}
	}
}

func TestTerminalComesInFromTheLeft(t *testing.T) {
	t.Parallel()
	const width = 100
	left := (width - bannerWidth) / 2
	last := -bannerWidth
	for f := slideStart; f <= slideEnd; f++ {
		x, y, ok := glyphs[0].place(f, left)
		if !ok {
			t.Fatalf("frame %d: the first letter isn't on its way", f)
		}
		if x < last {
			t.Errorf("frame %d: the first letter moved left, from %d to %d", f, last, x)
		}
		if y < bannerTop-1 || y > bannerTop+1 {
			t.Errorf("frame %d: the first letter is at row %d, more than a hop from row %d", f, y, bannerTop)
		}
		last = x
	}
	if x, _, _ := glyphs[0].place(slideStart, left); x >= 0 {
		t.Errorf("the first letter starts at column %d, want it off the left edge", x)
	}
	if last != left {
		t.Errorf("the first letter lands at column %d, want %d", last, left)
	}
	if _, _, ok := glyphs[len(terminalWidths)].place(slideEnd, left); ok {
		t.Error("TIME is on the stage before TERMINAL has landed")
	}
}

func TestBannerComesToRest(t *testing.T) {
	t.Parallel()
	const width = 90
	left := (width - bannerWidth) / 2
	// The start of a loop: the sparks have gone, and the wave and the glint
	// are yet to come.
	s := introStage(width, settledFrame+loopFrames)
	for r, line := range strings.Split(splashTemplate, "\n") {
		for c, want := range []rune(line) {
			if got := s[bannerTop+r][left+c].r; want != ' ' && got != want {
				t.Fatalf("row %d, column %d of the banner at rest is %q, want %q", r, c, got, want)
			}
		}
	}
}

func TestIntroFitsEveryFrame(t *testing.T) {
	t.Parallel()
	sizes := [][2]int{
		{minWidth, minHeight},
		{bannerWidth + paneStyle.GetHorizontalFrameSize(), minHeight},
		{wideWidth, 24},
		{defaultWidth, defaultHeight},
		{250, 80},
	}
	for _, size := range sizes {
		m := newSplashModel(t)
		resize(m, size[0], size[1])
		for range settledFrame + 2*loopFrames {
			m.Update(introTickMsg{})
			view := m.View()
			if h, w := lipgloss.Height(view), lipgloss.Width(view); h > m.height || w > m.width {
				t.Fatalf("frame %d at %dx%d: the view is %dx%d", m.intro, m.width, m.height, w, h)
			}
			if !strings.Contains(view, startPrompt) {
				t.Fatalf("frame %d at %dx%d: the prompt to press a key is missing", m.intro, m.width, m.height)
			}
		}
	}
}

func TestIntroShowsAsMuchHelpAsFits(t *testing.T) {
	t.Parallel()
	const rule, key = "A letter can be used more than once.", "shuffle the letters"
	tests := []struct {
		name            string
		width, height   int
		banner          bool
		wantRule, wantK bool
	}{
		{"a big window", defaultWidth, defaultHeight, true, true, true},
		{"a short window", wideWidth, 24, true, true, false},
		{"the shortest window", wideWidth, minHeight, true, false, false},
		{"a narrow window", minWidth, defaultHeight, false, true, true},
	}
	for _, tt := range tests {
		m := newSplashModel(t)
		resize(m, tt.width, tt.height)
		m.intro = settledFrame + loopFrames
		view := m.View()
		if got := strings.ContainsFunc(view, isBannerRune); got != tt.banner {
			t.Errorf("%s: banner shown = %t, want %t", tt.name, got, tt.banner)
		}
		if got := strings.Contains(view, rule); got != tt.wantRule {
			t.Errorf("%s: rules shown = %t, want %t", tt.name, got, tt.wantRule)
		}
		if got := strings.Contains(view, key); got != tt.wantK {
			t.Errorf("%s: keys shown = %t, want %t", tt.name, got, tt.wantK)
		}
	}
}

func TestTaglinesAreTypedHeldAndErased(t *testing.T) {
	t.Parallel()
	if text, _ := tagline(taglineStart - 1); text != "" {
		t.Errorf("before the taglines start, the prompt has typed %q", text)
	}
	first := taglines[0]
	if text, busy := tagline(taglineStart + 3); text != first[:3] || !busy {
		t.Errorf("3 frames in: %q, typing %t; want %q, still typing", text, busy, first[:3])
	}
	if text, busy := tagline(taglineStart + len(first)); text != first || busy {
		t.Errorf("once typed: %q, typing %t; want %q, at rest", text, busy, first)
	}
	if text, _ := tagline(taglineStart + taglineFrames(first) - 1); text != "" {
		t.Errorf("before the next tagline, %q is left of the first", text)
	}
	if text, _ := tagline(taglineStart + taglineFrames(first) + 2); text != taglines[1][:2] {
		t.Errorf("the second tagline starts %q, want %q", text, taglines[1][:2])
	}
	// The line keeps its width, so that typing doesn't shift it.
	want := lipgloss.Width(taglineView(0))
	for f := range 3 * taglineFrames(first) {
		if got := lipgloss.Width(taglineView(taglineStart + f)); got != want {
			t.Fatalf("frame %d: the tagline is %d columns wide, want %d", f, got, want)
		}
	}
}

func TestCreditArrivesWithTheDictionary(t *testing.T) {
	t.Parallel()
	m := New(func() (dictionary.Dictionary, error) { return dictionary.New("table"), nil }, "")
	if view := m.View(); !strings.Contains(view, "CREDIT 00") || !strings.Contains(view, loadingPrompt) {
		t.Error("while the dictionary loads, the splash page should show no credit and say it is loading")
	}
	m.Update(m.loadDictionary())
	if view := m.View(); !strings.Contains(view, "CREDIT 01") || strings.Contains(view, loadingPrompt) {
		t.Error("once the dictionary has loaded, the splash page should show a credit and stop loading")
	}
}
