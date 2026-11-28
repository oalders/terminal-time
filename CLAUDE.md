# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`terminal-time` is a terminal word game built with Bubble Tea (`charmbracelet/bubbletea`, plus `bubbles`, `huh` and `lipgloss`). The player gets 10 random distinct letters and makes English words of at least 4 letters from them.

## Layout

- `main.go`: wires `ui.New(dictionary.Load)` into a `tea.Program` and prints `Model.Err()` after the terminal is restored.
- `internal/dictionary`: loading and looking up the word list. No Bubble Tea imports.
- `internal/game`: the rules and the state of one round. No Bubble Tea imports, so it is tested without a model.
- `internal/ui`: the Bubble Tea model (`model.go`), rendering and styles (`view.go`) and the debug word list (`wordlist.go`).

## Commands

```sh
go run .              # play the game (needs an interactive terminal)
go build ./...
precious lint --all   # golangci-lint (.golangci.yml) + gofumpt + go.mod tidiness check
precious tidy --all   # apply gofumpt and golangci-lint --fix

go test ./...                               # all tests
go test -run TestSubmit ./internal/game     # a single test
```

Each package has its own `_test.go` files. In `internal/ui`, `newTestModel` builds a model with fixed letters and a small in-memory dictionary, so tests don't need aspell or a TTY. Because `paralleltest` and `thelper` are enabled, tests must call `t.Parallel()` and helpers must call `t.Helper()`. A test that calls `t.Setenv` can't call `t.Parallel()`; `paralleltest` already allows that, so it needs no `//nolint`.

`.golangci.yml` uses the golangci-lint v2 config format. Its `gci` formatter wants this module's imports in the same group as third-party ones; `precious tidy --all` fixes the order.

`dev/bin/check-go-mod.sh` fails if `go mod tidy` would change `go.mod` or `go.sum`. Run `go mod tidy` after you change imports.

## Architecture

- **Pages:** `Model.page` selects one of `splashPage`, `mainPage`, `helpPage` or `confirmationPage`. `Update` and `View` both switch on it. `ctrl+c` and `ctrl+q` quit from any page.
- **Rounds:** `startRound(letters)` replaces the `*game.Game` and clears the input, the last result and the found-words table. `newRound()` calls it with `game.RandomLetters`; tests call it directly with fixed letters.
- **Dictionary:** `Init()` returns a command that calls the `Loader` passed to `ui.New` and sends the result to `Update` as a `dictionaryLoadedMsg`. `dictionary.Load` runs `aspell -d en_US dump master` directly (no shell) and falls back to `/usr/share/dict/words` if aspell fails or yields no usable words. Both go through `dictionary.Parse`, which keeps only words made of the lowercase letters a to z, so proper nouns, possessives and accented words are dropped. The splash page ignores key presses until the dictionary is set, because a round needs it. If loading fails, the program quits.
- **Word rules:** `game.Game.CanForm` accepts a word of at least `MinWordLength` letters that are all in the letter set. Letters can be reused within a word on purpose (the game is inspired by the NYT Spelling Bee), so it checks membership, not counts. `Submit` returns a `Result` whose `Outcome` is `Accepted`, `AlreadyFound` or `NotAWord`; a word scores once. A word's score is the sum of the Scrabble-style values in `letterWeights`. `game.New` works out every answer and the maximum score up front.
- **Found-words table:** `refreshHistory` rebuilds the table's rows in `Update` after a round starts or a word is submitted. `View` only renders it.
- **Debug output:** `startRound` writes every answer to `words.txt` in `os.TempDir()`, which honours `$TMPDIR`. The write is best-effort and its error is ignored, so it can't break the game.
- **Layout:** `renderView(left, right)` joins two fixed-width (78) panes side by side, each at least `minHeight` (40) lines tall, styled with `leftStyle` and `rightStyle`. The right pane holds the found-words table.
- **Letter display:** `lettersTemplate` in `view.go` has exactly 10 `%s` slots, one per letter. If you change `game.LetterCount`, change that template too.
