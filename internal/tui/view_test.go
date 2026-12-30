package tui

import (
	"agentdash/internal/adapters"
	"agentdash/internal/schema"
	"agentdash/internal/spool"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestPartialQuota(t *testing.T) {
	now := time.Now()
	rows, err := adapters.ParseAgy([]byte(`{"command":{"data":{"groups":[{"buckets":[
		{"id":"gemini-5h","remaining_fraction":0.1},
		{"id":"3p-weekly","remaining_fraction":0.63}
	]}]}}}`), now)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"Gemini 10% / — —", "Claude/GPT — 63% / —"} {
		line, tone := meterLine(rows[i], now)
		if strings.Join(strings.Fields(line), " ") != want || tone != "ERROR" || rows[i].Status != "error" {
			t.Errorf("meter = %q, tone = %q, status = %q; want %q and incomplete status", line, tone, rows[i].Status, want)
		}
	}
}

func TestPaneLayout(t *testing.T) {
	m := New("", "", false, false)
	m.width = 40
	agy := schema.Event{Agent: "agy", Session: "agy-session", TS: m.now, Event: "Stop", Detail: "Turn complete"}
	codex := schema.Event{Agent: "codex", Session: "codex-session", TS: m.now.Add(-time.Second), Event: "Stop", Detail: "Turn complete"}
	m.states.Apply(agy)
	m.states.Apply(codex)
	m.feed = []schema.Event{codex, agy}

	for _, height := range []int{1, 8, 24} {
		m.height = height
		lines := strings.Split(ansi.Strip(m.render(false)), "\n")
		if len(lines) != height {
			t.Fatalf("height %d: got %d lines: %q", height, len(lines), lines)
		}
		if height == 1 && !strings.Contains(lines[0], "? help") {
			t.Fatalf("height 1: footer missing: %q", lines)
		}
		if height >= 4 && (!strings.Contains(lines[len(lines)-1], "2 done") || !strings.Contains(lines[len(lines)-1], "? help")) {
			t.Fatalf("height %d: status footer missing: %q", height, lines)
		}
		out := strings.Join(lines, "\n")
		if height == 8 && strings.Contains(out, "\n\n") {
			t.Fatalf("short pane has blank separators: %q", out)
		}
		if height == 24 && (!strings.Contains(out, "\n\nSESSIONS (2)") || !strings.Contains(out, "\n\nACTIVITY")) {
			t.Fatalf("tall pane is missing separators: %q", out)
		}
		if height == 24 && (!strings.Contains(out, "Time      Agent  Event") || !strings.Contains(out, "agy    \uf42e  Turn complete")) {
			t.Fatalf("activity header or descriptions are misaligned: %q", out)
		}
	}
	m.width = 70
	m.height = 26
	wideLines := strings.Split(ansi.Strip(m.render(false)), "\n")
	wideOut := strings.Join(wideLines, "\n")
	if !strings.Contains(wideOut, "codex  \uf42e  Turn complete") {
		t.Fatalf("expected second activity row on taller pane:\n%s", wideOut)
	}
	if !strings.Contains(wideLines[len(wideLines)-1], "2 done") || !strings.Contains(wideLines[len(wideLines)-1], "? help") {
		t.Fatalf("wide footer = %q", wideLines[len(wideLines)-1])
	}
}

func TestSessionTitleAndFallback(t *testing.T) {
	m := New("", "", false, false)
	m.width = 40
	m.states.Apply(schema.Event{Agent: "codex", Session: "01a2a3-titled", TS: m.now, Event: "Stop"})
	m.states.Apply(schema.Event{Agent: "agy", Session: "01a2a3-untitled", CWD: "agentic-workspace", TS: m.now, Event: "Stop"})
	m.titles = adapters.Titles{"codex": {"01a2a3-titled": "Review dashboard session titles"}}
	out := ansi.Strip(m.render(false))
	if !strings.Contains(out, "Review dashboard sessi…") || !strings.Contains(out, "agentic-worksp…  titled") {
		t.Fatal(out)
	}
}

func TestUsageAndSessionModels(t *testing.T) {
	m := New("", "", false, false)
	m.width = 40
	m.states.Apply(schema.Event{Agent: "agy", Session: "agy-test", Model: "gemini-test-medium", TS: m.now, Event: "PreInvocation"})
	m.states.Apply(schema.Event{Agent: "agy", Session: "agy-test", TS: m.now, Event: "Stop"})
	m.states.Apply(schema.Event{Agent: "codex", Session: "codex-test", TS: m.now, Event: "Stop"})
	m.sources[1].rows = []schema.Meter{{
		Label: "Codex tokens (5h)", Windows: []schema.Window{{Value: 100}},
		Usage: &schema.UsageSummary{
			Agent: "codex", Models: map[string]schema.TokenCounts{"test-model": {Total: 100, Input: 60, Output: 40, Reasoning: 10}},
			Sessions:      map[string]schema.SessionModel{"codex-test": {Model: "test-model", Effort: "high"}},
			SessionTokens: map[string]schema.TokenCounts{"codex-test": {Total: 100}},
		},
	}}
	out := ansi.Strip(m.render(false))
	if !strings.Contains(out, "gemini-test · medium") || !strings.Contains(out, "test-model · high  (~100)") {
		t.Fatal(out)
	}
	m.activeTab = tabUsage
	m.height = 8
	out = ansi.Strip(m.render(false))
	for _, want := range []string{"TOKENS BY MODEL (5h)", "CODEX", "test-model", "~100", "in 60 · out 40", "reasoning 10", "Usage", "? help"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
}

func TestQuotaAndTokenSections(t *testing.T) {
	m := New("", "", false, false)
	m.width = 40
	m.sources[0].rows = []schema.Meter{{
		Label: "Gemini",
		Windows: []schema.Window{
			{Name: "5h", Value: 98, Reset: m.now.Add(4*time.Hour + 31*time.Minute)},
			{Name: "weekly", Value: 80, Reset: m.now.Add(6 * 24 * time.Hour)},
		},
	}, {
		Label: "Codex", Mode: "snapshot", Observed: m.now.Add(-53 * time.Second),
		Windows: []schema.Window{{Name: "5h", Value: 77}},
	}}
	for i, provider := range []string{"Codex", "Antigravity"} {
		m.sources[i+1].rows = []schema.Meter{{
			Label: provider, Windows: []schema.Window{{Value: 1200000}},
			Usage: &schema.UsageSummary{},
		}}
	}
	out := m.render(true)
	want := "AGENTDASH\nQUOTA · remaining / reset\n               5h           Weekly\n" +
		"Gemini          98% / 4h31m  80% / 6d00h\n" +
		"               ██████████   ████████░░\n" +
		"Codex           77% / —     —\n" +
		"               ████████░░\n\n" +
		"LOCAL TOKENS (5h)\nCodex        ~1.2M\nAntigravity  ~1.2M"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	m.sources[0].rows = m.sources[0].rows[:1]
	m.sources[0].rows = append(m.sources[0].rows, schema.Meter{Label: "Claude/GPT", Status: "missing"})
	m.sources[1].rows = append([]schema.Meter{{Label: "Codex", Status: "missing"}}, m.sources[1].rows...)
	m.states.Apply(schema.Event{Agent: "agy", Session: "session-123456", CWD: "workspace",
		Model: "gemini-very-long-model-name-medium", Event: "PermissionRequest", TS: m.now})
	for _, h := range []int{11, 12, 14, 16} {
		m.height = h
		out = ansi.Strip(m.render(false))
		if !strings.Contains(out, "WAITING") || !strings.Contains(out, "123456") {
			t.Fatalf("short loaded pane (height=%d) hid the waiting session or its identity:\n%s", h, out)
		}
		if h == 11 && strings.Contains(out, "LOCAL TOKENS") {
			t.Fatalf("height 11 should hide LOCAL TOKENS:\n%s", out)
		}
	}
}

func TestQuotaFreshness(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		age  time.Duration
		dots string
	}{
		{10*time.Minute - time.Second, ""},
		{10 * time.Minute, "•"},
		{time.Hour - time.Second, "•"},
		{time.Hour, "••"},
		{6*time.Hour - time.Second, "••"},
		{6 * time.Hour, "•••"},
	} {
		if got := quotaDots(now.Add(-tc.age), now); got != tc.dots {
			t.Errorf("age %v: got %q, want %q", tc.age, got, tc.dots)
		}
	}
	if got := quotaDots(time.Time{}, now); got != "" {
		t.Errorf("missing timestamp: got %q", got)
	}
}

func TestQuotaSplitColoring(t *testing.T) {
	now := time.Now()
	t.Run("provider freshness split from window health", func(t *testing.T) {
		m := New("", "", false, false)
		m.now = now
		m.width = 48
		m.height = 24
		m.sources[0].rows = []schema.Meter{
			{
				// Fresh provider, low 5h (<=20%), healthy weekly.
				Label: "Gemini", Status: "warn", Observed: now.Add(-2 * time.Minute),
				Windows: []schema.Window{
					{Name: "5h", Value: 15, Reset: now.Add(time.Hour)},
					{Name: "weekly", Value: 85, Reset: now.Add(5 * 24 * time.Hour)},
				},
			},
			{
				// Tier 1 snapshot (25m): default full-weight provider+clock, due 5h amber, healthy weekly default.
				Label: "Codex", Mode: "snapshot", Status: "ok", Observed: now.Add(-25 * time.Minute),
				Windows: []schema.Window{
					{Name: "5h", Value: 83, Reset: now.Add(-5 * time.Minute)},
					{Name: "weekly", Value: 97, Reset: now.Add(6 * 24 * time.Hour)},
				},
			},
			{
				// Tier 3 snapshot (7h): red provider+clock, due 5h amber, healthy weekly default.
				Label: "Claude/GPT", Mode: "snapshot", Status: "ok", Observed: now.Add(-7 * time.Hour),
				Windows: []schema.Window{
					{Name: "5h", Value: 83, Reset: now.Add(-5 * time.Minute)},
					{Name: "weekly", Value: 97, Reset: now.Add(6 * 24 * time.Hour)},
				},
			},
		}
		lines := strings.Split(m.render(false), "\n")
		findRow := func(prefix string) (string, string) {
			for i, l := range lines {
				if strings.HasPrefix(ansi.Strip(l), prefix) {
					return l, lines[i+1]
				}
			}
			t.Fatalf("missing row %q in:\n%s", prefix, ansi.Strip(strings.Join(lines, "\n")))
			return "", ""
		}

		// Gemini: default label, amber 5h text+bar, default weekly text+bar.
		gemText, gemBar := findRow("Gemini ")
		if strings.Contains(gemText, "214mGemini") || !strings.Contains(gemText, "214m 15% / 1h00m") || strings.Contains(gemText, "214m 85%") {
			t.Fatalf("unexpected Gemini text styling: %q", gemText)
		}
		if strings.Count(gemBar, "214m") != 1 {
			t.Fatalf("expected only 5h bar amber on Gemini, got: %q", gemBar)
		}

		// Codex (25m): default provider+clock (no Faint 2m, no amber), amber due 5h text+bar, default weekly text+bar.
		codexText, codexBar := findRow("Codex " + nerdIcons.clock)
		if strings.Contains(codexText, "2m") || strings.Contains(codexText, "214mCodex") || !strings.Contains(codexText, "214m 83% / due") || strings.Contains(codexText, "214m 97%") {
			t.Fatalf("unexpected Codex text styling: %q", codexText)
		}
		if strings.Count(codexBar, "214m") != 1 {
			t.Fatalf("expected only 5h bar amber on Codex, got: %q", codexBar)
		}

		// Claude/GPT (7h): red provider+clock, amber due 5h text+bar, default weekly text+bar.
		claudeText, claudeBar := findRow("Claude/GPT " + nerdIcons.clock)
		if !strings.Contains(claudeText, "91mClaude/GPT "+nerdIcons.clock) || !strings.Contains(claudeText, "214m 83% / due") || strings.Contains(claudeText, "214m 97%") || strings.Contains(claudeText, "91m 97%") {
			t.Fatalf("unexpected Claude/GPT text styling: %q", claudeText)
		}
		if strings.Count(claudeBar, "214m") != 1 || strings.Contains(claudeBar, "91m") {
			t.Fatalf("expected only 5h bar amber on Claude/GPT, got: %q", claudeBar)
		}
	})

	t.Run("poll failure dims and partial error reds entire row", func(t *testing.T) {
		m := New("", "", false, false)
		m.now = now
		m.width = 48
		m.height = 24
		m.sources[0].failed = true
		m.sources[0].rows = []schema.Meter{{
			Label: "Gemini", Status: "warn", Observed: now.Add(-7 * time.Hour),
			Windows: []schema.Window{{Name: "5h", Value: 10, Reset: now.Add(-time.Minute)}},
		}}
		m.sources[1].rows = []schema.Meter{{
			Label: "Codex", Status: "error", Observed: now,
			Windows: []schema.Window{{Name: "5h", Value: 90, Reset: now.Add(time.Hour)}},
		}}
		lines := strings.Split(m.render(false), "\n")
		for i, l := range lines {
			stripped := ansi.Strip(l)
			if strings.HasPrefix(stripped, "Gemini ") {
				if strings.Contains(l, "214m") || strings.Contains(l, "91m") || !strings.Contains(l, "2mGemini ") || !strings.Contains(lines[i+1], "2m") {
					t.Fatalf("expected failed poll row+bar dimmed: %q / %q", l, lines[i+1])
				}
			}
			if strings.HasPrefix(stripped, "Codex ") {
				if !strings.Contains(l, "91mCodex ") || !strings.Contains(l, "91m 90% / 1h00m") || !strings.Contains(lines[i+1], "91m") {
					t.Fatalf("expected partial error row+bar red: %q / %q", l, lines[i+1])
				}
			}
		}
	})
}

func TestQuotaColumnAlignment(t *testing.T) {
	m := New("", "", false, false)
	m.width = 96 // two-column mode with leftW=42
	m.height = 24
	now := m.now
	m.sources[0].rows = []schema.Meter{
		{
			Source: "Google (Antigravity)", Label: "Gemini", Observed: now,
			Windows: []schema.Window{
				{Name: "5h", Value: 70, Reset: now.Add(2*time.Hour + 28*time.Minute)},
				{Name: "weekly", Value: 5, Reset: now.Add(5*24*time.Hour + 17*time.Hour)},
			},
		},
		{
			Source: "OpenAI (Codex)", Label: "Codex", Observed: now,
			Windows: []schema.Window{
				{Name: "5h", Value: 100, Reset: now.Add(4*time.Hour + 59*time.Minute)},
				{Name: "weekly", Value: 97, Reset: now.Add(6*24*time.Hour + 15*time.Hour)},
			},
		},
	}
	out := ansi.Strip(m.render(false))
	// 3/2/1-digit percentages all align their '%' and '/' vertically, with 2-space gap and 12-char bars.
	fullBar12 := nerdIcons.barFullL + strings.Repeat(nerdIcons.barFullM, 10) + nerdIcons.barFullR
	wantGemini := "  Gemini         70% / 2h28m    5% / 5d17h"
	wantCodex := "  Codex         100% / 4h59m   97% / 6d15h"
	wantBar := "                " + fullBar12 + "  " + fullBar12
	for _, want := range []string{wantGemini, wantCodex, wantBar} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing aligned row %q in:\n%s", want, out)
		}
	}
	// Confirm '/' slashes line up at identical column offsets across 3-, 2-, and 1-digit rows.
	var slashPos [][]int
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  Gemini ") || strings.HasPrefix(line, "  Codex ") {
			left := strings.Split(line, "│")[0]
			first := strings.Index(left, "/")
			second := strings.LastIndex(left, "/")
			slashPos = append(slashPos, []int{first, second})
		}
	}
	if len(slashPos) != 2 || slashPos[0][0] != slashPos[1][0] || slashPos[0][1] != slashPos[1][1] {
		t.Fatalf("expected '/' aligned across rows, got positions %v", slashPos)
	}
	for i, line := range strings.Split(m.render(false), "\n") {
		if w := lipgloss.Width(line); w > m.width {
			t.Fatalf("line %d exceeds width %d (%d): %q", i, m.width, w, ansi.Strip(line))
		}
	}
}

func TestQuotaHover(t *testing.T) {
	m := New("", "", false, false)
	m.width = 40
	now := m.now
	m.sources[0].rows = []schema.Meter{
		{Label: "Claude/GPT", Observed: m.now.Add(-90 * time.Minute), Windows: []schema.Window{{Name: "5h", Value: 80}}},
		{Label: "Gemini", Observed: m.now, Windows: []schema.Window{{Name: "5h", Value: 98}}},
	}
	m.sources[1].rows = []schema.Meter{{Label: "Codex", Status: "missing"}}
	render := func() []string { return strings.Split(ansi.Strip(m.render(false)), "\n") }
	rest := render()
	if rest[5] != "Claude/GPT \uf43a    80% / —     —" || rest[7] != "Gemini          98% / —     —" ||
		strings.Contains(strings.Join(rest, "\n"), "Last seen  • 10m+") {
		t.Fatalf("misaligned quota rows or unexpected inline key: %q", rest)
	}
	for _, tc := range []struct {
		mouse tea.MouseMotionMsg
		want  string
	}{
		{tea.MouseMotionMsg{X: 11, Y: 5}, "Last seen 1h 30m ago"},
		{tea.MouseMotionMsg{X: 0, Y: 7}, "Last seen 0s ago"},
		{tea.MouseMotionMsg{X: 0, Y: 9}, "Last seen unavailable"},
		{tea.MouseMotionMsg{X: 15, Y: 5}, "no sessions"},
	} {
		m.Update(tc.mouse)
		m.now = now
		got := render()
		if strings.Join(got[:m.height-2], "\n") != strings.Join(rest[:m.height-2], "\n") || !strings.Contains(got[m.height-1], tc.want) || !strings.Contains(got[m.height-1], "? help") {
			t.Fatalf("hover at %v: %q", tc.mouse, got)
		}
	}
	m.Update(tea.MouseMotionMsg{X: 0, Y: 5})
	m.Update(tea.BlurMsg{})
	if got := render()[m.height-1]; strings.Contains(got, "Last seen") || !strings.Contains(got, "no sessions") {
		t.Fatalf("hover persisted after blur: %q", got)
	}
	m.sources[0].rows[0].Observed = m.now
	fresh := render()
	if fresh[5] != "Claude/GPT      80% / —     —" || strings.Join(fresh[10:m.height-1], "\n") != strings.Join(rest[10:m.height-1], "\n") {
		t.Fatalf("clearing freshness clock moved the dashboard sections: %q", fresh)
	}
}

func TestDemoQuota(t *testing.T) {
	m := NewDemo()
	if err := m.Start(); err != nil || m.Init() != nil {
		t.Fatalf("demo started background reads: %v", err)
	}
	out, ok := m.Once()
	if !ok || !strings.Contains(out, "Google (Antigravity)") || !strings.Contains(out, "OpenAI (Codex)") ||
		!strings.Contains(out, "  Gemini • ") || !strings.Contains(out, "  Claude/GPT •• ") ||
		!strings.Contains(out, "  Codex ••• ") || !strings.Contains(out, "Last seen") {
		t.Fatalf("demo did not show grouped sources and all freshness tiers:\n%s", out)
	}
	_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: 'r'}))
	out, ok = m.Once()
	if cmd != nil || !ok || strings.Contains(out, "•") {
		t.Fatalf("demo refresh did not switch to fresh fixtures:\n%s", out)
	}
}

func TestCostEstimatesInViews(t *testing.T) {
	m := New("", "", false, false)
	m.width = 60
	m.sources[1].rows = []schema.Meter{{
		Label: "Codex", Windows: []schema.Window{{Value: 25_069_100}},
		Usage: &schema.UsageSummary{
			Agent: "codex",
			Models: map[string]schema.TokenCounts{
				"gpt-6.3-astra": {Total: 25_069_100, Input: 25_000_000, Cached: 24_700_000, Output: 69_100},
			},
		},
	}}
	out := m.render(true)
	if !strings.Contains(out, "Codex        ~25.1M   ~$4.15 (99% cached)") {
		t.Fatalf("missing provider cost estimate and cache pct:\n%s", out)
	}
	m.activeTab = tabUsage
	m.height = 10
	out = ansi.Strip(m.render(false))
	if !strings.Contains(out, "CODEX") || !strings.Contains(out, "gpt-6.3-astra") || !strings.Contains(out, "~25.1M   ~$4.15") || !strings.Contains(out, "cached 24.7M (99%)") {
		t.Fatalf("missing model cost estimate:\n%s", out)
	}
}

func TestActivityDedupAndCWD(t *testing.T) {
	m := New("", "", false, false)
	m.width = 60
	m.height = 24
	t1 := m.now.Add(-2 * time.Second)
	t2 := m.now.Add(-time.Second)
	m.feed = []schema.Event{
		{Agent: "agy", CWD: "agentdash", TS: t1, Event: "PreToolUse", Detail: "Shell command"},
		{Agent: "agy", CWD: "agentdash", TS: t2, Event: "PreToolUse", Detail: "Shell command"},
	}
	out := ansi.Strip(m.render(false))
	if !strings.Contains(out, "Time      Agent  Event") || !strings.Contains(out, "agentdash · Shell command ×2") {
		t.Fatalf("expected collapsed activity with CWD:\n%s", out)
	}
}

func TestPinnedActivityScroll(t *testing.T) {
	m := New("", "", false, false)
	m.width = 60
	m.height = 20
	for i := range 8 {
		m.feed = append(m.feed, schema.Event{
			Agent: "agy", TS: m.now.Add(time.Duration(i) * time.Second),
			Event: "Stop", Detail: fmt.Sprintf("Event-%d", i),
		})
	}
	top := ansi.Strip(m.render(false))
	if !strings.Contains(top, "Event-7") || strings.Contains(top, "ACTIVITY · ↑") {
		t.Fatalf("expected newest event at top:\n%s", top)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	scrolled := ansi.Strip(m.render(false))
	if !strings.Contains(scrolled, "QUOTA · remaining / reset") || !strings.Contains(scrolled, "ACTIVITY · ↑1") || strings.Contains(scrolled, "Event-7") {
		t.Fatalf("expected pinned quota and scrolled activity:\n%s", scrolled)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	reset := ansi.Strip(m.render(false))
	if !strings.Contains(reset, "Event-7") || strings.Contains(reset, "ACTIVITY · ↑") {
		t.Fatalf("expected esc to reset scroll:\n%s", reset)
	}
}

func TestSessionOverflowScroll(t *testing.T) {
	m := New("", "", false, false)
	m.width = 60
	m.height = 18
	for i := range 6 {
		m.states.Apply(schema.Event{
			Agent: "agy", Session: schema.SessionID(fmt.Sprintf("sess-%02d", i)),
			TS: m.now.Add(time.Duration(i) * time.Second), Event: "PreToolUse", Tool: "run_command",
		})
	}
	first := ansi.Strip(m.render(false))
	if !m.sessionsOverflow || !strings.Contains(first, "SESSIONS (6) · 1–") {
		t.Fatalf("expected sessions overflow header:\n%s", first)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	next := ansi.Strip(m.render(false))
	if !strings.Contains(next, "SESSIONS (6) · 2–") || !strings.Contains(next, "↑↓") {
		t.Fatalf("expected scrolled sessions header:\n%s", next)
	}
	// Mouse wheel up over sessions restores top session
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp, Y: m.sessionsY[0]})
	back := ansi.Strip(m.render(false))
	if !strings.Contains(back, "SESSIONS (6) · 1–") {
		t.Fatalf("expected mouse wheel up to scroll sessions back:\n%s", back)
	}
}

func TestStartBackfillsRecentEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	recent := schema.Event{TS: time.Now().UTC().Add(-time.Minute), Agent: "agy", Session: "s-recent", Event: "PreToolUse", Detail: "Shell command"}
	if err := spool.Append(path, recent); err != nil {
		t.Fatal(err)
	}
	m := New(path, "", false, false)
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if !m.seen || len(m.states) != 1 || len(m.feed) != 1 {
		t.Fatalf("expected recent event backfilled: seen=%v states=%d feed=%d", m.seen, len(m.states), len(m.feed))
	}
}

func TestTabsAndAlertBadge(t *testing.T) {
	m := New("", "", false, false)
	m.width = 60
	m.height = 16
	m.states.Apply(schema.Event{Agent: "agy", Session: "s-alert", TS: m.now, Event: "PermissionRequest", Detail: "Shell"})
	m.feed = []schema.Event{
		{Agent: "agy", CWD: "agentdash", TS: m.now, Event: "PreToolUse", Detail: "Shell command"},
	}

	// Switch right: Overview -> Activity
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'l'}))
	if m.activeTab != tabActivity {
		t.Fatalf("expected tabActivity, got %v", m.activeTab)
	}
	out := ansi.Strip(m.render(false))
	if !strings.Contains(out, "Overview•") || !strings.Contains(out, "ACTIVITY") || !strings.Contains(out, "agentdash · Shell command") {
		t.Fatalf("expected alert badge and full activity tab:\n%s", out)
	}

	// Switch right: Activity -> Usage
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyRight}))
	if m.activeTab != tabUsage {
		t.Fatalf("expected tabUsage, got %v", m.activeTab)
	}
	// 'u' toggles back to Overview
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'u'}))
	if m.activeTab != tabOverview {
		t.Fatalf("expected tabOverview via u toggle, got %v", m.activeTab)
	}
	// Direct number jump and left wrap
	m.Update(tea.KeyPressMsg(tea.Key{Code: '2'}))
	if m.activeTab != tabActivity {
		t.Fatalf("expected tabActivity via '2', got %v", m.activeTab)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'h'}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'h'}))
	if m.activeTab != tabUsage {
		t.Fatalf("expected wrap to tabUsage, got %v", m.activeTab)
	}
}

func TestWideTwoColumnOverview(t *testing.T) {
	m := New("", "", false, false)
	m.width = 96
	m.height = 20
	now := m.now
	m.sources[0].rows = []schema.Meter{{
		Label: "Gemini", Observed: now.Add(-30 * time.Minute),
		Windows: []schema.Window{{Name: "5h", Value: 75}, {Name: "weekly", Value: 90}},
	}}
	m.states.Apply(schema.Event{Agent: "codex", Session: "wide-sess", CWD: "agentdash", TS: now, Event: "PreToolUse", Detail: "Shell"})
	m.feed = []schema.Event{{Agent: "codex", CWD: "agentdash", TS: now, Event: "PreToolUse", Detail: "Shell"}}

	raw := m.render(false)
	lines := strings.Split(raw, "\n")
	if len(lines) != m.height {
		t.Fatalf("got %d lines, want %d", len(lines), m.height)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > m.width {
			t.Fatalf("line %d width %d exceeds %d: %q", i, w, m.width, ansi.Strip(line))
		}
	}
	plain := ansi.Strip(raw)
	if !strings.Contains(plain, "QUOTA · remaining / reset") || !strings.Contains(plain, "│ SESSIONS (1)") {
		t.Fatalf("expected side-by-side quota and sessions columns:\n%s", plain)
	}
	// Quota hover still works in the left column
	m.Update(tea.MouseMotionMsg{X: 2, Y: 5})
	m.now = now
	hovered := strings.Split(ansi.Strip(m.render(false)), "\n")
	if !strings.Contains(hovered[m.height-1], "Last seen 30m ago") || !strings.Contains(hovered[m.height-1], "? help") {
		t.Fatalf("expected hover footer in 2-col mode, got %q", hovered[m.height-1])
	}
}

func TestHelpDrawerToggle(t *testing.T) {
	m := New("", "", false, false)
	m.height = 20
	for _, width := range []int{40, 96} {
		m.width = width
		m.showHelp = false
		m.Update(tea.KeyPressMsg(tea.Key{Code: '?'}))
		if !m.showHelp {
			t.Fatalf("width %d: expected '?' to open help", width)
		}
		raw := m.render(false)
		lines := strings.Split(raw, "\n")
		if len(lines) != m.height {
			t.Fatalf("width %d: got %d lines, want %d", width, len(lines), m.height)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > width {
				t.Fatalf("width %d line %d width %d exceeds %d: %q", width, i, w, width, ansi.Strip(line))
			}
		}
		plain := ansi.Strip(raw)
		if !strings.Contains(plain, "h/l") || !strings.Contains(plain, "? close") {
			t.Fatalf("width %d: help drawer missing bindings or close hint:\n%s", width, plain)
		}
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
		if m.showHelp {
			t.Fatalf("width %d: expected Esc to close help", width)
		}
	}
}

func TestStatusBarAlertCallout(t *testing.T) {
	m := New("", "", false, false)
	m.width = 96
	m.height = 20
	m.states.Apply(schema.Event{Agent: "agy", Session: "s1", CWD: "agentic-workspace", Tool: "Shell", TS: m.now, Event: "PermissionRequest"})
	m.states.Apply(schema.Event{Agent: "codex", Session: "s2", CWD: "agentdash", TS: m.now.Add(-time.Second), Event: "Error", Detail: "Command failed"})

	// Switch to Usage tab: highest-priority alert (ERROR) still shows in status bar with (+1)
	m.activeTab = tabUsage
	lines := strings.Split(ansi.Strip(m.render(false)), "\n")
	bar := lines[m.height-1]
	if !strings.Contains(bar, "ERROR") || !strings.Contains(bar, "codex · agentdash · Command failed (+1)") || !strings.Contains(bar, "d ack") || !strings.Contains(bar, "? help") {
		t.Fatalf("expected prioritized alert in status bar, got %q", bar)
	}

	// First 'd' acknowledges the displayed ERROR alert, surfacing WAITING next
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'd'}))
	lines = strings.Split(ansi.Strip(m.render(false)), "\n")
	bar = lines[m.height-1]
	if !strings.Contains(bar, "WAITING") || !strings.Contains(bar, "agy · agentic-workspace · Shell") || strings.Contains(bar, "(+1)") {
		t.Fatalf("expected WAITING alert after acking ERROR, got %q", bar)
	}

	// Second 'd' clears remaining alert and returns resting status bar
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'd'}))
	lines = strings.Split(ansi.Strip(m.render(false)), "\n")
	bar = lines[m.height-1]
	if !strings.Contains(bar, "2 running") || !strings.Contains(bar, "? help") {
		t.Fatalf("expected resting status bar after ack, got %q", bar)
	}
}

func TestHeaderVersionResponsive(t *testing.T) {
	m := New("", "", false, false)
	m.SetVersion("v0.5.0")
	m.height = 16

	m.width = 96
	wideHeader := strings.Split(ansi.Strip(m.render(false)), "\n")[0]
	if !strings.Contains(wideHeader, "AGENTDASH") || !strings.HasSuffix(wideHeader, "v0.5.0") || ansi.StringWidth(wideHeader) != m.width {
		t.Fatalf("expected right-aligned brand+version on wide header, got %q (w=%d)", wideHeader, ansi.StringWidth(wideHeader))
	}

	m.width = 56
	medHeader := strings.Split(ansi.Strip(m.render(false)), "\n")[0]
	if !strings.HasSuffix(medHeader, "AGENTDASH ") || strings.Contains(medHeader, "v0.5.0") || ansi.StringWidth(medHeader) != m.width {
		t.Fatalf("expected brand without version on medium header, got %q (w=%d)", medHeader, ansi.StringWidth(medHeader))
	}

	m.width = 40
	narrowHeader := strings.Split(ansi.Strip(m.render(false)), "\n")[0]
	if strings.Contains(narrowHeader, "v0.5.0") || ansi.StringWidth(narrowHeader) > m.width {
		t.Fatalf("expected version hidden on narrow header, got %q", narrowHeader)
	}
}

func TestCompactCount(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want string
	}{
		{0, "0"},
		{14, "14"},
		{999, "999"},
		{1000, "1.0k"},
		{1250, "1.2k"},
	} {
		if got := compactCount(tc.n); got != tc.want {
			t.Errorf("compactCount(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestActivityClearKeybind(t *testing.T) {
	m := New("", "", false, false)
	m.width = 80
	m.height = 20
	m.states.Apply(schema.Event{Agent: "agy", Session: "s1", TS: m.now, Event: "PreToolUse", Detail: "Shell command"})
	m.feed = []schema.Event{
		{Agent: "agy", TS: m.now.Add(-2 * time.Second), Event: "PreToolUse", Detail: "Shell command"},
		{Agent: "agy", TS: m.now.Add(-time.Second), Event: "Stop", Detail: "Turn complete"},
	}
	m.activityScroll = 1
	before := ansi.Strip(m.render(false))
	if !strings.Contains(before, "Activity (2)") {
		t.Fatalf("expected Activity (2) before clear:\n%s", before)
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: 'c'}))
	if len(m.feed) != 0 || m.activityScroll != 0 || len(m.states) != 1 {
		t.Fatalf("expected feed and scroll cleared while keeping sessions: feed=%d scroll=%d states=%d", len(m.feed), m.activityScroll, len(m.states))
	}
	after := ansi.Strip(m.render(false))
	if !strings.Contains(after, "Activity (0)") || !strings.Contains(after, "SESSIONS (1)") {
		t.Fatalf("expected Activity (0) and preserved SESSIONS (1) after clear:\n%s", after)
	}
}

func TestStatusBarPulseSyncScrollAndSpoolError(t *testing.T) {
	m := New("", "", false, false)
	m.width = 96
	m.height = 20
	m.states.Apply(schema.Event{Agent: "agy", Session: "s1", TS: m.now, Event: "PreToolUse", Detail: "Shell"})
	m.lastSync = m.now.Add(-12 * time.Second)
	bar := func() string {
		lines := strings.Split(ansi.Strip(m.render(false)), "\n")
		return lines[m.height-1]
	}

	got := bar()
	if !strings.Contains(got, "\uead3  1 running | \uf46a  12s") || !strings.Contains(got, "? help") {
		t.Fatalf("expected running + synced status bar, got %q", got)
	}

	m.sources[0].busy = true
	got = bar()
	if !strings.Contains(got, "\uead3  1 running | \uf46a  refreshing…") {
		t.Fatalf("expected refreshing status bar, got %q", got)
	}
	m.sources[0].busy = false

	// Non-overflowing Activity scroll clamps to 0 before status bar renders
	m.activeTab = tabActivity
	m.feed = []schema.Event{{Agent: "agy", TS: m.now, Event: "Stop", Detail: "Turn 0"}}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	got = bar()
	if strings.Contains(got, "scrolled ↑") || strings.Contains(got, "Esc live") {
		t.Fatalf("expected no stale scroll indicator when activity does not overflow, got %q", got)
	}

	for i := 1; i < 20; i++ {
		m.feed = append(m.feed, schema.Event{Agent: "agy", TS: m.now.Add(time.Duration(i) * time.Second), Event: "Stop", Detail: fmt.Sprintf("Turn %d", i)})
	}
	m.activityScroll = 3
	got = bar()
	if !strings.Contains(got, "scrolled ↑3") || !strings.Contains(got, "Esc live") {
		t.Fatalf("expected scroll state and Esc live hint, got %q", got)
	}

	m.readFailed = true
	got = bar()
	if !strings.Contains(got, "ERROR") || !strings.Contains(got, "Spool read failed") || strings.Contains(got, "r retry") {
		t.Fatalf("expected spool read error pill without r retry in status bar, got %q", got)
	}
}

func TestEmptyHookGuidance(t *testing.T) {
	m := New("", "", false, false)
	m.codexHome, m.userHome = t.TempDir(), t.TempDir()
	m.checkHooks()
	render := func() string {
		lines, _ := m.renderActivitySection(48, 8, 0, 0, false, true, plainIcons)
		return strings.Join(lines, " ")
	}
	if got := render(); !strings.Contains(got, "agentdash setup") || strings.Count(got, "Missing hooks") != 2 {
		t.Fatal(got)
	}
	m.needsHooks = false
	if got := render(); !strings.Contains(got, "Waiting for activity") {
		t.Fatal(got)
	}
}
