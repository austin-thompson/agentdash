package tui

import (
	"agentdash/internal/hooks"
	"agentdash/internal/schema"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"sort"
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

func tokenCount(value float64) string {
	switch {
	case value >= 1e9:
		return fmt.Sprintf("%.1fB", value/1e9)
	case value >= 1e6:
		return fmt.Sprintf("%.1fM", value/1e6)
	case value >= 1e3:
		return fmt.Sprintf("%.1fk", value/1e3)
	default:
		return fmt.Sprintf("%.0f", value)
	}
}

func quotaRow(label, fiveHour, weekly string) string {
	return strings.TrimRight(fmt.Sprintf("%-11s  %-12s   %s", label, fiveHour, weekly), " ")
}

func meterLine(r schema.Meter, now time.Time) (string, string) {
	if r.Usage != nil {
		switch r.Status {
		case "missing":
			return r.Label + "  no local logs", "dim"
		case "loading":
			return r.Label + "  loading…", "dim"
		case "error":
			return r.Label + "  incomplete data", "ERROR"
		case "stale":
			return r.Label + "  ~" + tokenCount(r.Windows[0].Value) + " (cached)", "dim"
		default:
			return fmt.Sprintf("%-11s  %s", r.Label, "~"+tokenCount(r.Windows[0].Value)), "dim"
		}
	}
	if r.Status == "missing" {
		return r.Label + "   no snapshot", "dim"
	}
	if r.Status == "error" && len(r.Windows) == 0 {
		return r.Label + "   incomplete data", "ERROR"
	}
	cells := map[string]string{"5h": "   —", "weekly": "   —"}
	tone := r.Status
	for _, w := range r.Windows {
		reset := "—"
		if !w.Reset.IsZero() {
			reset = duration(w.Reset.Sub(now))
			if reset == "due" {
				tone = "stale"
			}
		}
		cells[w.Name] = fmt.Sprintf("%4s / %s", fmt.Sprintf("%.0f%%", w.Value), reset)
	}
	label := r.Label
	if r.Mode == "snapshot" {
		age := now.Sub(r.Observed)
		if age >= 10*time.Minute {
			tone = "stale"
		}
		label += " (" + duration(age) + ")"
	}
	if tone == "stale" {
		label = r.Label + " OLD"
	}
	if r.Status == "error" {
		tone = "ERROR"
	}
	return quotaRow(label, cells["5h"], cells["weekly"]), tone
}
func (m *Model) render(plain bool) string {
	var lines []string
	var usage []schema.Meter
	var codexModels map[string]schema.SessionModel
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
	detailView := m.showUsage && !plain
	add("head", "AGENTDASH")
	if !detailView {
		add("head", "QUOTA · remaining / reset")
		add("head", quotaRow("", "  5h", "  Weekly"))
	}
	for _, s := range m.sources {
		if s.usageOnly && len(s.rows) == 0 {
			status := "loading"
			if s.failed {
				status = "error"
			}
			usage = append(usage, schema.Meter{Label: s.name, Status: status, Usage: &schema.UsageSummary{Agent: "agy"}})
		}
		if s.failed && !s.usageOnly && !detailView {
			add("ERROR", s.name+" poll failed · cached rows stale")
		} else if len(s.rows) == 0 && !s.usageOnly && !detailView {
			add("dim", s.name+" loading…")
		}
		for _, r := range s.rows {
			if r.Usage != nil {
				if r.Usage.Agent == "codex" {
					codexModels = r.Usage.Sessions
				}
				usageRow := r
				if s.failed {
					usageRow.Status = "stale"
				}
				usage = append(usage, usageRow)
				continue
			}
			if detailView {
				continue
			}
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
	if detailView {
		add("head", "TOKENS BY MODEL (5h)")
		details := usageLines(usage, m.width)
		available := max(0, m.height-len(lines)-1)
		m.usageScroll = min(m.usageScroll, max(0, len(details)-available))
		for _, line := range details[m.usageScroll:min(len(details), m.usageScroll+available)] {
			add("", line)
		}
		return finishPane(lines, m.height, m.width, "q quit  u sessions  ↑↓ scroll  r refresh")
	}
	// Keep a session and activity row visible on short panes. The usage view
	// remains available when the summary does not fit.
	if plain || m.height >= len(lines)+len(usage)+6 {
		if plain || m.height >= len(lines)+len(usage)+10 {
			add("", "")
		}
		add("head", "LOCAL TOKENS (5h)")
		for _, r := range usage {
			line, tone := meterLine(r, m.now)
			add(tone, line)
		}
	}
	if plain {
		return strings.Join(lines, "\n")
	}
	states := m.states.List(m.now)
	sessionRows := max(1, len(states))
	models := make([]string, len(states))
	for i, s := range states {
		detail := sessionModelLabel(s.Model, codexModels[string(s.Last.Session)], s.Last.Agent)
		models[i] = detail
		if detail != "" {
			sessionRows++
		}
	}
	if m.readFailed {
		sessionRows++
	}
	// Leave space for both section headers, one activity row, and the footer.
	spaced := m.height >= len(lines)+sessionRows+6
	if spaced {
		add("", "")
	}
	add("head", fmt.Sprintf("SESSIONS (%d)", len(states)))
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
	if spaced {
		room = len(states)
	}
	showModelRows := spaced || len(lines)+sessionRows+3 <= m.height
	if showModelRows {
		room = len(states)
	}
	agentWidth := 5
	for _, s := range states[:min(room, len(states))] {
		agentWidth = max(agentWidth, min(ansi.StringWidth(sessionAgent(s.Last)), m.width/4))
	}
	for i, s := range states {
		if i == room-1 && room > 1 && len(states) > room {
			add("dim", fmt.Sprintf("+ %d more", len(states)-i))
			break
		}
		if i >= room {
			break
		}
		e := s.Last
		status := s.Status(m.now)
		prefix := fmt.Sprintf("%-7s %5s  %s  ", status, duration(m.now.Sub(e.TS)), agentColumn(sessionAgent(e), agentWidth))
		space := max(0, m.width-ansi.StringWidth(prefix))
		label := sessionLabel(m.titles[e.Agent][string(e.Session)], e, space)
		detail := models[i]
		if showModelRows {
			add(status, prefix+label)
			if detail != "" {
				add("dim", strings.Repeat(" ", min(14, m.width/3))+detail)
			}
		} else if remaining := space - ansi.StringWidth(detail) - 2; detail != "" && remaining >= 8 {
			compact := sessionLabel(m.titles[e.Agent][string(e.Session)], e, remaining)
			add(status, prefix+compact+"  "+detail)
		} else {
			add(status, prefix+label)
		}
	}
	mode := ""
	if m.verbose {
		mode += " · verbose"
	}
	if m.bell {
		mode += " · bell"
	}
	if spaced {
		add("", "")
	}
	add("head", "ACTIVITY"+mode)
	for i := len(m.feed) - 1; i >= 0 && len(lines) < m.height-1; i-- {
		e := m.feed[i]
		if !m.verbose && !hooks.Visible(e) {
			continue
		}
		tone := e.Detail
		if e.Event == "Stop" && m.now.Sub(e.TS) < 5*time.Second {
			tone = "DONE"
		}
		add(tone, e.TS.Local().Format("15:04:05")+"  "+agentColumn(e.Agent, 5)+"  "+e.Detail)
	}
	return finishPane(lines, m.height, m.width, "q quit  u usage  v all  b bell  d ack  r")
}

func finishPane(lines []string, height, width int, footer string) string {
	lines = lines[:min(len(lines), max(0, height-1))]
	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	footer = lipgloss.NewStyle().Faint(true).Render(ansi.Truncate(footer, max(1, width), "…"))
	return strings.Join(append(lines, footer), "\n")
}

func sessionModelLabel(hookModel string, details schema.SessionModel, agent string) string {
	model, effort := details.Model, details.Effort
	if agent != "codex" || model == "" {
		model, effort = hookModel, ""
	}
	if agent == "agy" {
		if split := strings.LastIndexByte(model, '-'); split > 0 {
			switch model[split+1:] {
			case "minimal", "low", "medium", "high", "xhigh", "max":
				model, effort = model[:split], model[split+1:]
			}
		}
	}
	if effort != "" {
		return model + " · " + effort
	}
	return model
}

func usageLines(meters []schema.Meter, width int) []string {
	var lines []string
	for _, r := range meters {
		if r.Status == "error" {
			lines = append(lines, r.Usage.Agent+" · incomplete data")
		}
		if r.Status == "stale" {
			lines = append(lines, r.Usage.Agent+" · cached data")
		}
		models := make([]string, 0, len(r.Usage.Models))
		for name := range r.Usage.Models {
			models = append(models, name)
		}
		sort.Slice(models, func(i, j int) bool {
			a, b := r.Usage.Models[models[i]].Total, r.Usage.Models[models[j]].Total
			if a == b {
				return models[i] < models[j]
			}
			return a > b
		})
		for _, model := range models {
			count := r.Usage.Models[model]
			label := model
			if label == "" {
				label = "Unknown model"
			}
			total := "  ~" + tokenCount(float64(count.Total))
			label = hooks.Safe(r.Usage.Agent + " " + label)
			lines = append(lines, ansi.Truncate(label, max(0, width-ansi.StringWidth(total)), "…")+total)
			if count.Input != 0 || count.Output != 0 {
				lines = append(lines, "  in "+tokenCount(float64(count.Input))+" · out "+tokenCount(float64(count.Output)))
			}
			var extra []string
			if count.Cached != 0 {
				extra = append(extra, "cached "+tokenCount(float64(count.Cached)))
			}
			if count.Reasoning != 0 {
				extra = append(extra, "reasoning "+tokenCount(float64(count.Reasoning)))
			}
			if len(extra) != 0 {
				lines = append(lines, "  "+strings.Join(extra, " · "))
			}
		}
	}
	if len(lines) == 0 {
		return []string{"No local model usage in this window"}
	}
	return lines
}

func sessionAgent(e schema.Event) string {
	if e.Node != "" {
		return e.Agent + "@" + e.Node
	}
	return e.Agent
}

func sessionLabel(title string, e schema.Event, width int) string {
	if title = strings.TrimSpace(hooks.Safe(title)); title != "" {
		return ansi.Truncate(title, width, "…")
	}
	id := []rune(hooks.Safe(string(e.Session)))
	suffix := string(id[max(0, len(id)-6):])
	folder := hooks.Safe(e.CWD)
	if space := width - ansi.StringWidth(suffix) - 2; folder != "" && space > 0 {
		return ansi.Truncate(folder, space, "…") + "  " + suffix
	}
	return ansi.Truncate(suffix, width, "…")
}

func agentColumn(name string, width int) string {
	name = ansi.Truncate(hooks.Safe(name), width, "…")
	return name + strings.Repeat(" ", width-ansi.StringWidth(name))
}
