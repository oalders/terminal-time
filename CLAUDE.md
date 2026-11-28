# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`terminal-time` is a terminal word game built with Bubble Tea (`charmbracelet/bubbletea`, plus `bubbles`, `huh` and `lipgloss`). The player gets 10 random distinct letters and makes English words of at least 4 letters from them. All the code is in `main.go`, in `package main`.

## Commands

```sh
go run .              # play the game (needs an interactive terminal)
go build ./...
precious lint --all   # golangci-lint (.golangci.yml) + gofumpt + go.mod tidiness check
precious tidy --all   # apply gofumpt and golangci-lint --fix
```

There are no tests yet. If you add some, `paralleltest` and `thelper` are enabled in `.golangci.yml`, so tests must call `t.Parallel()` and helpers must call `t.Helper()`.

`dev/bin/check-go-mod.sh` fails if `go mod tidy` would change `go.mod` or `go.sum`. Run `go mod tidy` after you change imports.

## Architecture

- **Pages:** `model.page` selects one of `splashPage`, `mainPage`, `helpPage` or `confirmationPage`. `Update` and `View` both switch on it. `ctrl+c` and `ctrl+q` quit from any page.
- **Game state:** state for one round lives in `game`. `ResetGame()` replaces it, and `InitLetters()` picks the letters, works out the maximum possible matches and score for them, and creates the progress bar. A new round runs both: leaving the splash page runs only `InitLetters()`, because `initialModel` already ran `ResetGame()`.
- **Dictionary:** `initialModel` starts a goroutine that loads the dictionary. It tries `aspell -d en_US dump master` first and falls back to `/usr/share/dict/words`. Nothing waits for that goroutine, so `countDictionaryMatches` (which runs when the player leaves the splash screen) reads `*m.dictionary` with no check that loading has finished.
- **Word rules:** a word is valid if every one of its letters is in the letter set and it is in the dictionary. Letters can be reused within a word on purpose (the game is inspired by the NYT Spelling Bee), so `canFormWord` checks membership, not counts. A word's score is the sum of the Scrabble-style values in `model.weight`, and a repeated word scores 0.
- **Debug output:** `countDictionaryMatches` writes every word that can be made from the current letters to the hardcoded path `/tmp/words.txt`.
- **Layout:** `renderView(left, right)` joins two fixed-width (78) panes side by side, each at least `minHeight` (40) lines tall, styled with `leftStyle` and `rightStyle`. The right pane holds the found-words `table`.
- **Letter display:** the main view arranges the 10 letters with a `fmt.Sprintf` template that has exactly 10 `%s` slots. If you change `letterGroupSize`, change that template too.
