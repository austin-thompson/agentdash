package tui

import (
	"agentdash/internal/hooks"
	"agentdash/internal/schema"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"time"
)

func duration(d time.Duration) string {
	if d < 0 {
		return "due"
	}
	if d >= 24*time.Hour {
		return fmt.Sprintf("%dd%02dh", int(d.Hours()/24), int(d.Hours())%24)
	}
	if d >= time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	if d >= time.Minute {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}
func meterLine(r schema.Meter, now time.Time) (string, string) {
	if r.Status == "missing" {
		return r.Label + "   no snapshot", "dim"
	}
	if r.Status == "error" {
		return r.Label + "   incomplete data", "ERROR"
	}
	if r.Label == "Local 5h tokens" {
		return fmt.Sprintf("%s   ~%.0f", r.Label, r.Windows[0].Value), "dim"
	}
	cells := map[string]string{"5h": "—", "weekly": "—"}
	tone := r.Status
	for _, w := range r.Windows {
		reset := "—"
		if !w.Reset.IsZero() {
			reset = duration(w.Reset.Sub(now))
			if reset == "due" {
				tone = "stale"
			}
		}
		cells[w.Name] = fmt.Sprintf("%3.0f%% %s", w.Value, reset)
	}
	label := r.Label
	if r.Mode == "snapshot" {
		age := now.Sub(r.Observed)
		if age >= 10*time.Minute {
			tone = "stale"
		}
		label += " " + duration(age)
	}
	if tone == "stale" {
		label = r.Label + " OLD"
	}
	return fmt.Sprintf("%-11s %-13s %s", label, cells["5h"], cells["weekly"]), tone
}
func (m *Model) render(plain bool) string {
	var lines []string
	add := func(tone, s string) {
		s = ansi.Truncate(hooks.Safe(s), max(1, m.width), "…")
		if !plain {
			style := lipgloss.NewStyle()
			switch tone {
			case "head":
				style = style.Bold(true).Foreground(lipgloss.Color("14"))
			case "ERROR":
				style = style.Bold(true).Foreground(lipgloss.Color("9"))
			case "WAITING", "warn", "stale":
				style = style.Bold(true).Foreground(lipgloss.Color("214"))
			case "dim", "IDLE", "QUIET":
				style = style.Faint(true)
			case "DONE", "RUNNING":
				style = style.Bold(true).Foreground(lipgloss.Color("10"))
			}
			s = style.Render(s)
		}
		lines = append(lines, s)
	}
	add("head", "AGENTDASH   5h left/reset weekly/reset")
	for _, s := range m.sources {
		if s.failed {
			add("ERROR", s.name+" poll failed · cached rows stale")
		} else if len(s.rows) == 0 {
			add("dim", s.name+" loading…")
		}
		for _, r := range s.rows {
			line, tone := meterLine(r, m.now)
			if s.failed {
				tone = "dim"
			}
			add(tone, line)
			if r.Mode == "snapshot" && tone == "stale" {
				add("dim", "  snapshot age "+duration(m.now.Sub(r.Observed)))
			}
		}
	}
	if plain {
		return strings.Join(lines, "\n")
	}
	states := m.states.List(m.now)
	add("head", fmt.Sprintf("─ SESSIONS  %d", len(states)))
	if m.readFailed {
		add("ERROR", "Cannot read event spool")
	}
	if len(states) == 0 {
		if m.seen {
			add("dim", "No active sessions")
		} else {
			add("dim", "No events since launch")
		}
	}
	room := max(1, (m.height-len(lines)-3)/2)
	for i, s := range states {
		if i >= room {
			add("dim", fmt.Sprintf("+ %d more", len(states)-i))
			break
		}
		e := s.Last
		status := s.Status(m.now)
		name := e.Agent
		if e.Node != "" {
			name += "@" + e.Node
		}
		add(status, fmt.Sprintf("%-7s %5s %s %s %.6s", status, duration(m.now.Sub(e.TS)), name, e.CWD, e.Session))
	}
	mode := ""
	if m.verbose {
		mode += " · verbose"
	}
	if m.bell {
		mode += " · bell"
	}
	add("head", "─ ACTIVITY"+mode)
	for i := len(m.feed) - 1; i >= 0 && len(lines) < m.height-1; i-- {
		e := m.feed[i]
		if !m.verbose && !hooks.Visible(e) {
			continue
		}
		tone := e.Detail
		if e.Event == "Stop" && m.now.Sub(e.TS) < 5*time.Second {
			tone = "DONE"
		}
		add(tone, e.TS.Local().Format("15:04:05")+" "+e.Agent+" "+e.Detail)
	}
	for len(lines) < m.height-1 {
		add("", "")
	}
	add("dim", "q quit  v all  b bell  d ack  r refresh")
	return strings.Join(lines[:min(len(lines), max(1, m.height))], "\n")
}
