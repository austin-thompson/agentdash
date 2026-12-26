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
		if height == 1 && !strings.HasPrefix(lines[0], "(q)quit") {
			t.Fatalf("height 1: footer missing: %q", lines)
		}
		if height >= 4 && (!strings.HasPrefix(lines[len(lines)-2], "(q) quit") || !strings.Contains(lines[len(lines)-1], "(r) refresh")) {
			t.Fatalf("height %d: 2-line narrow footer missing: %q", height, lines)
		}
		out := strings.Join(lines, "\n")
		if height == 8 && strings.Contains(out, "\n\n") {
			t.Fatalf("short pane has blank separators: %q", out)
		}
		if height == 24 && (!strings.Contains(out, "\n\nSESSIONS (2)") || !strings.Contains(out, "\n\nACTIVITY")) {
			t.Fatalf("tall pane is missing separators: %q", out)
		}
		if height == 24 && (!strings.Contains(out, "TIME      AGENT  EVENT") || !strings.Contains(out, "agy    Turn complete") || !strings.Contains(out, "codex  Turn complete")) {
			t.Fatalf("activity header or descriptions are misaligned: %q", out)
		}
	}
	m.width = 70
	m.height = 24
	wideLines := strings.Split(ansi.Strip(m.render(false)), "\n")
	if wideLines[len(wideLines)-1] != "(q) quit  (u) usage  (v) all  (b) bell  (d) ack  (r) refresh" {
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
	if !strings.Contains(out, "Review dashboard …") || !strings.Contains(out, "agentic-w…  titled") {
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
	m.showUsage = true
	m.height = 8
	out = ansi.Strip(m.render(false))
	for _, want := range []string{"TOKENS BY MODEL (5h)", "CODEX", "test-model", "~100", "in 60 · out 40", "reasoning 10", "(u)sessions"} {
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
	want := "AGENTDASH\nQUOTA · remaining / reset\n                5h           Weekly\n" +
		"Gemini          98% / 4h31m  80% / 6d00h\n" +
		"                ██████████   ████████░░\n" +
		"Codex           77% / —      —\n" +
		"                ████████░░\n\n" +
		"LOCAL TOKENS (5h)\nCodex        ~1.2M\nAntigravity  ~1.2M"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	m.sources[0].rows = m.sources[0].rows[:1]
	m.sources[0].rows = append(m.sources[0].rows, schema.Meter{Label: "Claude/GPT", Status: "missing"})
	m.sources[1].rows = append([]schema.Meter{{Label: "Codex", Status: "missing"}}, m.sources[1].rows...)
	m.height = 11
	m.states.Apply(schema.Event{Agent: "agy", Session: "session-123456", CWD: "workspace",
		Model: "gemini-very-long-model-name-medium", Event: "PermissionRequest", TS: m.now})
	out = ansi.Strip(m.render(false))
	if !strings.Contains(out, "WAITING") || !strings.Contains(out, "123456") || strings.Contains(out, "LOCAL TOKENS") {
		t.Fatalf("short loaded pane hid the waiting session or its identity:\n%s", out)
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
	if rest[5] != "Claude/GPT ••   80% / —      —" || rest[7] != "Gemini          98% / —      —" ||
		rest[10] != "Last seen  • 10m+  •• 1h+  ••• 6h+" {
		t.Fatalf("misaligned quota rows or missing key: %q", rest)
	}
	for _, tc := range []struct {
		mouse tea.MouseMotionMsg
		want  string
	}{
		{tea.MouseMotionMsg{X: 12, Y: 5}, "Last seen 1h 30m ago"},
		{tea.MouseMotionMsg{X: 0, Y: 7}, "Last seen 0s ago"},
		{tea.MouseMotionMsg{X: 0, Y: 9}, "Last seen unavailable"},
		{tea.MouseMotionMsg{X: 15, Y: 5}, rest[m.height-1]},
	} {
		m.Update(tc.mouse)
		m.now = now
		got := render()
		if strings.Join(got[:m.height-2], "\n") != strings.Join(rest[:m.height-2], "\n") || got[m.height-1] != tc.want {
			t.Fatalf("hover at %v: %q", tc.mouse, got)
		}
	}
	m.Update(tea.MouseMotionMsg{X: 0, Y: 5})
	m.Update(tea.BlurMsg{})
	if got := render()[m.height-1]; got != rest[m.height-1] {
		t.Fatalf("hover persisted after blur: %q", got)
	}
	m.sources[0].rows[0].Observed = m.now
	fresh := render()
	if fresh[10] != "" || strings.Join(fresh[11:], "\n") != strings.Join(rest[11:], "\n") {
		t.Fatalf("hiding the key moved the dashboard sections: %q", fresh)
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
	m.showUsage = true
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
	if !strings.Contains(out, "TIME      AGENT  EVENT") || !strings.Contains(out, "agentdash · Shell command ×2") {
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
