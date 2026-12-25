package tui

import (
	"agentdash/internal/adapters"
	"agentdash/internal/schema"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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
		if len(lines) != height || !strings.HasPrefix(lines[len(lines)-1], "q quit") {
			t.Fatalf("height %d: footer missing from last row: %q", height, lines)
		}
		out := strings.Join(lines, "\n")
		if height == 8 && strings.Contains(out, "\n\n") {
			t.Fatalf("short pane has blank separators: %q", out)
		}
		if height == 24 && (!strings.Contains(out, "\n\nSESSIONS (2)") || !strings.Contains(out, "\n\nACTIVITY")) {
			t.Fatalf("tall pane is missing separators: %q", out)
		}
		if height == 24 && (!strings.Contains(out, "agy    Turn complete") || !strings.Contains(out, "codex  Turn complete")) {
			t.Fatalf("activity descriptions are misaligned: %q", out)
		}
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
			Sessions: map[string]schema.SessionModel{"codex-test": {Model: "test-model", Effort: "high"}},
		},
	}}
	out := ansi.Strip(m.render(false))
	if !strings.Contains(out, "gemini-test · medium") || !strings.Contains(out, "test-model · high") {
		t.Fatal(out)
	}
	m.showUsage = true
	m.height = 8
	out = ansi.Strip(m.render(false))
	for _, want := range []string{"TOKENS BY MODEL (5h)", "CODEX", "test-model", "~100", "in 60 · out 40", "reasoning 10", "u sessions"} {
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
	want := "AGENTDASH\nQUOTA · remaining / reset\n             5h             Weekly\n" +
		"Gemini       98% / 4h31m    80% / 6d00h\n" +
		"             ██████████     ████████░░\n" +
		"             —\n" +
		"Codex        77% / —        —\n" +
		"             ████████░░\n" +
		"             53s ago\n\n" +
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

func TestCostEstimatesInViews(t *testing.T) {
	m := New("", "", false, false)
	m.width = 44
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
	if !strings.Contains(out, "Codex        ~25.1M   ~$4.15") {
		t.Fatalf("missing provider cost estimate:\n%s", out)
	}
	m.showUsage = true
	m.height = 10
	out = ansi.Strip(m.render(false))
	if !strings.Contains(out, "CODEX") || !strings.Contains(out, "gpt-6.3-astra") || !strings.Contains(out, "~25.1M   ~$4.15") {
		t.Fatalf("missing model cost estimate:\n%s", out)
	}
}
