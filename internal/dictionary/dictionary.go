// Package dictionary loads the list of words the game accepts.
package dictionary

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// FallbackWordList is read when aspell is missing or yields no usable words.
const FallbackWordList = "/usr/share/dict/words"

// Dictionary is a set of lowercase words.
type Dictionary map[string]struct{}

// New returns a Dictionary holding words, which is handy in tests.
func New(words ...string) Dictionary {
	d := make(Dictionary, len(words))
	for _, w := range words {
		d[w] = struct{}{}
	}
	return d
}

// Contains reports whether word is in the dictionary.
func (d Dictionary) Contains(word string) bool {
	_, ok := d[word]
	return ok
}

// Load reads the aspell en_US master word list, falling back to
// FallbackWordList if aspell is missing or yields no usable words.
func Load() (Dictionary, error) {
	output, err := exec.Command("aspell", "-d", "en_US", "dump", "master").Output()
	if err == nil {
		d, err := Parse(bytes.NewReader(output))
		if err != nil {
			return nil, fmt.Errorf("reading aspell output: %w", err)
		}
		if len(d) > 0 {
			return d, nil
		}
	}
	return LoadFile(FallbackWordList)
}

// LoadFile reads a word list with one word per line.
func LoadFile(path string) (Dictionary, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("loading dictionary: %w", err)
	}
	defer file.Close()

	d, err := Parse(file)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return d, nil
}

// Parse reads one word per line. It keeps only words made entirely of the
// lowercase letters a to z, which drops proper nouns, abbreviations,
// possessives and accented words. The letters in play are always a to z, so
// none of those could be played anyway.
func Parse(r io.Reader) (Dictionary, error) {
	d := make(Dictionary)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		word := string(bytes.TrimSpace(scanner.Bytes()))
		if isLowerASCII(word) {
			d[word] = struct{}{}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scanning words: %w", err)
	}
	return d, nil
}

func isLowerASCII(word string) bool {
	if word == "" {
		return false
	}
	for _, r := range word {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}
