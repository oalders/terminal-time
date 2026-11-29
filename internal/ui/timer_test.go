package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/oalders/terminal-time/internal/dictionary"
)

// newTimedModel is a model on the splash page whose rounds last limit.
func newTimedModel(t *testing.T, limit time.Duration) *Model {
	t.Helper()
	m := New(nil, "")
	m.dict = dictionary.New("nightmare", "mare", "tame")
	m.PlayTimed(limit)
	return m
}

// tick lets seconds go by on the clock.
func tick(m *Model, seconds int) {
	for range seconds {
		m.Update(clockTickMsg{})
	}
}

func TestTimedRound(t *testing.T) {
	t.Parallel()
	m := newTimedModel(t, 90*time.Second)
	if _, cmd := m.Update(keyPress("x")); cmd == nil {
		t.Fatal("the first round should start the clock")
	}
	if got := ansi.Strip(header(m)); !strings.HasSuffix(strings.TrimSpace(got), "TIME 1:30") {
		t.Errorf("header = %q, want the time left in place of the high score", got)
	}
	if _, cmd := m.Update(clockTickMsg{}); cmd == nil || m.timeLeft != 89 {
		t.Fatalf("timeLeft = %d, want a second gone and the clock still going", m.timeLeft)
	}
	resize(m, minWidth, minHeight)
	checkFits(t, m, "smallest main page with a clock")
	if !hiveShown(m) {
		t.Error("the clock should not push the letters out of the smallest window")
	}

	// The clock runs on the help, hints and confirmation pages too.
	for _, p := range []page{helpPage, hintPage} {
		m.page = p
		tick(m, 1)
	}
	m.page = mainPage
	scoreWord(t, m, "mare")
	if m.timeLeft != 87 {
		t.Errorf("timeLeft = %d, want 87 after two seconds on other pages", m.timeLeft)
	}

	// When it runs out, the round ends, whatever page is up.
	m.Update(keyPress("ctrl+n"))
	tick(m, 87)
	view := ansi.Strip(m.View())
	if m.page != summaryPage || !m.timeUp || !strings.Contains(view, timeUpNote) {
		t.Fatalf("at the end of the clock the summary should say %q, got\n%s", timeUpNote, view)
	}
	if !m.entering {
		t.Error("a timed round that places should ask for initials like any other")
	}
	checkFits(t, m, "smallest summary after the clock ran out")

	// A word still being typed when the time runs out must not become the
	// initials, so keys do nothing for a second.
	typeWord(m, "tame")
	m.Update(keyPress("enter"))
	if m.initials != "" || !m.entering || m.page != summaryPage {
		t.Fatalf("initials = %q, want keys ignored just after the time ran out", m.initials)
	}

	// The clock stands still on the summary, and the next round winds it up.
	if _, cmd := m.Update(clockTickMsg{}); cmd == nil || m.timeLeft != 0 || m.page != summaryPage {
		t.Error("the clock should wait on the summary page and keep ticking")
	}
	typeWord(m, "abc")
	m.Update(keyPress("enter"))
	m.Update(keyPress("enter"))
	if m.page != mainPage || m.timeLeft != 90 || m.timeUp {
		t.Errorf("page %d, timeLeft %d: the next round should start with the whole time", m.page, m.timeLeft)
	}
	if strings.Contains(ansi.Strip(m.View()), timeUpNote) {
		t.Error("a new round should not say the time is up")
	}
}

func TestClockRoundsUpToASecond(t *testing.T) {
	t.Parallel()
	m := newTimedModel(t, time.Millisecond)
	m.Update(keyPress("x"))
	if m.timeLeft != 1 {
		t.Fatalf("timeLeft = %d, want a limit under a second to last one", m.timeLeft)
	}
	tick(m, 1)
	if m.page != summaryPage {
		t.Error("the round should end when its second is gone")
	}
}

func TestNoClockUnlessAsked(t *testing.T) {
	t.Parallel()
	m := newTimedModel(t, 0)
	if _, cmd := m.Update(keyPress("x")); cmd != nil {
		t.Error("a round without a limit should not start a clock")
	}
	tick(m, 5)
	if m.page != mainPage || strings.Contains(ansi.Strip(m.View()), timeLabel) {
		t.Error("a round without a limit should show no clock and never run out")
	}
}
