// Command terminal-time is a word game for the terminal.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/ui"
)

// usageExit is the exit status for a bad flag, as the flag package uses.
const usageExit = 2

func main() {
	answerFile := flag.String("answers", "", "write each round's possible words to `file`, overwriting it (spoilers)")
	theme := flag.String("theme", ui.ThemeAuto, "colour `theme`: auto, dark or light")
	flag.Parse()
	if err := ui.ApplyTheme(*theme); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(usageExit)
	}

	m := ui.New(dictionary.Load, *answerFile)
	_, err := tea.NewProgram(m).Run()
	if err == nil {
		err = m.Err()
	}
	// Sum up the round in play below the last frame, which stays on screen
	// because the program doesn't use the alt screen.
	if s := m.QuitSummary(); s != "" && err == nil {
		fmt.Println(s)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
