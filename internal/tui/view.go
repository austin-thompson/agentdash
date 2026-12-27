package tui

import (
	"agentdash/internal/hooks"
	"agentdash/internal/pricing"
	"agentdash/internal/schema"
	"agentdash/internal/sessions"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"math"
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
	return strings.TrimRight(fmt.Sprintf("%-15s %-12s %s", label, fiveHour, weekly), " ")
}

func quotaRowWide(label, fiveHour, weekly string, wide bool) string {
	if !wide {
		return quotaRow(label, fiveHour, weekly)
	}
	return strings.TrimRight(fmt.Sprintf("%-17s %-14s %s", label, fiveHour, weekly), " ")
}

func quotaDots(observed, now time.Time) string {
	age := now.Sub(observed)
	switch {
	case observed.IsZero() || age < 10*time.Minute:
		return ""
	case age < time.Hour:
		return "•"
	case age < 6*time.Hour:
		return "••"
	default:
		return "•••"
	}
}

func quotaLastSeen(observed, now time.Time) string {
	if observed.IsZero() {
		return "Last seen unavailable"
	}
	age := max(0, now.Sub(observed))
	var elapsed string
	switch {
	case age >= 24*time.Hour:
		elapsed = fmt.Sprintf("%dd %dh", int(age.Hours())/24, int(age.Hours())%24)
	case age >= time.Hour:
		elapsed = fmt.Sprintf("%dh %dm", int(age.Hours()), int(age.Minutes())%60)
	default:
		elapsed = duration(age)
	}
	return "Last seen " + elapsed + " ago"
}

func quotaBar(pct float64, width int) string {
	clamped := max(0.0, min(100.0, pct))
	filled := int(math.Round(clamped / 100.0 * float64(width)))
	filled = max(0, min(width, filled))
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func quotaBarLine(r schema.Meter) (string, bool) {
	return quotaBarLineWidth(r, false)
}

func quotaBarLineWidth(r schema.Meter, wide bool) (string, bool) {
	if r.Usage != nil || r.Status == "missing" || len(r.Windows) == 0 {
		return "", false
	}
	barWidth := 10
	if wide {
		barWidth = 12
	}
	bars := map[string]string{"5h": "", "weekly": ""}
	for _, w := range r.Windows {
		if w.Name == "5h" || w.Name == "weekly" {
			bars[w.Name] = quotaBar(w.Value, barWidth)
		}
	}
	if bars["5h"] == "" && bars["weekly"] == "" {
		return "", false
	}
	return quotaRowWide("", bars["5h"], bars["weekly"], wide), true
}

func usageMeterLine(r schema.Meter, width int) (string, string) {
	cost := ""
	if usd, ok, partial := pricing.EstimateSummary(r.Usage); ok {
		cost = pricing.FormatUSDPartial(usd, partial)
	}
	cache := ""
	if pct, ok := pricing.CachePercent(r.Usage); ok && width >= 46 {
		cache = fmt.Sprintf(" (%d%% cached)", pct)
	}
	switch r.Status {
	case "missing":
		return r.Label + "  no local logs", "dim"
	case "loading":
		return r.Label + "  loading…", "dim"
	case "error":
		return r.Label + "  incomplete data", "ERROR"
	case "stale":
		tok := "~" + tokenCount(r.Windows[0].Value)
		if cost != "" {
			return fmt.Sprintf("%-11s  %-8s %s (cached)", r.Label, tok, cost), "dim"
		}
		return fmt.Sprintf("%-11s  %s (cached)", r.Label, tok), "dim"
	default:
		tok := "~" + tokenCount(r.Windows[0].Value)
		if cost != "" {
			return fmt.Sprintf("%-11s  %-8s %s%s", r.Label, tok, cost, cache), "dim"
		}
		return fmt.Sprintf("%-11s  %s%s", r.Label, tok, cache), "dim"
	}
}

func meterDisplayLabel(r schema.Meter, now time.Time) string {
	label := r.Label
	if r.Source != "" {
		label = "  " + label
	}
	if dots := quotaDots(r.Observed, now); dots != "" {
		label += " " + dots
	}
	return label
}

func meterLine(r schema.Meter, now time.Time) (string, string) {
	return meterLineWidth(r, now, false)
}

func meterLineWidth(r schema.Meter, now time.Time, wide bool) (string, string) {
	if r.Usage != nil {
		return usageMeterLine(r, 0)
	}
	dots := quotaDots(r.Observed, now)
	label := meterDisplayLabel(r, now)
	if r.Status == "missing" {
		return quotaRowWide(label, "no snapshot", "", wide), "dim"
	}
	if r.Status == "error" && len(r.Windows) == 0 {
		return quotaRowWide(label, "incomplete data", "", wide), "ERROR"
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
		cells[w.Name] = fmt.Sprintf("%.0f%% / %s", w.Value, reset)
	}
	if r.Mode == "snapshot" && dots != "" {
		tone = "stale"
	}
	if r.Status == "error" {
		tone = "ERROR"
	}
	return quotaRowWide(label, cells["5h"], cells["weekly"], wide), tone
}

func styleLine(tone, s string, width int, plain bool) string {
	s = ansi.Truncate(hooks.StripControl(s), max(1, width), "…")
	if plain {
		return s
	}
	style := lipgloss.NewStyle()
	switch tone {
	case "title":
		style = style.Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("14")).Padding(0, 1)
	case "head":
		style = style.Bold(true).Foreground(lipgloss.Color("14"))
	case "ERROR":
		style = style.Bold(true).Foreground(lipgloss.Color("9"))
	case "WAITING", "warn", "stale":
		style = style.Bold(true).Foreground(lipgloss.Color("214"))
	case "dim", "IDLE", "QUIET":
		style = style.Faint(true)
	case "ACTIVE":
		style = style.Foreground(lipgloss.Color("6"))
	case "DONE", "RUNNING":
		style = style.Bold(true).Foreground(lipgloss.Color("10"))
	}
	return style.Render(s)
}

func renderHeader(width int, active tab, alertTone, version string, plain bool) string {
	if plain {
		return styleLine("head", "AGENTDASH", width, true)
	}
	badge := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("14")).Padding(0, 1).Render("AGENTDASH")
	activeStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14")).Underline(true)
	inactiveStyle := lipgloss.NewStyle().Faint(true)
	names := [tabCount]string{"Overview", "Activity", "Usage"}
	parts := []string{badge}
	for i, name := range names {
		if tab(i) == active {
			parts = append(parts, activeStyle.Render(name))
			continue
		}
		if tab(i) == tabOverview && alertTone != "" {
			dotStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
			if alertTone == "ERROR" {
				dotStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))
			}
			parts = append(parts, inactiveStyle.Render(name)+dotStyle.Render("•"))
			continue
		}
		parts = append(parts, inactiveStyle.Render(name))
	}
	left := strings.Join(parts, " ")
	if v := strings.TrimSpace(hooks.StripControl(version)); v != "" {
		ver := inactiveStyle.Render(v)
		lw, vw := ansi.StringWidth(left), ansi.StringWidth(ver)
		if lw+vw+2 <= width {
			return left + strings.Repeat(" ", width-lw-vw) + ver
		}
	}
	return ansi.Truncate(left, max(1, width), "…")
}

func joinColumns(left, right []string, leftW, rightW, totalW int) []string {
	rows := max(len(left), len(right))
	out := make([]string, rows)
	sep := lipgloss.NewStyle().Faint(true).Render(" │ ")
	for i := range rows {
		var l, r string
		if i < len(left) {
			l = ansi.Truncate(left[i], leftW, "…")
		}
		if pad := leftW - ansi.StringWidth(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		if i < len(right) {
			r = ansi.Truncate(right[i], rightW, "…")
		}
		out[i] = ansi.Truncate(l+sep+r, max(1, totalW), "…")
	}
	return out
}

func (m *Model) alertTone() string {
	tone := ""
	for _, s := range m.states.List(m.now) {
		switch s.Alert() {
		case "ERROR":
			return "ERROR"
		case "WAITING":
			tone = "WAITING"
		}
	}
	return tone
}

func (m *Model) render(plain bool) string {
	var usage []schema.Meter
	var codexModels map[string]schema.SessionModel
	sessionTokens := map[string]map[string]schema.TokenCounts{}
	for _, s := range m.sources {
		if s.usageOnly && len(s.rows) == 0 {
			status := "loading"
			if s.failed {
				status = "error"
			}
			usage = append(usage, schema.Meter{Label: s.name, Status: status, Usage: &schema.UsageSummary{Agent: "agy"}})
		}
		for _, r := range s.rows {
			if r.Usage == nil {
				continue
			}
			if r.Usage.Agent == "codex" {
				codexModels = r.Usage.Sessions
			}
			if r.Usage.Agent != "" && len(r.Usage.SessionTokens) > 0 {
				sessionTokens[r.Usage.Agent] = r.Usage.SessionTokens
			}
			usageRow := r
			if s.failed {
				usageRow.Status = "stale"
			}
			usage = append(usage, usageRow)
		}
	}

	showRules := !plain && m.height >= 12
	var header []string
	header = append(header, renderHeader(m.width, m.activeTab, m.alertTone(), m.version, plain))
	if !plain && showRules {
		header = append(header, "")
	}

	if !plain && m.activeTab == tabUsage {
		m.sessionsX, m.sessionsY = [2]int{}, [2]int{}
		m.sessionsOverflow = false
		uFooter := m.footerLines("")
		lines := append([]string(nil), header...)
		lines = append(lines, styleLine("head", "TOKENS BY MODEL (5h)", m.width, false))
		if showRules {
			lines = append(lines, styleLine("dim", strings.Repeat("─", max(1, m.width)), m.width, false))
		}
		details := usageLines(usage, m.width)
		available := max(0, m.height-len(lines)-len(uFooter))
		m.usageScroll = min(m.usageScroll, max(0, len(details)-available))
		for _, line := range details[m.usageScroll:min(len(details), m.usageScroll+available)] {
			lines = append(lines, styleLine(line.tone, line.text, m.width, false))
		}
		return finishPane(lines, m.height, m.width, uFooter)
	}

	if !plain && m.activeTab == tabActivity {
		m.sessionsX, m.sessionsY = [2]int{}, [2]int{}
		m.sessionsOverflow = false
		aFooter := m.footerLines("")
		avail := max(0, m.height-len(header)-len(aFooter))
		lines := append([]string(nil), header...)
		lines = append(lines, m.renderActivitySection(m.width, avail, showRules, true)...)
		return finishPane(lines, m.height, m.width, aFooter)
	}

	twoCol := !plain && m.width >= 88 && m.height >= 10
	if twoCol {
		leftW := min(max(42, m.width*44/100), 50)
		rightW := m.width - leftW - 3
		footerHint := m.footerLines("")
		bodyH := max(0, m.height-len(header)-len(footerHint))
		leftLines, hoverFooter := m.renderQuotaColumn(leftW, bodyH, len(header), false, usage, showRules, 0)
		footer := m.footerLines(hoverFooter)
		rightLines := m.renderSessionsAndActivity(rightW, bodyH, leftW+3, len(header), showRules, codexModels, sessionTokens)
		lines := append([]string(nil), header...)
		lines = append(lines, joinColumns(leftLines, rightLines, leftW, rightW, m.width)...)
		return finishPane(lines, m.height, m.width, footer)
	}

	footerHint := m.footerLines("")
	availH := max(0, m.height-len(header)-len(footerHint))
	quotaLines, hoverFooter := m.renderQuotaColumn(m.width, availH, len(header), plain, usage, showRules, 5)
	if plain {
		return strings.Join(append(header, quotaLines...), "\n")
	}
	footer := m.footerLines(hoverFooter)
	lines := append(header, quotaLines...)
	remH := max(0, m.height-len(lines)-len(footer))
	if remH >= 8 {
		lines = append(lines, "")
		remH--
	}
	lines = append(lines, m.renderSessionsAndActivity(m.width, remH, 0, len(lines), showRules, codexModels, sessionTokens)...)
	return finishPane(lines, m.height, m.width, footer)
}

func (m *Model) renderQuotaColumn(colW, maxH, startY int, plain bool, usage []schema.Meter, showRules bool, reserveBottom int) ([]string, string) {
	var lines []string
	wideQuota := !plain && colW >= 46
	hasQuotaRows := false
	showQuotaKey := false
	hoverFooter := ""
	add := func(tone, s string) {
		lines = append(lines, styleLine(tone, s, colW, plain))
	}
	addSection := func(title string) {
		add("head", title)
		if showRules {
			add("dim", strings.Repeat("─", max(1, colW)))
		}
	}
	addSection("QUOTA · remaining / reset")
	add("head", quotaRowWide("", "5h", "Weekly", wideQuota))
	lastSource := ""
	for _, s := range m.sources {
		if s.failed && !s.usageOnly {
			add("ERROR", s.name+" poll failed · cached rows stale")
		} else if len(s.rows) == 0 && !s.usageOnly {
			add("dim", s.name+" loading…")
		}
		for _, r := range s.rows {
			if r.Usage != nil {
				continue
			}
			if r.Source != "" && r.Source != lastSource {
				add("dim", r.Source)
				lastSource = r.Source
			}
			line, tone := meterLineWidth(r, m.now, wideQuota)
			if s.failed {
				tone = "dim"
			}
			y := startY + len(lines)
			visible := plain || len(lines) < maxH
			hasQuotaRows = hasQuotaRows || visible
			dots := quotaDots(r.Observed, m.now)
			showQuotaKey = showQuotaKey || (visible && dots != "")
			labelWidth := ansi.StringWidth(hooks.Safe(meterDisplayLabel(r, m.now)))
			if !plain && visible && m.hovering && m.pointer.Y == y && m.pointer.X >= 0 && m.pointer.X < min(labelWidth, colW) {
				hoverFooter = quotaLastSeen(r.Observed, m.now)
			}
			add(tone, line)
			if bar, ok := quotaBarLineWidth(r, wideQuota); ok {
				add(tone, bar)
			}
		}
	}
	// Keep the sections below quota in place when readings cross a freshness tier.
	if (plain && showQuotaKey) || (!plain && hasQuotaRows && len(lines)+4 <= maxH) {
		key := ""
		if showQuotaKey {
			key = "Last seen  • 10m+  •• 1h+  ••• 6h+"
		}
		add("dim", key)
	}
	// Keep a session and activity row visible on short single-column panes.
	// The usage tab remains available when the summary does not fit.
	minRoom := len(usage) + reserveBottom
	if reserveBottom == 0 {
		minRoom = len(usage) + 2
	}
	if plain || maxH >= len(lines)+minRoom {
		if plain || maxH >= len(lines)+minRoom+4 {
			add("", "")
		}
		addSection("LOCAL TOKENS (5h)")
		for _, r := range usage {
			line, tone := usageMeterLine(r, colW)
			add(tone, line)
		}
	}
	return lines, hoverFooter
}

func (m *Model) renderSessionsAndActivity(colW, availH, startX, startY int, showRules bool, codexModels map[string]schema.SessionModel, sessionTokens map[string]map[string]schema.TokenCounts) []string {
	var lines []string
	add := func(tone, s string) {
		lines = append(lines, styleLine(tone, s, colW, false))
	}
	addSection := func(title string) {
		add("head", title)
		if showRules {
			add("dim", strings.Repeat("─", max(1, colW)))
		}
	}
	states := m.states.List(m.now)
	sessionRows := max(1, len(states))
	models := make([]string, len(states))
	for i, s := range states {
		detail := sessionDetailLabel(
			sessionModelLabel(s.Model, codexModels[string(s.Last.Session)], s.Last.Agent),
			sessionTokens[s.Last.Agent][string(s.Last.Session)],
		)
		models[i] = detail
		if detail != "" {
			sessionRows++
		}
	}
	if m.readFailed {
		sessionRows++
	}
	spaced := availH >= sessionRows+5
	sessionsStart := len(lines)
	room := max(1, (availH-4)/2)
	if spaced {
		room = len(states)
	}
	showModelRows := spaced || sessionRows+2 <= availH
	if showModelRows {
		room = len(states)
	}
	m.sessionsOverflow = len(states) > room
	if !m.sessionsOverflow {
		m.sessionScroll = 0
		m.focusSessions = false
	} else {
		m.sessionScroll = min(m.sessionScroll, max(0, len(states)-room))
	}
	sessionHead := fmt.Sprintf("SESSIONS (%d)", len(states))
	if m.sessionsOverflow {
		sessionHead += fmt.Sprintf(" · %d–%d/%d", m.sessionScroll+1, min(len(states), m.sessionScroll+room), len(states))
		if m.focusSessions {
			sessionHead += " · ↑↓"
		}
	}
	addSection(sessionHead)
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
	visibleStates := states
	if len(states) > 0 {
		end := min(len(states), m.sessionScroll+room)
		visibleStates = states[m.sessionScroll:end]
	}
	agentWidth := 5
	for _, s := range visibleStates {
		agentWidth = max(agentWidth, min(ansi.StringWidth(sessionAgent(s.Last)), colW/4))
	}
	for offset, s := range visibleStates {
		i := m.sessionScroll + offset
		e := s.Last
		status := s.Status(m.now)
		prefix := fmt.Sprintf("%-7s %5s  %s  ", status, duration(m.now.Sub(e.TS)), agentColumn(sessionAgent(e), agentWidth))
		space := max(0, colW-ansi.StringWidth(prefix))
		label := sessionLabel(m.titles[e.Agent][string(e.Session)], e, space)
		detail := models[i]
		if showModelRows {
			add(status, prefix+label)
			if detail != "" {
				add("dim", strings.Repeat(" ", min(14, colW/3))+detail)
			}
		} else if remaining := space - ansi.StringWidth(detail) - 2; detail != "" && remaining >= 8 {
			compact := sessionLabel(m.titles[e.Agent][string(e.Session)], e, remaining)
			add(status, prefix+compact+"  "+detail)
		} else {
			add(status, prefix+label)
		}
	}
	m.sessionsX = [2]int{startX, startX + colW}
	m.sessionsY = [2]int{startY + sessionsStart, startY + len(lines)}
	if spaced && len(lines)+2 < availH {
		add("", "")
	}
	actAvail := max(0, availH-len(lines))
	lines = append(lines, m.renderActivitySection(colW, actAvail, showRules, false)...)
	return lines
}

func (m *Model) renderActivitySection(colW, availH int, showRules, showEmpty bool) []string {
	var lines []string
	add := func(tone, s string) {
		lines = append(lines, styleLine(tone, s, colW, false))
	}
	mode := ""
	if m.verbose {
		mode += " · verbose"
	}
	if m.bell {
		mode += " · bell"
	}
	entries := visibleActivity(m.feed, m.verbose)
	headerRows := 1
	if showRules {
		headerRows++
	}
	showActivityColHead := len(entries) > 0 && headerRows+1 < availH
	if showActivityColHead {
		headerRows++
	}
	activityAvail := max(0, availH-headerRows)
	m.activityScroll = min(m.activityScroll, max(0, len(entries)-activityAvail))
	if m.activityScroll > 0 {
		mode += fmt.Sprintf(" · ↑%d", m.activityScroll)
	}
	add("head", "ACTIVITY"+mode)
	if showRules {
		add("dim", strings.Repeat("─", max(1, colW)))
	}
	if len(entries) == 0 {
		if showEmpty {
			add("dim", "No activity yet")
		}
		return lines
	}
	if showActivityColHead {
		add("dim", "TIME      AGENT  EVENT")
	}
	for _, entry := range entries[m.activityScroll:min(len(entries), m.activityScroll+activityAvail)] {
		e := entry.event
		detail := e.Detail
		if entry.count > 1 {
			detail = fmt.Sprintf("%s ×%d", detail, entry.count)
		}
		if e.CWD != "" && colW >= 48 {
			detail = e.CWD + " · " + detail
		}
		add(activityTone(e, m.now), e.TS.Local().Format("15:04:05")+"  "+agentColumn(e.Agent, 5)+"  "+detail)
	}
	return lines
}

type activityEntry struct {
	event schema.Event
	count int
}

func visibleActivity(feed []schema.Event, verbose bool) []activityEntry {
	var out []activityEntry
	for i := len(feed) - 1; i >= 0; i-- {
		e := feed[i]
		if !verbose && !hooks.Visible(e) {
			continue
		}
		if n := len(out); n > 0 {
			prev := out[n-1].event
			if prev.Agent == e.Agent && prev.CWD == e.CWD && prev.Event == e.Event && prev.Detail == e.Detail {
				out[n-1].count++
				continue
			}
		}
		out = append(out, activityEntry{event: e, count: 1})
	}
	return out
}

func activityTone(e schema.Event, now time.Time) string {
	switch e.Event {
	case "Error":
		return "ERROR"
	case "PermissionRequest", "Notification":
		return "WAITING"
	case "Stop":
		if now.Sub(e.TS) < 30*time.Second {
			return "DONE"
		}
	}
	return e.Detail
}

func sessionDetailLabel(model string, tokens schema.TokenCounts) string {
	tok := ""
	if tokens.Total > 0 {
		tok = "(~" + tokenCount(float64(tokens.Total)) + ")"
	}
	if model != "" && tok != "" {
		return model + "  " + tok
	}
	if model != "" {
		return model
	}
	return tok
}

func (m *Model) tabName() string {
	switch m.activeTab {
	case tabActivity:
		return "Activity"
	case tabUsage:
		return "Usage"
	default:
		return "Overview"
	}
}

func statusBar(width int, left, right string) string {
	if width <= 0 {
		return ""
	}
	rw := ansi.StringWidth(right)
	if rw >= width {
		return ansi.Truncate(right, width, "…")
	}
	avail := max(0, width-rw-2)
	if avail == 0 || left == "" {
		pad := max(0, width-rw)
		return strings.Repeat(" ", pad) + right
	}
	left = ansi.Truncate(hooks.Safe(left), avail, "…")
	pad := max(2, width-ansi.StringWidth(left)-rw)
	return left + strings.Repeat(" ", pad) + right
}

func (m *Model) statusAlert() (string, string) {
	var top *sessions.State
	topTone := ""
	count := 0
	for _, s := range m.states.List(m.now) {
		alert := s.Alert()
		if alert == "" {
			continue
		}
		count++
		if top == nil || (alert == "ERROR" && topTone != "ERROR") {
			top = s
			topTone = alert
		}
	}
	if top != nil {
		e := top.Last
		parts := []string{topTone, sessionAgent(e)}
		if e.CWD != "" {
			parts = append(parts, e.CWD)
		}
		if e.Tool != "" {
			parts = append(parts, e.Tool)
		} else if e.Detail != "" {
			parts = append(parts, e.Detail)
		}
		msg := strings.Join(parts, " · ")
		if count > 1 {
			msg += fmt.Sprintf(" (+%d)", count-1)
		}
		return msg, topTone
	}
	for _, s := range m.sources {
		if s.failed {
			return s.name + " poll failed", "ERROR"
		}
	}
	return "", ""
}

func (m *Model) footerLines(hover string) []styledLine {
	var out []styledLine
	if m.showHelp && m.height >= 5 {
		out = append(out, styledLine{"dim", strings.Repeat("─", max(1, m.width))})
		if m.width >= 60 {
			out = append(out,
				styledLine{"dim", "Nav     h/l ←→ tabs · 1-3 jump · u usage · ? help"},
				styledLine{"dim", "Scroll  ↑↓/jk scroll · Tab focus · Esc top/close"},
				styledLine{"dim", "Action  v verbose · b bell · d ack · r refresh · q quit"},
			)
		} else {
			out = append(out,
				styledLine{"dim", "h/l ←→ tabs · 1-3 jump · u usage"},
				styledLine{"dim", "↑↓/jk scroll · Tab focus · Esc top"},
				styledLine{"dim", "v all · b bell · d ack · r refresh · q quit"},
			)
		}
	}
	if hover != "" && !m.showHelp {
		return append(out, styledLine{"dim", hover})
	}
	if !m.showHelp {
		if alert, tone := m.statusAlert(); alert != "" {
			right := "? help"
			if m.width >= 48 {
				if tone == "WAITING" || strings.HasPrefix(alert, "ERROR · ") {
					right = "d ack  ? help"
				} else {
					right = "r retry  ? help"
				}
			}
			return append(out, styledLine{tone, statusBar(m.width, alert, right)})
		}
	}
	parts := []string{m.tabName()}
	if m.verbose {
		parts = append(parts, "verbose")
	}
	if m.bell {
		parts = append(parts, "bell")
	}
	if m.activeTab == tabOverview && m.focusSessions {
		parts = append(parts, "sessions ↑↓")
	}
	right := "? help"
	if m.showHelp {
		right = "? close"
	} else if m.width >= 48 {
		right = "q quit  ? help"
	}
	return append(out, styledLine{"dim", statusBar(m.width, strings.Join(parts, " · "), right)})
}

func finishPane(lines []string, height, width int, footer []styledLine) string {
	if height <= 0 {
		return ""
	}
	if len(footer) > height {
		footer = footer[:height]
	}
	bodyHeight := max(0, height-len(footer))
	lines = lines[:min(len(lines), bodyHeight)]
	for len(lines) < bodyHeight {
		lines = append(lines, "")
	}
	for _, f := range footer {
		lines = append(lines, styleLine(f.tone, f.text, width, false))
	}
	return strings.Join(lines, "\n")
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

type styledLine struct {
	tone, text string
}

func alignedRow(left, right string, width int) string {
	target := min(max(width, 1), 76)
	rw := ansi.StringWidth(right)
	avail := max(0, target-rw-2)
	left = ansi.Truncate(hooks.Safe(left), avail, "…")
	pad := max(2, target-ansi.StringWidth(left)-rw)
	return left + strings.Repeat(" ", pad) + right
}

func usageLines(meters []schema.Meter, width int) []styledLine {
	var lines []styledLine
	for _, r := range meters {
		if r.Usage == nil || (len(r.Usage.Models) == 0 && r.Status != "error" && r.Status != "stale") {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, styledLine{})
		}
		provider := strings.ToUpper(r.Label)
		if provider == "" {
			provider = strings.ToUpper(r.Usage.Agent)
		}
		if len(r.Windows) > 0 {
			costStr := "—"
			if usd, ok, partial := pricing.EstimateSummary(r.Usage); ok {
				costStr = pricing.FormatUSDPartial(usd, partial)
			}
			right := fmt.Sprintf("%7s  %7s", "~"+tokenCount(r.Windows[0].Value), costStr)
			lines = append(lines, styledLine{"head", alignedRow(provider, right, width)})
		} else {
			lines = append(lines, styledLine{"head", provider})
		}
		if r.Status == "error" {
			lines = append(lines, styledLine{"ERROR", "  incomplete data"})
		}
		if r.Status == "stale" {
			lines = append(lines, styledLine{"dim", "  cached data"})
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
			costStr := "—"
			if usd, ok := pricing.Estimate(model, count); ok {
				costStr = pricing.FormatUSD(usd)
			}
			right := fmt.Sprintf("%7s  %7s", "~"+tokenCount(float64(count.Total)), costStr)
			lines = append(lines, styledLine{"", alignedRow(label, right, width)})
			if count.Input != 0 || count.Output != 0 {
				lines = append(lines, styledLine{"dim", "  in " + tokenCount(float64(count.Input)) + " · out " + tokenCount(float64(count.Output))})
			}
			var extra []string
			if count.Cached != 0 {
				cachedStr := "cached " + tokenCount(float64(count.Cached))
				if pct, ok := pricing.CachePercentCounts(count.Input, count.Cached); ok {
					cachedStr += fmt.Sprintf(" (%d%%)", pct)
				}
				extra = append(extra, cachedStr)
			}
			if count.Reasoning != 0 {
				extra = append(extra, "reasoning "+tokenCount(float64(count.Reasoning)))
			}
			if len(extra) != 0 {
				lines = append(lines, styledLine{"dim", "  " + strings.Join(extra, " · ")})
			}
		}
	}
	if len(lines) == 0 {
		return []styledLine{{"dim", "No local model usage in this window"}}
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
