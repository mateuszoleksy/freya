package ui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// checklist is a scrollable, filterable list of checkable rows. In single
// mode it is a plain picker: no checkboxes, enter chooses the cursor row.
type checklist struct {
	labels  []string // what the filter matches against
	checked []bool
	single  bool

	visible []int // indices of rows matching the filter
	cursor  int   // position within visible
	offset  int   // first visible row on screen
	height  int
	width   int // terminal width; rows are cut to fit (0: no limit)

	filter    textinput.Model
	filtering bool
}

func newChecklist(labels []string, checked bool, single bool) checklist {
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter"
	ti.CharLimit = 64
	c := checklist{labels: labels, checked: make([]bool, len(labels)), single: single, filter: ti, height: 10}
	for i := range c.checked {
		c.checked[i] = checked
	}
	c.refilter()
	return c
}

func (c *checklist) refilter() {
	q := strings.ToLower(strings.TrimSpace(c.filter.Value()))
	c.visible = c.visible[:0]
	for i, l := range c.labels {
		if q == "" || strings.Contains(strings.ToLower(l), q) {
			c.visible = append(c.visible, i)
		}
	}
	c.cursor = clamp(c.cursor, 0, max(len(c.visible)-1, 0))
	c.scroll()
}

func (c *checklist) scroll() {
	h := max(c.height, 1)
	if c.cursor < c.offset {
		c.offset = c.cursor
	}
	if c.cursor >= c.offset+h {
		c.offset = c.cursor - h + 1
	}
	c.offset = clamp(c.offset, 0, max(len(c.visible)-h, 0))
}

func (c *checklist) setSize(w, h int) { c.width, c.height = w, max(h, 1); c.scroll() }

// current returns the row index under the cursor, or -1.
func (c *checklist) current() int {
	if len(c.visible) == 0 {
		return -1
	}
	return c.visible[c.cursor]
}

func (c *checklist) selected() []int {
	var out []int
	for i, on := range c.checked {
		if on {
			out = append(out, i)
		}
	}
	return out
}

// update handles navigation, toggling and filtering. It reports whether
// the key was consumed, so the caller can handle the rest (enter, esc...).
func (c *checklist) update(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	if c.filtering {
		switch msg.String() {
		case "enter":
			c.filtering = false
			c.filter.Blur()
			return true, nil
		case "esc":
			c.filtering = false
			c.filter.Blur()
			c.filter.SetValue("")
			c.refilter()
			return true, nil
		case "up", "down":
			// fall through to navigation while typing
		default:
			var cmd tea.Cmd
			c.filter, cmd = c.filter.Update(msg)
			c.refilter()
			return true, cmd
		}
	}

	switch msg.String() {
	case "up", "k":
		c.cursor = max(c.cursor-1, 0)
	case "down", "j":
		c.cursor = min(c.cursor+1, max(len(c.visible)-1, 0))
	case "pgup", "ctrl+u":
		c.cursor = max(c.cursor-c.height, 0)
	case "pgdown", "ctrl+d":
		c.cursor = min(c.cursor+c.height, max(len(c.visible)-1, 0))
	case "home", "g":
		c.cursor = 0
	case "end", "G":
		c.cursor = max(len(c.visible)-1, 0)
	case "/":
		c.filtering = true
		return true, c.filter.Focus()
	case "space", " ":
		if c.single {
			return false, nil
		}
		if i := c.current(); i >= 0 {
			c.checked[i] = !c.checked[i]
		}
	case "a":
		if c.single {
			return false, nil
		}
		// Toggle every row that passes the filter: if all are on, turn them off.
		all := true
		for _, i := range c.visible {
			all = all && c.checked[i]
		}
		for _, i := range c.visible {
			c.checked[i] = !all
		}
	default:
		return false, nil
	}
	c.scroll()
	return true, nil
}

// view renders the visible window; row renders one row's text.
func (c *checklist) view(row func(i int) string) string {
	var b strings.Builder
	if len(c.visible) == 0 {
		b.WriteString(sDim.Render("  nothing matches") + "\n")
	}
	end := min(c.offset+c.height, len(c.visible))
	for pos := c.offset; pos < end; pos++ {
		i := c.visible[pos]
		cur := pos == c.cursor
		pointer := "  "
		if cur {
			pointer = sCursor.Render("❯ ")
		}
		box := ""
		if !c.single {
			if c.checked[i] {
				box = sAccent.Render("[✓] ")
			} else {
				box = sDim.Render("[ ] ")
			}
		}
		text := row(i)
		switch {
		case cur:
			text = sSelected.Bold(true).Render(text)
		case !c.single && !c.checked[i]:
			text = sDim.Render(text)
		}
		b.WriteString(fit(pointer+box+text, c.width) + "\n")
	}
	// scroll hint
	if len(c.visible) > c.height {
		b.WriteString(sDim.Render(strings.Repeat(" ", 2) +
			itoa(c.offset+1) + "–" + itoa(end) + " of " + itoa(len(c.visible))))
		b.WriteByte('\n')
	}
	return b.String()
}

func (c *checklist) filterView() string {
	if c.filtering || c.filter.Value() != "" {
		return c.filter.View()
	}
	return ""
}
