package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Bifröst, the rainbow bridge between the realms: your machine on the left
// foot, the cluster on the right. Three nested bands, each its own colour.
// On the dashboard, pulses of light cross the bands, one per active tunnel.
//
//	    ╭───────╮
//	  ╭─╯╭─────╮╰─╮
//	 ╭╯╭─╯╭───╮╰─╮╰╮
//	 │╭╯╭─╯   ╰─╮╰╮│
//	 ││╭╯       ╰╮││
//	▀▀▀▀▀       ▀▀▀▀▀

const (
	bridgeW = 17
	bridgeH = 6
)

type cell struct {
	row, col int
	ch       rune
}

// bridgeMode is how the bridge is lit.
type bridgeMode int

const (
	bridgeLit  bridgeMode = iota // aurora colours
	bridgeIdle                   // dim: nothing connected
	bridgeWarn                   // amber: tunnels reconnecting, none up
)

var (
	bandColors = []lipgloss.Style{
		lipgloss.NewStyle().Foreground(lipgloss.Color("#39FF6A")), // aurora green
		lipgloss.NewStyle().Foreground(lipgloss.Color("#2DE2C4")), // teal
		lipgloss.NewStyle().Foreground(lipgloss.Color("#9B7BFF")), // violet
	}
	sGround    = lipgloss.NewStyle().Foreground(greenDark)
	sPulseHead = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true)
	sPulseTail = lipgloss.NewStyle().Foreground(lipgloss.Color("#C8FFE0"))
)

// bridgePaths holds each band's cells in order, from the left foot over
// the top to the right foot, the direction pulses travel.
var bridgePaths = buildPaths()

func buildPaths() [][]cell {
	// Left half of each band, bottom to top, then the top span (left→right).
	type band struct {
		left           []cell
		topRow         int
		topFrom, topTo int
	}
	bands := []band{
		{left: []cell{{4, 1, '│'}, {3, 1, '│'}, {2, 1, '╭'}, {2, 2, '╯'}, {1, 2, '╭'}, {1, 3, '─'}, {1, 4, '╯'}}, topRow: 0, topFrom: 4, topTo: 12},
		{left: []cell{{4, 2, '│'}, {3, 2, '╭'}, {3, 3, '╯'}, {2, 3, '╭'}, {2, 4, '─'}, {2, 5, '╯'}}, topRow: 1, topFrom: 5, topTo: 11},
		{left: []cell{{4, 3, '╭'}, {4, 4, '╯'}, {3, 4, '╭'}, {3, 5, '─'}, {3, 6, '╯'}}, topRow: 2, topFrom: 6, topTo: 10},
	}
	mirror := map[rune]rune{'╭': '╮', '╮': '╭', '╯': '╰', '╰': '╯'}
	paths := make([][]cell, len(bands))
	for i, b := range bands {
		p := append([]cell(nil), b.left...)
		for c := b.topFrom; c <= b.topTo; c++ {
			ch := '─'
			switch c {
			case b.topFrom:
				ch = '╭'
			case b.topTo:
				ch = '╮'
			}
			p = append(p, cell{b.topRow, c, ch})
		}
		for j := len(b.left) - 1; j >= 0; j-- {
			l := b.left[j]
			ch := l.ch
			if m, ok := mirror[ch]; ok {
				ch = m
			}
			p = append(p, cell{l.row, bridgeW - 1 - l.col, ch})
		}
		paths[i] = p
	}
	return paths
}

// bridge renders the emblem. pulses is how many lights to send across
// (capped), frame advances them one cell per tick.
func bridge(mode bridgeMode, pulses, frame int) []string {
	var grid [bridgeH][bridgeW]rune
	var style [bridgeH][bridgeW]*lipgloss.Style
	for r := range grid {
		for c := range grid[r] {
			grid[r][c] = ' '
		}
	}
	for i, p := range bridgePaths {
		st := &bandColors[i]
		switch mode {
		case bridgeIdle:
			st = &sDim
		case bridgeWarn:
			st = &sWarn
		}
		for _, c := range p {
			grid[c.row][c.col] = c.ch
			style[c.row][c.col] = st
		}
	}
	for c := range bridgeW {
		if c <= 4 || c >= bridgeW-5 {
			grid[bridgeH-1][c] = '▀'
			style[bridgeH-1][c] = &sGround
		}
	}

	// Pulses: spread over the bands and evenly along each one.
	pulses = min(pulses, 6)
	for j := range pulses {
		band := j % len(bridgePaths)
		p := bridgePaths[band]
		perBand := (pulses - band + len(bridgePaths) - 1) / len(bridgePaths)
		k := j / len(bridgePaths)
		head := (frame + k*len(p)/max(perBand, 1) + band*3) % len(p)
		h := p[head]
		style[h.row][h.col] = &sPulseHead
		if head > 0 {
			t := p[head-1]
			style[t.row][t.col] = &sPulseTail
		}
	}

	lines := make([]string, bridgeH)
	for r := range grid {
		var b strings.Builder
		for c := range grid[r] {
			s := string(grid[r][c])
			if st := style[r][c]; st != nil {
				s = st.Render(s)
			}
			b.WriteString(s)
		}
		lines[r] = b.String()
	}
	return lines
}
