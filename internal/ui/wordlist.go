package ui

import (
	"fmt"
	"os"
	"strings"
)

const wordListPerm = 0o600

// writeWordList writes words, one per line, to path, replacing what was there.
func writeWordList(path string, words []string) error {
	if err := os.WriteFile(path, []byte(strings.Join(words, "\n")+"\n"), wordListPerm); err != nil {
		return fmt.Errorf("writing the answer file: %w", err)
	}
	return nil
}
