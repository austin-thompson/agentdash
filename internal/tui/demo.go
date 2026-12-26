package tui

import (
	"agentdash/internal/schema"
	"time"
)

// NewDemo uses synthetic readings and never starts provider or spool reads.
func NewDemo() *Model {
	m := &Model{demo: true, now: time.Now(), width: 44, height: 24}
	m.setDemoQuota()
	return m
}

func (m *Model) setDemoQuota() {
	readings := []struct {
		source string
		label  string
		age    time.Duration
	}{
		{"Google (Antigravity)", "Gemini", 15 * time.Minute},
		{"Google (Antigravity)", "Claude/GPT", 90 * time.Minute},
		{"OpenAI (Codex)", "Codex", 7 * time.Hour},
	}
	rows := make([]schema.Meter, 0, len(readings)+1)
	for _, reading := range readings {
		age := reading.age
		if m.demoFresh {
			age = 5 * time.Second
		}
		rows = append(rows, schema.Meter{
			Source: reading.source, Label: reading.label, Status: "ok", Observed: m.now.Add(-age),
			Windows: []schema.Window{
				{Name: "5h", Value: 72, Reset: m.now.Add(4 * time.Hour)},
				{Name: "weekly", Value: 63, Reset: m.now.Add(3 * 24 * time.Hour)},
			},
		})
	}
	rows = append(rows, schema.Meter{
		Label: "Codex", Status: "ok",
		Windows: []schema.Window{{Value: 1200000}},
		Usage:   &schema.UsageSummary{},
	})
	m.sources = []source{{rows: rows}}
}
