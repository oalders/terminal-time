# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`terminal-time` is a terminal word game built with Bubble Tea (`charmbracelet/bubbletea`, plus `bubbles`, `huh` and `lipgloss`). The player gets 10 random distinct letters and makes English words of at least 4 letters from them.

## Layout

- `main.go`: parses flags and wires `ui.New(dictionary.Load, answerFile)` into a `tea.Program`.
- `internal/dictionary`: loading and looking up the word list. No Bubble Tea imports.
- `internal/game`: the rules and the state of one round. No Bubble Tea imports, so it is tested without a model.
- `internal/ui`: the Bubble Tea model (`model.go`), rendering and styles (`view.go`) and writing the answer file (`wordlist.go`).

## Commands

```sh
go run .                # play the game (needs an interactive terminal)
go run . -answers FILE  # also write the round's possible words to FILE, overwritten each round
go run . -theme dark     # force the light or dark palette (default auto)
go build ./...
precious lint --all     # golangci-lint (.golangci.yml) + gofumpt + go.mod tidiness check
precious tidy --all     # apply gofumpt and golangci-lint --fix

go test ./...                               # all tests
go test -run TestSubmit ./internal/game     # a single test
```

Each package has its own `_test.go` files. In `internal/ui`, `newTestModel` builds a model with fixed letters and a small in-memory dictionary, so tests don't need aspell or a TTY. Because `paralleltest` and `thelper` are enabled, tests must call `t.Parallel()` and helpers must call `t.Helper()`. A test that calls `t.Setenv` can't call `t.Parallel()`; `paralleltest` already allows that, so it needs no `//nolint`.

`.golangci.yml` uses the golangci-lint v2 config format. Its `gci` formatter wants this module's imports in the same group as third-party ones; `precious tidy --all` fixes the order.

`dev/bin/check-go-mod.sh` fails if `go mod tidy` would change `go.mod` or `go.sum`. Run `go mod tidy` after you change imports.

CI (`.github/workflows/ci.yml`) runs the lint, go.mod and test checks above, with tests under `-race`. Its golangci-lint version is set by the action's `version:` there, separately from your local install. Pin each action to a full commit SHA with its tag in a trailing comment (`uses: owner/repo@<sha> # vX.Y.Z`), including when you bump it.

## Architecture

- **Pages:** `Model.page` selects one of `splashPage`, `mainPage`, `helpPage` or `confirmationPage`. `Update` and `View` both switch on it. `ctrl+c` and `ctrl+q` quit from any page.
- **Rounds:** `startRound(letters)` replaces the `*game.Game`, clears the input and the last result. `newRound()` calls it with `game.RandomLetters`; tests call it directly with fixed letters.
- **Dictionary:** `Init()` returns a command that calls the `Loader` passed to `ui.New` and sends the result to `Update` as a `dictionaryLoadedMsg`. `dictionary.Load` runs `aspell -d en_US dump master` directly (no shell) and falls back to `/usr/share/dict/words` if aspell fails or yields no usable words. Both go through `dictionary.Parse`, which keeps only words made of the lowercase letters a to z, so proper nouns, possessives and accented words are dropped. The splash page ignores key presses until the dictionary is set, because a round needs it. If loading fails, the program quits and `main` prints `Model.Err()` once the terminal is restored.
- **Word rules** (`internal/game`): `CanForm` checks letter membership, not counts, on purpose, because letters can be reused within a word (the game is inspired by the NYT Spelling Bee). A word scores once; see `Submit` and `Outcome` in `game.go`.
- **Pangrams:** a word using every letter scores `PangramBonus` extra; see `IsPangram` and `WordScore`. `Score` is letter values only, so use `WordScore` for what a word is worth in a round. `MaxScore`, `Points` and `Result.Points` already include the bonus, so the UI must not add it again. The sidebar heading lists the pangram count only in a round that has one (`foundLines` in `view.go`).
- **Ranks:** `internal/game/rank.go` holds the ladder (`ranks`, each with a `Percent` of `MaxScore`); its doc comments cover rounding and a `MaxScore` of 0. The header shows `Rank()`; `ladder()` in `view.go` draws a marker per rank and labels the current one with `NextRank()`. Rank names are our own; keep NYT Spelling Bee names out (`TestRankLadder` checks).
- **Previous word:** `previousWordParts()` in `view.go` gives a reaction (`reactions`) for each `Outcome` and notes for the line below it: `reasons[outcome]` if the word didn't score. A scored word gets `pangramBanner` if `Result.Pangram` and "rank up!" if `Result.RankUp`, so it may get both or neither. `styledPreviousWord` styles each note. A new `Outcome` needs a `reactions` entry and, unless it scores, a `reasons` entry; a missing reaction renders as an empty string and a missing reason as an empty line.
- **Found words:** the sidebar is rendered from `game.Found()` on every `View` (`foundLines`, `columns`): groups by length, longest first, in column-major alphabetical columns, with a "+N more" line for what doesn't fit. Pangrams get `pangramMark`; pad cells with `lipgloss.Width`, never `len`, because `★` is multi-byte.
- **Answer file:** with `-answers FILE`, `startRound` writes every answer to FILE. A failed write doesn't stop the round and is shown in the main view, not printed; see the comment in `startRound`.
- **Layout:** `Update` stores the size from each `tea.WindowSizeMsg` and calls `Model.resize`, which sizes the footer. Until the first message, `New` assumes `defaultWidth`×`defaultHeight`, so a test that sends no `tea.WindowSizeMsg` (the `resize(m, w, h)` test helper) gets that size. The layout (`frame`) grows with the window up to `maxWidth`×`maxHeight` and `Model.place` centres the page and its footer in a bigger window. Below `minWidth`×`minHeight`, `View` asks for a bigger terminal. The main page is a `header` bar over the board (ring, previous word, ladder) and the sidebar: side by side from `wideWidth`, stacked below it. `mainView` picks the first of `boardLayouts` that fits, dropping blank lines, then the big tiles. Every page except the too-small-terminal message has a key-hint footer; `footerView` drops keys that don't fit, because `help.Model` overflows when no ellipsis fits. `centredPane`, used by every pane but the sidebar, cuts overflowing bottom lines, so on the main page a long answer file error, the last section, is lost first.
- **Theme:** the palette is named `lipgloss.AdaptiveColor` tokens in `theme.go`. `-theme dark|light` calls `ApplyTheme`, which sets lipgloss's background guess globally, so tests only call it with `ThemeAuto`.
- **Letter display:** `ring` in `view.go` lays the letters out as tiles in a ring of `ringSlots` tiles. Two array declarations stop the build unless `ringSlots` equals `game.LetterCount`, so changing the letter count means changing the ring constants.
