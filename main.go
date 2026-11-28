// Command terminal-time is a word game for the terminal.
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/ui"
)

func main() {
	m := ui.New(dictionary.Load)
	_, err := tea.NewProgram(m).Run()
	if err == nil {
		err = m.Err()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
