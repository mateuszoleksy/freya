package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mateuszoleksy/freya/internal/forward"
)

// logLines is how many log lines the dashboard shows under the table.
func (m Model) logLines() int { return clamp(m.h/5, 3, 10) }

// dashRows is how many tunnel rows fit on screen.
func (m Model) dashRows() int {
	// header, summary(2), column header(1), scroll hint(1), log title+lines(2+n), footer(3)
	return max(m.h-m.headerHeight()-9-m.logLines(), 1)
}

func (m Model) dashboardView() string {
	counts := map[forward.Status]int{}
	for _, r := range m.rows {
		counts[r.ev.Status]++
	}
	summary := sAccent.Render(fmt.Sprintf("● %d active", counts[forward.Active]))
	if n := counts[forward.Connecting]; n > 0 {
		summary += sDim.Render("  ·  ") + sWarn.Render(fmt.Sprintf("◌ %d connecting", n))
	}
	if n := counts[forward.Reconnecting]; n > 0 {
		summary += sDim.Render("  ·  ") + sWarn.Render(fmt.Sprintf("↻ %d reconnecting", n))
	}
	summary += sDim.Render(fmt.Sprintf("  ·  %d total", len(m.rows)))

	localW, svcW, podW := 15, 0, 0
	for _, r := range m.rows {
		svcW = max(svcW, len(svcLabel(r.t)))
		podW = max(podW, len(podLabel(r.ev)))
	}
	svcW, podW = min(svcW, 48), min(max(podW, 3), 44)

	var b strings.Builder
	b.WriteString("  " + summary + "\n\n")
	b.WriteString(sDim.Render(fmt.Sprintf("    %-*s   %-*s   %-*s  %s", localW, "LOCAL", svcW, "SERVICE", podW, "POD", "↻")) + "\n")

	end := min(m.dashTop+m.dashRows(), len(m.rows))
	for _, r := range m.rows[m.dashTop:end] {
		icon, style := statusIcon(r.ev.Status)
		local := "localhost:" + strconv.Itoa(r.t.Local)
		line := fmt.Sprintf("%-*s → %-*s   %-*s  %s", localW, local,
			svcW, trunc(svcLabel(r.t), svcW), podW, trunc(podLabel(r.ev), podW), reconnects(r.ev.Reconnects))
		if r.ev.Status == forward.Reconnecting && r.ev.Err != "" {
			line += "  " + sErr.Render(trunc(r.ev.Err, max(m.w-len(line)-8, 10)))
		}
		b.WriteString("  " + style.Render(icon) + " " + colorize(r.ev.Status, line) + "\n")
	}
	if len(m.rows) > m.dashRows() {
		b.WriteString(sDim.Render(fmt.Sprintf("  %d–%d of %d", m.dashTop+1, end, len(m.rows))) + "\n")
	}

	b.WriteString("\n" + sDim.Render("  ── log ") + sDim.Render(strings.Repeat("─", max(m.w-10, 0))) + "\n")
	start := max(len(m.logs)-m.logLines(), 0)
	for _, l := range m.logs[start:] {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

func statusIcon(s forward.Status) (string, interface{ Render(...string) string }) {
	switch s {
	case forward.Active:
		return "●", sAccent
	case forward.Connecting:
		return "◌", sWarn
	case forward.Reconnecting:
		return "↻", sWarn
	default:
		return "○", sDim
	}
}

func colorize(s forward.Status, line string) string {
	if s == forward.Active {
		return sSelected.Render(line)
	}
	return sDim.Render(line)
}

func svcLabel(t forward.Tunnel) string {
	return t.Target.Namespace + "/" + t.Target.Service + ":" + strconv.Itoa(int(t.Target.ServicePort))
}

func podLabel(ev forward.Event) string {
	if ev.Pod == "" {
		return "—"
	}
	return ev.Pod + ":" + strconv.Itoa(int(ev.PodPort))
}

func reconnects(n int) string {
	if n == 0 {
		return " "
	}
	return strconv.Itoa(n)
}
