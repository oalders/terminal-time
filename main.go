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

func main() {
	answerFile := flag.String("answers", "", "write each round's possible words to `file`, overwriting it (spoilers)")
	flag.Parse()

	m := ui.New(dictionary.Load, *answerFile)
	_, err := tea.NewProgram(m).Run()
	if err == nil {
		err = m.Err()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
