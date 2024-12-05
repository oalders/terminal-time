package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const letterGroup = 10

type model struct {
	letters []rune
	input   string
	score   int
}

func initialModel() model {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	letters := randomLetters(letterGroup, r)
	return model{
		letters: letters,
		input:   "",
		score:   0,
	}
}

func randomLetters(n int, r *rand.Rand) []rune {
	vowels := []rune("aeiou")
	consonants := []rune("bcdfghjklmnpqrstvwxyz")

	numVowels := n / 3
	// numConsonants := n - numVowels

	letters := make([]rune, n)
	for i := 0; i < numVowels; i++ {
		letters[i] = vowels[r.Intn(len(vowels))]
	}
	for i := numVowels; i < n; i++ {
		letters[i] = consonants[r.Intn(len(consonants))]
	}

	r.Shuffle(len(letters), func(i, j int) {
		letters[i], letters[j] = letters[j], letters[i]
	})

	return letters
}


func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			// Check if the word is valid and update the score
			// For now, just clear the input
			m.input = ""
			if isValidWord(m.input) {
				m.score += 10
			}
		case "backspace":
			if len(m.input) > 0 {
				m.input = m.input[:len(m.input)-1]
			}
		case "ctrl+r":
			m.letters = randomLetters(letterGroup, rand.New(rand.NewSource(time.Now().UnixNano())))
			m.input = ""
		case "ctrl+s"
		   // shuffle m.letters
		case "ctrl+c":
			return m, tea.Quit
		default:
			if len(msg.String()) == 1 && strings.ContainsRune(string(m.letters), rune(msg.String()[0])) {
				m.input += msg.String()
			}
		}
	}
	return m, nil
}

func (m model) View() string {
	return fmt.Sprintf(
		"Letters: %s\n\nInput: %s\n\nPress Enter to submit, Backspace to delete a character.\n\nYou entered: %s\n\nScore: %d\n",
		string(m.letters),
		m.input,
		m.input,
		m.score,
	)
}

func main() {
	p := tea.NewProgram(initialModel())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v", err)
	}
}

func isValidWord(word string) bool {
	fmt.Printf("your word was %s\n", word)
	return true
	file, err := os.Open("/usr/share/dict/words")
	if err != nil {
		return false
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fmt.Println(strings.TrimSpace(scanner.Text()))
		if strings.TrimSpace(scanner.Text()) == strings.TrimSpace(word) {
			return true
		}
	}

	return false
}
