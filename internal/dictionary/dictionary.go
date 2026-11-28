// Package dictionary loads the list of words the game accepts.
package dictionary

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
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
	return load(exec.Command("aspell", "-d", "en_US", "dump", "master"), FallbackWordList)
}

// load reads the words cmd prints, falling back to the word list at fallback
// if cmd fails or prints no usable words. Tests pass their own cmd and path.
func load(cmd *exec.Cmd, fallback string) (Dictionary, error) {
	output, err := cmd.Output()
	if err == nil {
		d, err := Parse(bytes.NewReader(output))
		if err != nil {
			return nil, fmt.Errorf("reading aspell output: %w", err)
		}
		if len(d) > 0 {
			return d, nil
		}
	}
	return LoadFile(fallback)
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
// none of those could be played anyway. A line too long for the read buffer
// (bufio's default of 4 KiB) can't be a word, so it is skipped rather than
// ending the list.
func Parse(r io.Reader) (Dictionary, error) {
	d := make(Dictionary)
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = reader.ReadSlice('\n')
			}
		} else if word := string(bytes.TrimSpace(line)); isLowerASCII(word) && !romanNumeral.MatchString(word) {
			d[word] = struct{}{}
		}
		if errors.Is(err, io.EOF) {
			return d, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading words: %w", err)
		}
	}
}

// romanNumeral matches a well-formed Roman numeral from 1 to 3999. aspell's
// en_US list includes numerals such as "xiii" and "lxiv", which aren't words
// to play. No 4+ letter English word in that list is also a numeral.
var romanNumeral = regexp.MustCompile(`^m{0,3}(cm|cd|d?c{0,3})(xc|xl|l?x{0,3})(ix|iv|v?i{0,3})$`)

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
