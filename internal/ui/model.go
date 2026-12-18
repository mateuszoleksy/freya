// Package ui is freya's Bubble Tea interface:
// context → namespaces → scan → service checklist → live dashboard.
package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mateuszoleksy/freya/internal/forward"
	"github.com/mateuszoleksy/freya/internal/kube"
	"github.com/mateuszoleksy/freya/internal/ports"
)

// Options come from the command line.
type Options struct {
	Kubeconfig     string
	Context        string   // skip the context picker when set
	Namespaces     []string // skip the namespace picker when set
	AllNamespaces  bool     // scan every namespace, skip the picker
	NoAnim         bool     // keep the banner still on the dashboard
	Contexts       []string
	CurrentContext string
}

type state int

const (
	stContexts state = iota
	stConnecting
	stNamespaces
	stScanning
	stTargets
	stDashboard
)

// Namespaces left unchecked by default: cluster plumbing, rarely worth forwarding.
var systemNamespaces = map[string]bool{"kube-system": true, "kube-public": true, "kube-node-lease": true}

type (
	connectedMsg struct {
		client *kube.Client
		err    error
	}
	namespacesMsg struct {
		names []string
		err   error
	}
	scannedMsg struct {
		res kube.ScanResult
		err error
	}
	stoppedMsg struct{}
	frameMsg   struct{}
)

// frameEvery paces the dashboard banner animation.
const frameEvery = 110 * time.Millisecond

func nextFrame() tea.Cmd {
	return tea.Tick(frameEvery, func(time.Time) tea.Msg { return frameMsg{} })
}

type tunnelRow struct {
	t  forward.Tunnel
	ev forward.Event
}

type Model struct {
	opts  Options
	state state
	w, h  int
	err   error
	flash string

	ctxList checklist
	client  *kube.Client

	nsNames []string
	nsList  checklist

	spin     spinner.Model
	spinText string

	targets []kube.Target
	skipped []string
	tList   checklist
	pinned  map[int]int // target index → user-chosen local port
	locals  map[int]int // target index → assigned local port (selected only)
	editing bool
	editIdx int
	edit    textinput.Model

	engine   *forward.Engine
	rows     []tunnelRow
	logs     []string
	dashTop  int
	stopping bool
	frame    int
}

func New(opts Options) Model {
	m := Model{
		opts:   opts,
		spin:   spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(sAccent)),
		pinned: map[int]int{},
		locals: map[int]int{},
		w:      80,
		h:      24,
	}
	m.ctxList = newChecklist(opts.Contexts, false, true)
	for i, c := range opts.Contexts {
		if c == opts.CurrentContext {
			m.ctxList.cursor = i
		}
	}
	m.ctxList.scroll()

	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 5
	ti.Placeholder = "port"
	m.edit = ti

	if opts.Context != "" {
		m.state = stConnecting
		m.spinText = "connecting to " + opts.Context
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.state == stConnecting {
		return tea.Batch(m.spin.Tick, connect(m.opts.Kubeconfig, m.opts.Context))
	}
	return nil
}

// ---- commands ---------------------------------------------------------------

func connect(kubeconfig, name string) tea.Cmd {
	return func() tea.Msg {
		c, err := kube.NewClient(kubeconfig, name)
		return connectedMsg{c, err}
	}
}

func listNamespaces(c *kube.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		names, err := c.Namespaces(ctx)
		return namespacesMsg{names, err}
	}
}

func scan(c *kube.Client, namespaces []string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := c.Scan(ctx, namespaces)
		return scannedMsg{res, err}
	}
}

func waitEvent(ch <-chan forward.Event) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

// ---- update -----------------------------------------------------------------

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.layout()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case connectedMsg:
		if msg.err != nil {
			return m.fail(msg.err)
		}
		m.client = msg.client
		switch {
		case m.opts.AllNamespaces:
			return m.startScan(nil)
		case len(m.opts.Namespaces) > 0:
			return m.startScan(m.opts.Namespaces)
		}
		m.spinText = "listing namespaces in " + m.client.Context
		return m, listNamespaces(m.client)

	case namespacesMsg:
		if msg.err != nil {
			return m.fail(msg.err)
		}
		m.nsNames = msg.names
		m.nsList = newChecklist(msg.names, true, false)
		for i, n := range msg.names {
			m.nsList.checked[i] = !systemNamespaces[n]
		}
		m.state = stNamespaces
		m.layout()
		return m, nil

	case scannedMsg:
		if msg.err != nil {
			return m.fail(msg.err)
		}
		// Carry choices over a rescan: unchecked rows stay unchecked and
		// pinned ports stay pinned. Newly found services start checked.
		wasChecked, wasPinned := map[string]bool{}, map[string]int{}
		for i, t := range m.targets {
			wasChecked[t.Key()] = m.tList.checked[i]
			if p, ok := m.pinned[i]; ok {
				wasPinned[t.Key()] = p
			}
		}
		m.targets, m.skipped = msg.res.Targets, msg.res.Skipped
		m.pinned, m.locals = map[int]int{}, map[int]int{}
		m.tList = newChecklist(m.targetLabels(), true, false)
		for i, t := range m.targets {
			if on, ok := wasChecked[t.Key()]; ok {
				m.tList.checked[i] = on
			}
			if p, ok := wasPinned[t.Key()]; ok {
				m.pinned[i] = p
			}
		}
		m.state = stTargets
		m.layout()
		m.recomputeLocals()
		if len(m.targets) == 0 {
			m.flash = "no forwardable services found — esc to pick other namespaces"
		}
		return m, nil

	case forward.Event:
		m.applyEvent(msg)
		return m, waitEvent(m.engine.Events())

	case stoppedMsg:
		return m, tea.Quit

	case frameMsg:
		m.frame++
		return m, nextFrame()

	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		return m.quit()
	}
	m.flash = ""

	if m.err != nil {
		if k == "q" || k == "esc" || k == "enter" {
			return m.quit()
		}
		return m, nil
	}

	switch m.state {
	case stContexts:
		if ok, cmd := m.ctxList.update(msg); ok {
			return m, cmd
		}
		switch k {
		case "enter":
			if i := m.ctxList.current(); i >= 0 {
				m.state = stConnecting
				m.spinText = "connecting to " + m.opts.Contexts[i]
				return m, tea.Batch(m.spin.Tick, connect(m.opts.Kubeconfig, m.opts.Contexts[i]))
			}
		case "q", "esc":
			return m.quit()
		}

	case stNamespaces:
		if ok, cmd := m.nsList.update(msg); ok {
			return m, cmd
		}
		switch k {
		case "enter":
			var picked []string
			for _, i := range m.nsList.selected() {
				picked = append(picked, m.nsNames[i])
			}
			if len(picked) == 0 {
				m.flash = "select at least one namespace"
				return m, nil
			}
			return m.startScan(picked)
		case "esc":
			if m.opts.Context == "" {
				m.state = stContexts
			}
		case "q":
			return m.quit()
		}

	case stTargets:
		if m.editing {
			return m.editKey(msg)
		}
		if ok, cmd := m.tList.update(msg); ok {
			if !m.tList.filtering && (k == "space" || k == " " || k == "a") {
				m.recomputeLocals() // selection changed: re-balance local ports
			}
			return m, cmd
		}
		switch k {
		case "e":
			if i := m.tList.current(); i >= 0 {
				m.editing, m.editIdx = true, i
				m.edit.SetValue(strconv.Itoa(m.localFor(i)))
				m.edit.CursorEnd()
				return m, m.edit.Focus()
			}
		case "r":
			return m.startScan(m.scannedNamespaces())
		case "enter":
			return m.startForwarding()
		case "esc":
			if len(m.opts.Namespaces) == 0 && !m.opts.AllNamespaces {
				m.state = stNamespaces
			}
		case "q":
			return m.quit()
		}

	case stDashboard:
		switch k {
		case "q", "esc":
			return m.quit()
		case "up", "k":
			m.dashTop = max(m.dashTop-1, 0)
		case "down", "j":
			m.dashTop = min(m.dashTop+1, max(len(m.rows)-m.dashRows(), 0))
		}
	}
	return m, nil
}

func (m Model) editKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.editing = false
		m.edit.Blur()
		return m, nil
	case "enter":
		p, err := strconv.Atoi(strings.TrimSpace(m.edit.Value()))
		if err != nil || p < 1 || p > 65535 {
			m.flash = "port must be a number between 1 and 65535"
			return m, nil
		}
		for i, q := range m.pinned {
			if q == p && i != m.editIdx {
				m.flash = fmt.Sprintf("port %d is already pinned to %s", p, m.targets[i].Service)
				return m, nil
			}
		}
		if !ports.IsFree(p) {
			m.flash = fmt.Sprintf("port %d is already in use on this machine", p)
			return m, nil
		}
		if p < 1024 {
			m.flash = fmt.Sprintf("note: binding port %d usually needs root", p)
		}
		m.pinned[m.editIdx] = p
		m.tList.checked[m.editIdx] = true
		m.editing = false
		m.edit.Blur()
		m.recomputeLocals()
		return m, nil
	}
	var cmd tea.Cmd
	m.edit, cmd = m.edit.Update(msg)
	return m, cmd
}

func (m Model) fail(err error) (tea.Model, tea.Cmd) {
	m.err = err
	return m, nil
}

func (m Model) quit() (tea.Model, tea.Cmd) {
	if m.engine == nil {
		return m, tea.Quit
	}
	if m.stopping {
		return m, tea.Quit // second ctrl+c: don't wait
	}
	m.stopping = true
	e := m.engine
	return m, func() tea.Msg { e.Stop(); return stoppedMsg{} }
}

func (m Model) startScan(namespaces []string) (tea.Model, tea.Cmd) {
	m.state = stScanning
	if len(namespaces) == 0 {
		m.spinText = "scanning services in all namespaces"
	} else {
		m.spinText = fmt.Sprintf("scanning services in %d namespace(s)", len(namespaces))
	}
	return m, tea.Batch(m.spin.Tick, scan(m.client, namespaces))
}

func (m Model) scannedNamespaces() []string {
	if m.opts.AllNamespaces {
		return nil
	}
	if len(m.opts.Namespaces) > 0 {
		return m.opts.Namespaces
	}
	var out []string
	for _, i := range m.nsList.selected() {
		out = append(out, m.nsNames[i])
	}
	return out
}

func (m Model) startForwarding() (tea.Model, tea.Cmd) {
	sel := m.tList.selected()
	if len(sel) == 0 {
		m.flash = "nothing selected — space toggles, a selects all"
		return m, nil
	}
	m.recomputeLocals()
	tunnels := make([]forward.Tunnel, 0, len(sel))
	m.rows = m.rows[:0]
	for id, i := range sel {
		t := forward.Tunnel{ID: id, Target: m.targets[i], Local: m.locals[i]}
		tunnels = append(tunnels, t)
		m.rows = append(m.rows, tunnelRow{t: t, ev: forward.Event{ID: id, Status: forward.Connecting}})
	}
	for _, s := range m.skipped {
		m.log(sDim.Render("skipped " + s))
	}
	m.log(fmt.Sprintf("forwarding %d port(s) from %s", len(tunnels), m.client.Context))

	m.engine = forward.NewEngine(m.client)
	m.engine.Start(tunnels)
	m.state = stDashboard
	m.layout()
	if m.opts.NoAnim {
		return m, waitEvent(m.engine.Events())
	}
	return m, tea.Batch(waitEvent(m.engine.Events()), nextFrame())
}

func (m *Model) applyEvent(ev forward.Event) {
	if ev.ID < 0 || ev.ID >= len(m.rows) {
		return
	}
	if ev.Log != "" {
		m.log(ev.Log)
		return
	}
	row := &m.rows[ev.ID]
	if ev.Pod == "" && ev.Status != forward.Active { // keep last known pod while reconnecting
		ev.Pod, ev.PodPort = row.ev.Pod, row.ev.PodPort
	}
	row.ev = ev
}

func (m *Model) log(s string) {
	m.logs = append(m.logs, sDim.Render(time.Now().Format("15:04:05"))+" "+s)
	if len(m.logs) > 500 {
		m.logs = m.logs[len(m.logs)-500:]
	}
}

// recomputeLocals assigns distinct free local ports to the selected targets.
func (m *Model) recomputeLocals() {
	sel := m.tList.selected()
	reqs := make([]ports.Request, len(sel))
	for n, i := range sel {
		if p, ok := m.pinned[i]; ok {
			reqs[n] = ports.Request{Want: p, Pinned: true}
		} else {
			reqs[n] = ports.Request{Want: ports.Preferred(int(m.targets[i].ServicePort))}
		}
	}
	got := ports.Assign(reqs, ports.IsFree)
	m.locals = make(map[int]int, len(sel))
	for n, i := range sel {
		m.locals[i] = got[n]
	}
}

func (m Model) localFor(i int) int {
	if p, ok := m.locals[i]; ok {
		return p
	}
	if p, ok := m.pinned[i]; ok {
		return p
	}
	return ports.Preferred(int(m.targets[i].ServicePort))
}

func (m Model) targetLabels() []string {
	out := make([]string, len(m.targets))
	for i, t := range m.targets {
		out[i] = t.Namespace + "/" + t.Service + " " + t.PortName + " " + strconv.Itoa(int(t.ServicePort))
	}
	return out
}

// ---- layout & view ------------------------------------------------------------

func (m Model) bigBanner() bool { return m.h >= 30 && m.w >= bannerWidth+2 }

// emblem is the bridge as it should look right now: on the dashboard it
// reflects tunnel health and carries one pulse per active tunnel.
func (m Model) emblem() []string {
	if m.state != stDashboard {
		return bridge(bridgeLit, 0, 0)
	}
	active, retrying := 0, 0
	for _, r := range m.rows {
		switch r.ev.Status {
		case forward.Active:
			active++
		case forward.Connecting, forward.Reconnecting:
			retrying++
		}
	}
	switch {
	case m.stopping || (active == 0 && retrying == 0):
		return bridge(bridgeIdle, 0, 0)
	case active == 0:
		return bridge(bridgeWarn, 0, 0)
	case m.opts.NoAnim:
		return bridge(bridgeLit, 0, 0)
	}
	return bridge(bridgeLit, active, m.frame)
}

func (m Model) headerHeight() int {
	if m.bigBanner() {
		return bannerHeight + 3 // banner, blank, crumbs, blank
	}
	return 4 // compact banner, blank, crumbs, blank
}

// layout sizes the lists to the terminal.
func (m *Model) layout() {
	// header + subtitle(2) + filter(1) + scroll hint(1) + footer(3)
	h := m.h - m.headerHeight() - 7
	m.ctxList.setSize(m.w, h)
	m.nsList.setSize(m.w, h)
	m.tList.setSize(m.w, h)
}

func (m Model) View() tea.View {
	var body string
	if m.err != nil {
		body = m.errorView()
	} else {
		switch m.state {
		case stContexts:
			body = m.contextsView()
		case stConnecting, stScanning:
			body = "  " + m.spin.View() + " " + sMid.Render(m.spinText) + "\n"
		case stNamespaces:
			body = m.namespacesView()
		case stTargets:
			body = m.targetsView()
		case stDashboard:
			body = m.dashboardView()
		}
	}

	var b strings.Builder
	if m.bigBanner() {
		b.WriteString(banner(m.emblem()))
	} else {
		b.WriteString(compactBanner())
	}
	b.WriteString("\n\n" + m.crumbs() + "\n\n")
	b.WriteString(body)

	// pin the help line to the bottom of the screen
	used := lipgloss.Height(b.String())
	if gap := m.h - used - 2; gap > 0 {
		b.WriteString(strings.Repeat("\n", gap))
	}
	b.WriteString("\n" + m.flashView() + "\n" + m.help())

	v := tea.NewView(b.String())
	v.AltScreen = true
	v.WindowTitle = "freya"
	return v
}

func (m Model) crumbs() string {
	steps := []string{"context", "namespaces", "services", "forward"}
	cur := map[state]int{stContexts: 0, stConnecting: 0, stNamespaces: 1, stScanning: 2, stTargets: 2, stDashboard: 3}[m.state]
	parts := make([]string, len(steps))
	for i, s := range steps {
		if i == cur {
			parts[i] = sCrumbOn.Render(s)
		} else {
			parts[i] = sCrumbOff.Render(s)
		}
	}
	out := strings.Join(parts, sDim.Render("›"))
	if m.client != nil {
		out += sDim.Render("   ⎈ ") + sMid.Render(m.client.Context)
	}
	return out
}

func (m Model) contextsView() string {
	if len(m.opts.Contexts) == 0 {
		return sWarn.Render("  no contexts in kubeconfig") + "\n"
	}
	return sTitle.Render("  Pick a cluster context") + "\n\n" +
		m.ctxList.view(func(i int) string {
			s := m.opts.Contexts[i]
			if s == m.opts.CurrentContext {
				s += "  (current)"
			}
			return s
		}) + m.filterLine(&m.ctxList)
}

func (m Model) namespacesView() string {
	n := len(m.nsList.selected())
	return sTitle.Render("  Namespaces to scan") + sDim.Render(fmt.Sprintf("   %d of %d selected", n, len(m.nsNames))) + "\n\n" +
		m.nsList.view(func(i int) string { return m.nsNames[i] }) + m.filterLine(&m.nsList)
}

func (m Model) targetsView() string {
	sel := len(m.tList.selected())
	sub := fmt.Sprintf("   %d of %d selected", sel, len(m.targets))
	if len(m.skipped) > 0 {
		sub += fmt.Sprintf(" · %d skipped", len(m.skipped))
	}
	if n := m.notReady(); n > 0 {
		sub += fmt.Sprintf(" · %d with no ready pods", n)
	}
	nsW, svcW, portW := 0, 0, 0
	for _, t := range m.targets {
		nsW = max(nsW, len(t.Namespace))
		svcW = max(svcW, len(t.Service))
		portW = max(portW, len(portLabel(t)))
	}
	nsW, svcW = min(nsW, 24), min(svcW, 36)

	out := sTitle.Render("  Services to forward") + sDim.Render(sub) + "\n\n" +
		m.tList.view(func(i int) string {
			t := m.targets[i]
			local := sDim.Render("—")
			if p, ok := m.locals[i]; ok {
				local = "localhost:" + strconv.Itoa(p)
				if _, pin := m.pinned[i]; pin {
					local += " ✎"
				}
			}
			return fmt.Sprintf("%-*s  %-*s  %-*s  %s  → %s",
				nsW, trunc(t.Namespace, nsW), svcW, trunc(t.Service, svcW), portW, portLabel(t), readiness(t), local)
		})
	if m.editing {
		out += "\n  " + sAccent.Render("local port for "+m.targets[m.editIdx].Service+": ") + m.edit.View() + "\n"
	} else {
		out += m.filterLine(&m.tList)
	}
	return out
}

func (m Model) filterLine(c *checklist) string {
	if f := c.filterView(); f != "" {
		return "\n  " + f + "\n"
	}
	return ""
}

func (m Model) errorView() string {
	return sBox.BorderForeground(red).Render(sErr.Render("✗ ")+m.err.Error()) + "\n"
}

func (m Model) flashView() string {
	if m.stopping {
		return "  " + sWarn.Render("closing tunnels…")
	}
	if m.flash != "" {
		return "  " + sWarn.Render(m.flash)
	}
	return ""
}

func (m Model) help() string {
	type kv struct{ k, v string }
	var keys []kv
	switch {
	case m.err != nil:
		keys = []kv{{"q", "quit"}}
	case m.state == stContexts:
		keys = []kv{{"↑↓", "move"}, {"/", "filter"}, {"enter", "connect"}, {"q", "quit"}}
	case m.state == stNamespaces:
		keys = []kv{{"↑↓", "move"}, {"space", "toggle"}, {"a", "all/none"}, {"/", "filter"}, {"enter", "scan"}, {"esc", "back"}, {"q", "quit"}}
	case m.state == stTargets && m.editing:
		keys = []kv{{"enter", "set port"}, {"esc", "cancel"}}
	case m.state == stTargets:
		keys = []kv{{"↑↓", "move"}, {"space", "toggle"}, {"a", "all/none"}, {"/", "filter"}, {"e", "edit port"}, {"r", "rescan"}, {"enter", "forward"}, {"esc", "back"}, {"q", "quit"}}
	case m.state == stDashboard:
		keys = []kv{{"↑↓", "scroll"}, {"q", "stop & quit"}}
	default:
		keys = []kv{{"ctrl+c", "quit"}}
	}
	parts := make([]string, len(keys))
	for i, p := range keys {
		parts[i] = sKey.Render(p.k) + " " + sDim.Render(p.v)
	}
	return fit("  "+strings.Join(parts, sDim.Render(" · ")), m.w)
}

// notReady counts targets whose service has no ready pod.
func (m Model) notReady() int {
	n := 0
	for _, t := range m.targets {
		if t.Running >= 0 && t.Ready == 0 {
			n++
		}
	}
	return n
}

// readiness renders a fixed-width "ready/running" pod count for a target.
func readiness(t kube.Target) string {
	const w = 7
	switch {
	case t.Running < 0:
		return sDim.Render(fmt.Sprintf("%-*s", w, "?"))
	case t.Running == 0:
		return sErr.Render(fmt.Sprintf("%-*s", w, "no pods"))
	case t.Ready == 0:
		return sWarn.Render(fmt.Sprintf("%-*s", w, fmt.Sprintf("0/%d", t.Running)))
	}
	return sMid.Render(fmt.Sprintf("%-*s", w, fmt.Sprintf("%d/%d", t.Ready, t.Running)))
}

func portLabel(t kube.Target) string {
	if t.PortName != "" {
		return strconv.Itoa(int(t.ServicePort)) + "/" + t.PortName
	}
	return strconv.Itoa(int(t.ServicePort))
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:max(n-1, 0)]) + "…"
}

// fit cuts a styled line to the terminal width so it never wraps (a wrapped
// line would push the help footer off the screen). w <= 0 means no limit.
func fit(s string, w int) string {
	if w <= 0 || ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }
func itoa(i int) string       { return strconv.Itoa(i) }
