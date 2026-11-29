package ui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

const white = "#FFFFFF"

// The palette, as named tokens. Each has a light and a dark terminal variant;
// lipgloss picks one from the terminal's background, or from ApplyTheme.
var (
	accent = lipgloss.AdaptiveColor{Light: "#5B3FC4", Dark: "#B9A3FF"}
	subtle = lipgloss.AdaptiveColor{Light: "#C9C2E3", Dark: "#4E4670"}
	muted  = lipgloss.AdaptiveColor{Light: "#6E6A80", Dark: "#9A96AE"}
	good   = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#56D364"}
	bad    = lipgloss.AdaptiveColor{Light: "#B42318", Dark: "#F47067"}
	warn   = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"}
	tileBg = lipgloss.AdaptiveColor{Light: "#E7E1FB", Dark: "#352D5C"}
	// centreBg marks the centre letter; centreFg is text on it.
	centreBg = lipgloss.AdaptiveColor{Light: "#0B7285", Dark: "#3BC9DB"}
	centreFg = lipgloss.AdaptiveColor{Light: white, Dark: "#0B1F24"}
	tileFg   = lipgloss.AdaptiveColor{Light: "#3A2A8C", Dark: "#EDE7FF"}
	// flashFg is the intro's banner when it flashes or glints.
	flashFg = lipgloss.AdaptiveColor{Light: "#000000", Dark: white}
)

// The arcade colours that are used by name.
var (
	neonCyan   = lipgloss.AdaptiveColor{Light: "#0A7EA4", Dark: "#2BD9FE"}
	neonYellow = lipgloss.AdaptiveColor{Light: "#8A7A00", Dark: "#F9F871"}
	neonCoral  = lipgloss.AdaptiveColor{Light: "#C62828", Dark: "#FF6B6B"}
)

// neon is the arcade colours, in the order a gradient runs through them:
// pink, violet, blue, cyan, mint, yellow, orange and coral.
var neon = []lipgloss.AdaptiveColor{
	{Light: "#C2188F", Dark: "#FF3CAC"},
	{Light: "#8A2BE2", Dark: "#C86BFA"},
	{Light: "#3D4FD6", Dark: "#7B8CFF"},
	neonCyan,
	{Light: "#0B8A55", Dark: "#3DFFA8"},
	neonYellow,
	{Light: "#B85C00", Dark: "#FFB347"},
	neonCoral,
}

// Theme names for ApplyTheme.
const (
	ThemeAuto  = "auto"
	ThemeDark  = "dark"
	ThemeLight = "light"
)

// ApplyTheme picks the palette's light or dark variants. ThemeAuto keeps what
// lipgloss detects from the terminal. Call it before the program starts.
func ApplyTheme(name string) error {
	switch name {
	case ThemeAuto:
	case ThemeDark:
		lipgloss.SetHasDarkBackground(true)
	case ThemeLight:
		lipgloss.SetHasDarkBackground(false)
	default:
		return fmt.Errorf("unknown theme %q, want %s, %s or %s", name, ThemeAuto, ThemeDark, ThemeLight)
	}
	return nil
}
