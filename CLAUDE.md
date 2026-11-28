# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`terminal-time` is a terminal word game built with Bubble Tea (`charmbracelet/bubbletea`, plus `bubbles`, `huh` and `lipgloss`). The player gets 9 random distinct letters and makes English words of at least 4 letters from them.

## Layout

- `main.go`: parses flags and wires `ui.New(dictionary.Load, answerFile)` into a `tea.Program`.
- `internal/dictionary`: loading and looking up the word list. No Bubble Tea imports.
- `internal/game`: the rules and the state of one round. No Bubble Tea imports, so it is tested without a model.
- `internal/ui`: the Bubble Tea model (`model.go`), rendering and styles (`view.go`), toasts and the tile flash (`feedback.go`), the end-of-round summary (`summary.go`), the palette (`theme.go`) and writing the answer file (`wordlist.go`).

## Commands

```sh
go run .                # play the game (needs an interactive terminal)
go run . -answers FILE  # also write the round's possible words to FILE, overwritten each round
go run . -theme dark    # force the light or dark palette (default auto)
go build ./...
precious lint --all     # golangci-lint (.golangci.yml) + gofumpt + go.mod tidiness check
precious tidy --all     # apply gofumpt and golangci-lint --fix

go test ./...                               # all tests
go test -run TestSubmit ./internal/game     # a single test
```

Each package has its own `_test.go` files. In `internal/ui`, `newTestModel` builds a model with fixed letters and a small in-memory dictionary, so tests don't need aspell or a TTY. Because `paralleltest` and `thelper` are enabled, tests must call `t.Parallel()` and helpers must call `t.Helper()`. A test that changes process-wide state can't call `t.Parallel()`: `paralleltest` already allows one that calls `t.Setenv`; others, like `TestApplyTheme`, need `//nolint:paralleltest`.

`.golangci.yml` uses the golangci-lint v2 config format. Its `gci` formatter wants this module's imports in the same group as third-party ones; `precious tidy --all` fixes the order.

`dev/bin/check-go-mod.sh` fails if `go mod tidy` would change `go.mod` or `go.sum`. Run `go mod tidy` after you change imports.

CI (`.github/workflows/ci.yml`) runs the lint, go.mod and test checks above, with tests under `-race`, plus `govulncheck`. golangci-lint must be built with a Go at least as new as the `go` line in go.mod, so bump them together. Its golangci-lint version is set by the action's `version:` there, separately from your local install. Pin each action to a full commit SHA with its tag in a trailing comment (`uses: owner/repo@<sha> # vX.Y.Z`), including when you bump it.

## Architecture

- **Pages:** `Model.page` selects one of `splashPage`, `mainPage`, `helpPage`, `confirmationPage` or `summaryPage`. `Update` and `View` both switch on it. Confirming a new game (`ctrl+n`, then `y`) shows `summaryPage` for the round just ended, with `game.Missed()`; only enter there starts the next round, so a doubled `y` can't skip it. The splash and help pages move on with any key; keep each footer hint and the splash prompt in `view.go` true to that. `ctrl+c` and `ctrl+q` quit from any page. The program doesn't use the alt screen, so its last frame stays; below it `main` prints `Model.QuitSummary()`, which is empty before the first round.
- **Rounds:** `startRound(letters)` replaces the `*game.Game`, clears the input, the last result, the toast and the flash. `newRound()` calls it with `game.RandomLetters`; tests call it directly with fixed letters.
- **Dictionary:** `Init()` returns a command that calls the `Loader` passed to `ui.New` and sends the result to `Update` as a `dictionaryLoadedMsg`. `dictionary.Load` runs `aspell -d en_US dump master` directly (no shell) and falls back to `/usr/share/dict/words` if aspell fails or yields no usable words. Both go through `dictionary.Parse`, which keeps only words made of the lowercase letters a to z, so proper nouns, possessives and accented words are dropped. It also drops Roman numerals such as `xiii`, which aspell lists as words. The splash page ignores key presses until the dictionary is set, because a round needs it. If loading fails, the program quits and `main` prints `Model.Err()` once the terminal is restored.
- **Word rules** (`internal/game`): `CanForm` checks letter membership, not counts, on purpose, because letters can be reused within a word (the game is inspired by the NYT Spelling Bee). A word scores once; see `Submit` and `Outcome` in `game.go`.
- **Centre letter:** the first letter passed to `game.New` is the centre (`Centre()`). Keep it first in anything that reorders the letters, as `Shuffle` does; `RandomLetters` never deals a `rareLetters` one there. Using it is optional: a word that does scores `CentreBonus` extra (`UsesCentre`). The hive highlights its tile, even while the tiles flash (`tileStyle`), the sidebar and the summary underline it in words (`markCentre`), and `resultToast` notes the bonus, except on a pangram, whose banner stands for both.
- **Pangrams:** a word using every letter scores `PangramBonus` extra; see `IsPangram` and `WordScore`. `Score` is letter values only, so use `WordScore` for what a word is worth in a round. `MaxScore`, `Points` and `Result.Points` already include both bonuses, so the UI must not add them again. The sidebar counts pangrams only in a round that has one (`foundLines` in `view.go`).
- **Ranks:** `internal/game/rank.go` holds the ladder (`ranks`, each with a `Percent` of `MaxScore`); its doc comments cover rounding and a `MaxScore` of 0. The header shows `Rank()`; `ladder()` in `view.go` draws a marker per rank and labels the current one with `NextRank()`. Rank names are our own; keep NYT Spelling Bee names out (`TestRankLadder` checks).
- **Feedback** (`feedback.go`): a submitted word, or a typed letter not in play, replaces the toast, which fades and then goes; a scored word also flashes the tiles. Timers are `tea.Tick`s that carry a generation (see `updateFeedback`); tests send their messages rather than wait. A new `Outcome` needs a `reactions` entry and, unless it scores, a `reasons` entry (both in `view.go`); a missing one renders as an empty string. `typeLetters` handles a key press or a paste: it lowercases, keeps only ASCII letters in play, nudges for one that isn't, and stops at `maxInputLength`.
- **Found words:** the sidebar is rendered from `game.Found()` on every `View`; see `foundLines`. Pad cells with `lipgloss.Width`, never `len`, because `pangramMark` (`★`) is multi-byte.
- **Answer file:** with `-answers FILE`, `startRound` writes every answer to FILE. A failed write doesn't stop the round and is shown in the main view, not printed; see the comment in `startRound`.
- **Layout:** `View` lays out from the last `tea.WindowSizeMsg`. Tests that never call `resize(m, w, h)` get `defaultWidth`×`defaultHeight`. The size constants at the top of `view.go` and the comments on `frame`, `place`, `mainView`, `footerView` and `centredPane` say how the pages clamp, centre and shrink to fit.
- **Theme:** the palette is named `lipgloss.AdaptiveColor` tokens in `theme.go`. `main` passes `-theme` to `ApplyTheme`; `dark` and `light` set lipgloss's background guess globally, so only the non-parallel `TestApplyTheme` uses them.
- **Letter display:** `hive` in `view.go` lays the tiles out in the rows of `hiveRows`; its comment has the layout. Two array declarations stop the build unless `hiveSlots` equals `game.LetterCount`, so changing the letter count means changing `hiveSlots` and `hiveRows` (only `TestHiveOrder` checks `hiveRows`).
