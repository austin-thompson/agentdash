package tui

import (
	"agentdash/internal/schema"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestNerdFontIconsAndStatusHover(t *testing.T) {
	m := New("", "", true, true)
	m.width = 96
	m.height = 24
	now := m.now
	m.sources[0].rows = []schema.Meter{
		{Label: "Gemini", Observed: now.Add(-15 * time.Minute), Windows: []schema.Window{{Name: "5h", Value: 75}}},
		{Label: "Claude/GPT", Observed: now.Add(-90 * time.Minute), Windows: []schema.Window{{Name: "5h", Value: 50}}},
		{Label: "Codex", Observed: now.Add(-7 * time.Hour), Windows: []schema.Window{{Name: "5h", Value: 25}}},
	}
	m.states.Apply(schema.Event{Agent: "codex", Session: "s-run", CWD: "agentdash", TS: now, Event: "PreToolUse", Tool: "run_command", Detail: "Shell command"})
	m.states.Apply(schema.Event{Agent: "agy", Session: "s-done", CWD: "agentdash", TS: now.Add(-time.Second), Event: "Stop", Detail: "Turn complete"})
	m.feed = []schema.Event{
		{Agent: "codex", CWD: "agentdash", TS: now, Event: "PreToolUse", Tool: "run_command", Detail: "Shell command"},
		{Agent: "agy", CWD: "agentdash", TS: now.Add(-time.Second), Event: "PreToolUse", Tool: "edit_file", Detail: "Edit file"},
		{Agent: "agy", CWD: "agentdash", TS: now.Add(-2 * time.Second), Event: "PreToolUse", Tool: "grep_search", Detail: "Search"},
		{Agent: "agy", CWD: "agentdash", TS: now.Add(-3 * time.Second), Event: "PreToolUse", Tool: "read_file", Detail: "Read file"},
	}

	raw := m.render(false)
	plain := ansi.Strip(raw)
	for _, want := range []string{
		nerdIcons.tabOverview + "  Overview",
		nerdIcons.tabActivity + "  Activity",
		nerdIcons.tabUsage + "  Usage",
		"Gemini " + nerdIcons.clock,
		"Claude/GPT " + nerdIcons.clock,
		"Codex " + nerdIcons.clock,
		nerdIcons.barFullL,
		nerdIcons.barEmptyR,
		"St   Age  Agent  Session",
		nerdIcons.terminal + "  agentdash · Shell command",
		nerdIcons.edit + "  agentdash · Edit file",
		nerdIcons.search + "  agentdash · Search",
		nerdIcons.file + "  agentdash · Read file",
		nerdIcons.verbose,
		nerdIcons.bell,
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in nerd-font render:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "Last seen  • 10m+") {
		t.Fatalf("unexpected inline Last seen key in nerd-font mode:\n%s", plain)
	}

	// Verify provider-column freshness styling across tiers (default 10m+, amber 1h+, red 6h+)
	// with the clock icon rendered uniformly inside the provider span (never Faint/split).
	rawLines := strings.Split(raw, "\n")
	var clockLines []string
	for _, l := range rawLines {
		if strings.Contains(l, nerdIcons.clock) {
			clockLines = append(clockLines, l)
		}
	}
	if len(clockLines) != 3 {
		t.Fatalf("expected 3 freshness clock lines, got %d", len(clockLines))
	}
	if !strings.HasPrefix(clockLines[0], "Gemini "+nerdIcons.clock) {
		t.Fatalf("expected unstyled full-weight default styling for tier 1 provider+clock:\n%q", clockLines[0])
	}
	if !strings.Contains(clockLines[1], "214mClaude/GPT "+nerdIcons.clock) || !strings.Contains(clockLines[2], "91mCodex "+nerdIcons.clock) {
		t.Fatalf("expected amber (214m) tier 2 and red (91m) tier 3 provider+clock styling:\n%q\n%q", clockLines[1], clockLines[2])
	}

	// Hover over the first session's St icon in two-column mode.
	stX := m.sessionsX[0]
	stY := m.sessionsY[0] + 3 // head + colhead + rule
	m.Update(tea.MouseMotionMsg{X: stX, Y: stY})
	m.now = now
	hovered := strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(hovered[m.height-1], "Status: RUNNING") {
		t.Fatalf("expected Status: RUNNING hover tooltip at (%d,%d), got %q", stX, stY, hovered[m.height-1])
	}

	// Hover outside St column clears the status tooltip.
	m.Update(tea.MouseMotionMsg{X: stX + 4, Y: stY})
	m.now = now
	unhovered := strings.Split(ansi.Strip(m.render(false)), "\n")
	if strings.Contains(unhovered[m.height-1], "Status:") {
		t.Fatalf("unexpected status tooltip outside St column: %q", unhovered[m.height-1])
	}

	// Hover over an Activity event icon in the Overview right column (newest feed item is Read).
	actX := m.sessionsX[0] + 17
	actY := m.sessionsY[1] + 4 // blank + ACTIVITY + colhead + rule
	m.Update(tea.MouseMotionMsg{X: actX, Y: actY})
	m.now = now
	actHover := strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(actHover[m.height-1], "Event: Read") {
		t.Fatalf("expected Event: Read hover tooltip in Overview at (%d,%d), got %q", actX, actY, actHover[m.height-1])
	}

	// Hover over an Activity event icon on the dedicated Activity tab.
	m.activeTab = tabActivity
	m.Update(tea.MouseMotionMsg{X: 17, Y: 5}) // header + rule + ACTIVITY + colhead + rule
	m.now = now
	tabHover := strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(tabHover[m.height-1], "Event: Read") {
		t.Fatalf("expected Event: Read hover tooltip on Activity tab, got %q", tabHover[m.height-1])
	}
	m.activeTab = tabOverview
	m.hovering = false

	// Check width invariants across narrow, medium, and wide panes.
	for _, w := range []int{40, 44, 50, 96} {
		m.width = w
		for i, line := range strings.Split(m.render(false), "\n") {
			if lw := lipgloss.Width(line); lw > w {
				t.Fatalf("width %d line %d exceeds limit (%d): %q", w, i, lw, ansi.Strip(line))
			}
		}
	}
}

func TestPlainIconsEscapeHatch(t *testing.T) {
	m := New("", "", true, true)
	m.SetPlainIcons(true)
	m.width = 60
	m.height = 24
	now := m.now
	m.sources[0].rows = []schema.Meter{
		{Label: "Claude/GPT", Observed: now.Add(-90 * time.Minute), Windows: []schema.Window{{Name: "5h", Value: 80}}},
	}
	m.states.Apply(schema.Event{Agent: "codex", Session: "s1", CWD: "agentdash", TS: now, Event: "PreToolUse", Detail: "Shell command"})
	m.feed = []schema.Event{{Agent: "codex", CWD: "agentdash", TS: now, Event: "PreToolUse", Detail: "Shell command"}}
	m.lastSync = now.Add(-12 * time.Second)

	out := ansi.Strip(m.render(false))
	for _, want := range []string{
		"Overview",
		"Claude/GPT ••",
		"████████",
		"Last seen  • 10m+  •• 1h+  ••• 6h+",
		"Status    Age  Agent  Session",
		"RUNNING",
		"1 running | synced 12s ago | verbose | bell",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in plain-icons render:\n%s", want, out)
		}
	}
	for _, forbid := range []string{
		nerdIcons.tabOverview, nerdIcons.clock, nerdIcons.barFullL, nerdIcons.terminal, nerdIcons.sync,
	} {
		if strings.Contains(out, forbid) {
			t.Fatalf("unexpected nerd font glyph %q in plain-icons mode:\n%s", forbid, out)
		}
	}

	m.showHelp = true
	if m.footerHeight() != 5 {
		t.Fatalf("expected 5-line help drawer in plain-icons mode, got %d", m.footerHeight())
	}
}

func TestNerdFontEdgeCases(t *testing.T) {
	m := New("", "", false, false)
	m.width = 44
	m.height = 24
	now := m.now
	m.sources[0].rows = []schema.Meter{
		{Label: "Gemini", Observed: now.Add(-90 * time.Minute), Windows: []schema.Window{{Name: "5h", Value: 75}}},
	}

	// --once / render(true) stays plain Unicode even when Nerd Fonts are enabled.
	onceOut := m.render(true)
	if !strings.Contains(onceOut, "Gemini ••") || !strings.Contains(onceOut, "████████░░") || !strings.Contains(onceOut, "Last seen  • 10m+") {
		t.Fatalf("expected plain Unicode in --once output:\n%s", onceOut)
	}
	for _, forbid := range []string{nerdIcons.clock, nerdIcons.barFullL, nerdIcons.tabOverview} {
		if strings.Contains(onceOut, forbid) {
			t.Fatalf("unexpected nerd glyph %q in --once output:\n%s", forbid, onceOut)
		}
	}

	// Single-column St hover + Nerd Font alert pills (ERROR & WAITING) + hover precedence.
	m.states.Apply(schema.Event{Agent: "agy", Session: "s-wait", CWD: "agentdash", Tool: "Shell", TS: now, Event: "PermissionRequest"})
	lines := strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(lines[m.height-1], nerdIcons.alert+"  WAITING") {
		t.Fatalf("expected nerd alert pill in footer, got %q", lines[m.height-1])
	}
	stY := m.sessionsY[0] + 3
	m.Update(tea.MouseMotionMsg{X: 0, Y: stY})
	m.now = now
	hovered := strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(hovered[m.height-1], "Status: WAITING") {
		t.Fatalf("expected 1-col Status: WAITING hover to take precedence over alert pill, got %q", hovered[m.height-1])
	}

	m.hovering = false
	m.states.Apply(schema.Event{Agent: "codex", Session: "s-err", CWD: "agentdash", TS: now, Event: "Error", Detail: "boom"})
	lines = strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(lines[m.height-1], nerdIcons.errIcon+"  ERROR") {
		t.Fatalf("expected nerd error pill in footer, got %q", lines[m.height-1])
	}

	// Short pane: clipped session rows must not trigger phantom Status hover on the footer row.
	m.height = 10
	_ = m.render(false)
	m.Update(tea.MouseMotionMsg{X: 0, Y: m.height - 1})
	m.now = now
	shortLines := strings.Split(ansi.Strip(m.render(false)), "\n")
	if strings.Contains(shortLines[m.height-1], "Status:") {
		t.Fatalf("clipped session row triggered phantom hover on footer: %q", shortLines[m.height-1])
	}

	// Help drawer stays 5 lines in Nerd Font mode (hover tooltips replace the inline icon key).
	m.hovering = false
	m.showHelp = true
	m.height = 6
	if m.footerHeight() != 5 || strings.Contains(ansi.Strip(m.render(false)), "Icons") {
		t.Fatalf("expected compact 5-line help drawer without Icons row")
	}
}
