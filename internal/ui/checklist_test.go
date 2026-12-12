package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func press(c *checklist, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		default:
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		c.update(msg)
	}
}

func TestChecklistToggleAndFilter(t *testing.T) {
	c := newChecklist([]string{"default/api", "default/web", "monitoring/grafana"}, true, false)

	press(&c, "down", "space") // uncheck web
	if got := c.selected(); len(got) != 2 || got[1] != 2 {
		t.Fatalf("after toggling web: selected = %v", got)
	}

	press(&c, "/", "g", "r", "a", "enter") // filter to grafana
	if len(c.visible) != 1 || c.visible[0] != 2 {
		t.Fatalf("filter: visible = %v", c.visible)
	}

	press(&c, "a") // all visible are on → turns grafana off only
	if got := c.selected(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("after 'a' on filtered list: selected = %v", got)
	}

	press(&c, "/", "esc") // clear filter
	if len(c.visible) != 3 {
		t.Fatalf("after clearing filter: visible = %v", c.visible)
	}
}
