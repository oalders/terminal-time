// Command terminal-time is a word game for the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/scores"
	"github.com/oalders/terminal-time/internal/ui"
)

// usageExit is the exit status for a bad flag, as the flag package uses.
const usageExit = 2

// version is set by GoReleaser at build time.
var version = "dev"

func main() {
	answerFile := flag.String("answers", "", "write each round's possible words to `file`, overwriting it (spoilers)")
	scoreFile := flag.String("scores", "", "keep the high score in `file` (default scores.json in the state directory)")
	daily := flag.Bool("daily", false, "start with the daily puzzle, whose letters depend only on the date")
	timer := flag.Duration("timer", 0, "end each round after this `time`, such as 3m (default no limit)")
	theme := flag.String("theme", ui.ThemeAuto, "colour `theme`: auto, dark or light")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if err := ui.ApplyTheme(*theme); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(usageExit)
	}

	m := ui.New(dictionary.Load, *answerFile)
	if *timer < 0 {
		fmt.Fprintln(os.Stderr, "Error: -timer must not be negative")
		os.Exit(usageExit)
	}
	m.PlayTimed(*timer)
	if *daily {
		m.PlayDaily(time.Now())
	}
	// Without a place to keep them, the scores last only for this run.
	var scoreErr error
	if *scoreFile == "" {
		*scoreFile, scoreErr = scores.DefaultPath()
	}
	if scoreErr == nil {
		m.UseScoreFile(*scoreFile)
	}
	_, err := tea.NewProgram(m).Run()
	if err == nil {
		err = m.Err()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	// Losing the scores doesn't stop the game, so it is only reported.
	if scoreErr == nil {
		scoreErr = m.ScoreErr()
	}
	if scoreErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", scoreErr)
	}
	// Sum up the round in play below the last frame, which stays on screen
	// because the program doesn't use the alt screen.
	if s := m.QuitSummary(); s != "" {
		fmt.Println(s)
	}
}
