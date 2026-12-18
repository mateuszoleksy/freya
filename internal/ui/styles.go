package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

var (
	green     = lipgloss.Color("#39FF6A")
	greenMid  = lipgloss.Color("#1FC94F")
	greenDark = lipgloss.Color("#127A30")
	muted     = lipgloss.Color("#6B7A6F")
	red       = lipgloss.Color("#FF5F6D")
	amber     = lipgloss.Color("#FFC857")

	sTitle    = lipgloss.NewStyle().Foreground(green).Bold(true)
	sAccent   = lipgloss.NewStyle().Foreground(green)
	sMid      = lipgloss.NewStyle().Foreground(greenMid)
	sDim      = lipgloss.NewStyle().Foreground(muted)
	sErr      = lipgloss.NewStyle().Foreground(red)
	sWarn     = lipgloss.NewStyle().Foreground(amber)
	sCursor   = lipgloss.NewStyle().Foreground(green).Bold(true)
	sSelected = lipgloss.NewStyle().Foreground(lipgloss.Color("#E6FFE9"))
	sKey      = lipgloss.NewStyle().Foreground(greenMid).Bold(true)
	sCrumbOn  = lipgloss.NewStyle().Foreground(lipgloss.Color("#0B1A0F")).Background(green).Bold(true).Padding(0, 1)
	sCrumbOff = lipgloss.NewStyle().Foreground(muted).Padding(0, 1)
	sBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(greenDark).Padding(0, 1)
)

// letters of "FREYA" in the ANSI Shadow figlet font.
var letters = [][]string{
	{"███████╗", "██╔════╝", "█████╗  ", "██╔══╝  ", "██║     ", "╚═╝     "},
	{"██████╗ ", "██╔══██╗", "██████╔╝", "██╔══██╗", "██║  ██║", "╚═╝  ╚═╝"},
	{"███████╗", "██╔════╝", "█████╗  ", "██╔══╝  ", "███████╗", "╚══════╝"},
	{"██╗   ██╗", "╚██╗ ██╔╝", " ╚████╔╝ ", "  ╚██╔╝  ", "   ██║   ", "   ╚═╝   "},
	{" █████╗ ", "██╔══██╗", "███████║", "██╔══██║", "██║  ██║", "╚═╝  ╚═╝"},
}

// gradient runs top to bottom, bright to deep green.
var gradient = []string{"#7CFF9B", "#39FF6A", "#22E055", "#1FC94F", "#17A43F", "#127A30"}

const (
	rune_   = "ᚠ"
	tagline = "port-forward the whole realm"
)

// emblemGap separates the bridge from the letters.
const emblemGap = "   "

// banner draws the Bifröst emblem (see bifrost.go) beside the FREYA letters.
func banner(emblem []string) string {
	var b strings.Builder
	for row := range 6 {
		var line strings.Builder
		for _, l := range letters {
			line.WriteString(l[row])
		}
		b.WriteString(emblem[row] + emblemGap)
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(gradient[row])).Render(line.String()))
		b.WriteByte('\n')
	}
	b.WriteString(sDim.Render(strings.Repeat(" ", bridgeW+len(emblemGap)) + rune_ + "  " + tagline))
	return b.String()
}

// bannerWidth is how many columns banner() needs.
var bannerWidth = func() int {
	w := bridgeW + len(emblemGap)
	for _, l := range letters {
		w += len([]rune(l[0]))
	}
	return w
}()

func compactBanner() string {
	return sTitle.Render(rune_+" FREYA") + sDim.Render("  "+tagline)
}

// bannerHeight is how many lines banner() occupies.
const bannerHeight = 7
