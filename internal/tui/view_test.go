package tui

import (
	"agentdash/internal/schema"
	"charm.land/lipgloss/v2"
	"strings"
	"testing"
)

func TestNarrow(t *testing.T) {
	m := New("", "", false, false)
	m.states.Apply(schema.Event{Agent: "agy", TS: m.now, CWD: strings.Repeat("界", 64), Event: "Notification"})
	for _, width := range []int{40, 44, 50} {
		m.width = width
		out := m.render(false)
		if !strings.Contains(out, "WAITING") {
			t.Fatal(out)
		}
		for _, line := range strings.Split(out, "\n") {
			if lipgloss.Width(line) > width {
				t.Fatal(line)
			}
		}
	}
}
