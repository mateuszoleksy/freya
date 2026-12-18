package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mateuszoleksy/freya/internal/kube"
)

func target(ns, name string, port int32) kube.Target {
	return kube.Target{Namespace: ns, Service: name, ServicePort: port, Ready: 1, Running: 1}
}

func TestRescanKeepsChoices(t *testing.T) {
	m := New(Options{})
	first := kube.ScanResult{Targets: []kube.Target{
		target("default", "api", 18080),
		target("default", "db", 15432),
	}}
	mm, _ := m.Update(scannedMsg{res: first})
	m = mm.(Model)
	m.tList.checked[1] = false // uncheck db
	m.pinned[0] = 19999        // pin api

	// The rescan finds a new service sorted between the two old ones.
	second := kube.ScanResult{Targets: []kube.Target{
		target("default", "api", 18080),
		target("default", "cache", 16379),
		target("default", "db", 15432),
	}}
	mm, _ = m.Update(scannedMsg{res: second})
	m = mm.(Model)

	if want := []bool{true, true, false}; !equal(m.tList.checked, want) {
		t.Errorf("checked = %v, want %v", m.tList.checked, want)
	}
	if p, ok := m.pinned[0]; !ok || p != 19999 {
		t.Errorf("api pin = %v, %v; want 19999", p, ok)
	}
	if len(m.pinned) != 1 {
		t.Errorf("pinned = %v, want only api", m.pinned)
	}
}

func TestFit(t *testing.T) {
	s := sAccent.Render(strings.Repeat("x", 50))
	if got := ansi.StringWidth(fit(s, 20)); got != 20 {
		t.Errorf("fit width = %d, want 20", got)
	}
	if fit("short", 20) != "short" {
		t.Error("fit changed a line that already fits")
	}
	if fit(s, 0) != s {
		t.Error("fit with no width changed the line")
	}
}

func equal(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
