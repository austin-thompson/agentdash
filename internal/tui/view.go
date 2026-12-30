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

func compactCount(n int) string {
	if n >= 1000 {
		return tokenCount(float64(n))
	}
	return fmt.Sprintf("%d", n)
}

type quotaCell struct {
	text, tone string
}

type quotaRow struct {
	label, fiveHour, weekly quotaCell
}

type quotaLayout struct {
	labelW   int
	fiveW    int
	barWidth int
}

func quotaLayoutFor(colW int, plain bool) quotaLayout {
	if plain {
		if colW >= 42 {
			return quotaLayout{labelW: 15, fiveW: 12, barWidth: 10}
		}
		return quotaLayout{labelW: 14, fiveW: 12, barWidth: 10}
	}
	switch {
	case colW >= 46:
		return quotaLayout{labelW: 17, fiveW: 14, barWidth: 12}
	case colW >= 42:
		return quotaLayout{labelW: 15, fiveW: 13, barWidth: 12}
	default:
		return quotaLayout{labelW: 14, fiveW: 12, barWidth: 10}
	}
}

func (l quotaLayout) formatRow(label, fiveHour, weekly string) string {
	return strings.TrimRight(fmt.Sprintf("%-*s %-*s %s", l.labelW, label, l.fiveW, fiveHour, weekly), " ")
}

func quotaFreshnessTier(observed, now time.Time) int {
	age := now.Sub(observed)
	switch {
	case observed.IsZero() || age < 10*time.Minute:
		return 0
	case age < time.Hour:
		return 1
	case age < 6*time.Hour:
		return 2
	default:
		return 3
	}
}

func quotaDots(observed, now time.Time) string {
	switch quotaFreshnessTier(observed, now) {
	case 1:
		return "•"
	case 2:
		return "••"
	case 3:
		return "•••"
	default:
		return ""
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

func quotaBar(pct float64, width int, ic iconSet) string {
	if width <= 0 {
		return ""
	}
	clamped := max(0.0, min(100.0, pct))
	filled := int(math.Round(clamped / 100.0 * float64(width)))
	filled = max(0, min(width, filled))
	var b strings.Builder
	for i := range width {
		isFilled := i < filled
		switch {
		case i == 0 && isFilled:
			b.WriteString(ic.barFullL)
		case i == 0:
			b.WriteString(ic.barEmptyL)
		case i == width-1 && isFilled:
			b.WriteString(ic.barFullR)
		case i == width-1:
			b.WriteString(ic.barEmptyR)
		case isFilled:
			b.WriteString(ic.barFullM)
		default:
			b.WriteString(ic.barEmptyM)
		}
	}
	return b.String()
}

func quotaFreshnessTone(tier int) string {
	switch tier {
	case 2:
		return "stale"
	case 3:
		return "ERROR"
	default:
		return ""
	}
}

func quotaWindowTone(value float64, reset string) string {
	if reset == "due" {
		return "stale"
	}
	if value <= 20 {
		return "warn"
	}
	return ""
}

func quotaMeterRows(r schema.Meter, now time.Time, layout quotaLayout, ic iconSet, failed bool) (quotaRow, quotaRow, bool) {
	label := meterDisplayLabel(r, now, ic)
	if r.Status == "missing" {
		return quotaRow{
			label:    quotaCell{text: label, tone: "dim"},
			fiveHour: quotaCell{text: "no snapshot", tone: "dim"},
		}, quotaRow{}, false
	}
	if r.Status == "error" && len(r.Windows) == 0 {
		tone := "ERROR"
		if failed {
			tone = "dim"
		}
		return quotaRow{
			label:    quotaCell{text: label, tone: tone},
			fiveHour: quotaCell{text: "incomplete data", tone: tone},
		}, quotaRow{}, false
	}

	textRow := quotaRow{
		label:    quotaCell{text: label, tone: quotaFreshnessTone(quotaFreshnessTier(r.Observed, now))},
		fiveHour: quotaCell{text: "—"},
		weekly:   quotaCell{text: "—"},
	}
	var barRow quotaRow
	for _, w := range r.Windows {
		reset := "—"
		if !w.Reset.IsZero() {
			reset = duration(w.Reset.Sub(now))
		}
		tone := quotaWindowTone(w.Value, reset)
		cell := quotaCell{text: fmt.Sprintf("%3.0f%% / %s", w.Value, reset), tone: tone}
		bar := quotaCell{text: quotaBar(w.Value, layout.barWidth, ic), tone: tone}
		switch w.Name {
		case "5h":
			textRow.fiveHour, barRow.fiveHour = cell, bar
		case "weekly":
			textRow.weekly, barRow.weekly = cell, bar
		}
	}
	hasBar := barRow.fiveHour.text != "" || barRow.weekly.text != ""

	override := ""
	if r.Status == "error" {
		override = "ERROR"
	}
	if failed {
		override = "dim"
	}
	if override != "" {
		textRow.label.tone = override
		textRow.fiveHour.tone = override
		textRow.weekly.tone = override
		barRow.fiveHour.tone = override
		barRow.weekly.tone = override
	}
	return textRow, barRow, hasBar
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

func meterDisplayLabel(r schema.Meter, now time.Time, ic iconSet) string {
	label := r.Label
	if r.Source != "" {
		label = "  " + label
	}
	if ic.nerd {
		if quotaFreshnessTier(r.Observed, now) > 0 {
			label += " " + ic.clock
		}
		return label
	}
	if dots := quotaDots(r.Observed, now); dots != "" {
		label += " " + dots
	}
	return label
}

func meterLine(r schema.Meter, now time.Time) (string, string) {
	if r.Usage != nil {
		return usageMeterLine(r, 0)
	}
	layout := quotaLayoutFor(0, true)
	row, _, _ := quotaMeterRows(r, now, layout, plainIcons, false)
	return layout.formatRow(row.label.text, row.fiveHour.text, row.weekly.text), row.label.tone
}

func toneStyle(tone string) lipgloss.Style {
	style := lipgloss.NewStyle()
	switch tone {
	case "head":
		return style.Bold(true).Foreground(lipgloss.Color("14"))
	case "colhead":
		return style.Bold(true).Foreground(lipgloss.Color("15"))
	case "ERROR":
		return style.Bold(true).Foreground(lipgloss.Color("9"))
	case "WAITING", "warn", "stale":
		return style.Bold(true).Foreground(lipgloss.Color("214"))
	case "dim", "IDLE", "QUIET":
		return style.Faint(true)
	case "ACTIVE":
		return style.Foreground(lipgloss.Color("6"))
	case "DONE", "RUNNING":
		return style.Bold(true).Foreground(lipgloss.Color("10"))
	}
	return style
}

func styleLine(tone, s string, width int, plain bool) string {
	s = ansi.Truncate(hooks.StripControl(s), max(1, width), "…")
	if plain {
		return s
	}
	return toneStyle(tone).Render(s)
}

func padQuotaCell(s string, width int) string {
	if pad := width - ansi.StringWidth(s); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}

func renderQuotaCell(cell quotaCell, minWidth int, sep bool) string {
	text := hooks.StripControl(cell.text)
	if minWidth > 0 {
		text = padQuotaCell(text, minWidth)
	}
	if sep {
		text += " "
	}
	if cell.tone == "" {
		return text
	}
	return toneStyle(cell.tone).Render(text)
}

func renderQuotaRow(row quotaRow, layout quotaLayout, width int, plain bool) string {
	if plain {
		raw := layout.formatRow(row.label.text, row.fiveHour.text, row.weekly.text)
		return styleLine("", raw, width, true)
	}
	var line string
	switch {
	case row.weekly.text != "":
		line = renderQuotaCell(row.label, layout.labelW, true) +
			renderQuotaCell(row.fiveHour, layout.fiveW, true) +
			renderQuotaCell(row.weekly, 0, false)
	case row.fiveHour.text != "":
		line = renderQuotaCell(row.label, layout.labelW, true) +
			renderQuotaCell(row.fiveHour, 0, false)
	default:
		line = renderQuotaCell(row.label, 0, false)
	}
	return ansi.Truncate(line, max(1, width), "…")
}

func renderHeader(width int, active tab, activityCount int, alertTone, version string, plain bool, ic iconSet) string {
	if plain {
		return styleLine("head", "AGENTDASH", width, true)
	}
	activeStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("238")).Padding(0, 1)
	inactiveStyle := lipgloss.NewStyle().Faint(true).Padding(0, 1)
	inactiveInline := lipgloss.NewStyle().Faint(true)
	sep := lipgloss.NewStyle().Faint(true).Render("|")
	names := [tabCount]string{
		"Overview",
		fmt.Sprintf("Activity (%s)", compactCount(activityCount)),
		"Usage",
	}
	if ic.nerd {
		gap := "  "
		if width < 44 {
			gap = " "
		}
		names[tabOverview] = ic.tabOverview + gap + names[tabOverview]
		names[tabActivity] = ic.tabActivity + gap + names[tabActivity]
		names[tabUsage] = ic.tabUsage + gap + names[tabUsage]
	}
	parts := make([]string, 0, tabCount)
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
			parts = append(parts, " "+inactiveInline.Render(name)+dotStyle.Render("•")+" ")
			continue
		}
		parts = append(parts, inactiveStyle.Render(name))
	}
	left := strings.Join(parts, sep)
	badge := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("14")).Padding(0, 1).Render("AGENTDASH")
	v := strings.TrimSpace(hooks.StripControl(version))
	lw := ansi.StringWidth(left)
	if v != "" {
		right := badge + " " + inactiveInline.Render(v)
		if rw := ansi.StringWidth(right); lw+rw+2 <= width {
			return left + strings.Repeat(" ", width-lw-rw) + right
		}
	}
	if bw := ansi.StringWidth(badge); lw+bw+2 <= width {
		return left + strings.Repeat(" ", width-lw-bw) + badge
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

func alertTone(states []*sessions.State) string {
	tone := ""
	for _, s := range states {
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
	states := m.states.List(m.now)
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

	ic := m.icons(plain)
	showRules := !plain && m.height >= 12
	activityCount := len(visibleActivity(m.feed, m.verbose))
	var header []string
	header = append(header, renderHeader(m.width, m.activeTab, activityCount, alertTone(states), m.version, plain, ic))
	if !plain && showRules {
		header = append(header, styleLine("dim", strings.Repeat("─", max(1, m.width)), m.width, false))
	}

	if !plain && m.activeTab == tabUsage {
		m.sessionsX, m.sessionsY = [2]int{}, [2]int{}
		m.sessionsOverflow = false
		lines := append([]string(nil), header...)
		lines = append(lines, styleLine("head", "TOKENS BY MODEL (5h)", m.width, false))
		lines = append(lines, styleLine("colhead", alignedRow("Model", fmt.Sprintf("%7s  %7s", "Tokens", "Est."), m.width), m.width, false))
		if showRules {
			lines = append(lines, styleLine("dim", strings.Repeat("─", max(1, m.width)), m.width, false))
		}
		details := usageLines(usage, m.width)
		available := max(0, m.height-len(lines)-m.footerHeight())
		m.usageScroll = min(m.usageScroll, max(0, len(details)-available))
		for _, line := range details[m.usageScroll:min(len(details), m.usageScroll+available)] {
			lines = append(lines, styleLine(line.tone, line.text, m.width, false))
		}
		return finishPane(lines, m.height, m.width, m.footerLines(states, "", ic))
	}

	if !plain && m.activeTab == tabActivity {
		m.sessionsX, m.sessionsY = [2]int{}, [2]int{}
		m.sessionsOverflow = false
		avail := max(0, m.height-len(header)-m.footerHeight())
		lines := append([]string(nil), header...)
		actLines, actHover := m.renderActivitySection(m.width, avail, 0, len(header), showRules, true, ic)
		lines = append(lines, actLines...)
		return finishPane(lines, m.height, m.width, m.footerLines(states, actHover, ic))
	}

	twoCol := !plain && m.width >= 88 && m.height >= 10
	if twoCol {
		leftW := min(max(42, m.width*44/100), 50)
		rightW := m.width - leftW - 3
		bodyH := max(0, m.height-len(header)-m.footerHeight())
		leftLines, hoverFooter := m.renderQuotaColumn(leftW, bodyH, len(header), false, usage, showRules, 0, ic)
		rightLines, sessHover := m.renderSessionsAndActivity(rightW, bodyH, leftW+3, len(header), showRules, states, codexModels, sessionTokens, ic)
		if hoverFooter == "" {
			hoverFooter = sessHover
		}
		lines := append([]string(nil), header...)
		lines = append(lines, joinColumns(leftLines, rightLines, leftW, rightW, m.width)...)
		return finishPane(lines, m.height, m.width, m.footerLines(states, hoverFooter, ic))
	}

	footerH := m.footerHeight()
	availH := max(0, m.height-len(header)-footerH)
	quotaLines, hoverFooter := m.renderQuotaColumn(m.width, availH, len(header), plain, usage, showRules, 5, ic)
	if plain {
		return strings.Join(append(header, quotaLines...), "\n")
	}
	lines := append(header, quotaLines...)
	remH := max(0, m.height-len(lines)-footerH)
	if remH >= 8 {
		lines = append(lines, "")
		remH--
	}
	sessLines, sessHover := m.renderSessionsAndActivity(m.width, remH, 0, len(lines), showRules, states, codexModels, sessionTokens, ic)
	if hoverFooter == "" {
		hoverFooter = sessHover
	}
	lines = append(lines, sessLines...)
	return finishPane(lines, m.height, m.width, m.footerLines(states, hoverFooter, ic))
}

func (m *Model) renderQuotaColumn(colW, maxH, startY int, plain bool, usage []schema.Meter, showRules bool, reserveBottom int, ic iconSet) ([]string, string) {
	var lines []string
	layout := quotaLayoutFor(colW, plain)
	hasQuotaRows := false
	showQuotaKey := false
	hoverFooter := ""
	add := func(tone, s string) {
		lines = append(lines, styleLine(tone, s, colW, plain))
	}
	add("head", "QUOTA · remaining / reset")
	if plain {
		add("head", layout.formatRow("", "5h", "Weekly"))
	} else {
		add("colhead", layout.formatRow("Provider", "5h", "Weekly"))
		if showRules {
			add("dim", strings.Repeat("─", max(1, colW)))
		}
	}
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
			textRow, barRow, hasBar := quotaMeterRows(r, m.now, layout, ic, s.failed)
			y := startY + len(lines)
			visible := plain || len(lines) < maxH
			hasQuotaRows = hasQuotaRows || visible
			tier := quotaFreshnessTier(r.Observed, m.now)
			showQuotaKey = showQuotaKey || (visible && tier > 0)
			labelWidth := ansi.StringWidth(hooks.Safe(textRow.label.text))
			if !plain && visible && m.hovering && m.pointer.Y == y && m.pointer.X >= 0 && m.pointer.X < min(labelWidth, colW) {
				hoverFooter = quotaLastSeen(r.Observed, m.now)
			}
			lines = append(lines, renderQuotaRow(textRow, layout, colW, plain))
			if hasBar {
				lines = append(lines, renderQuotaRow(barRow, layout, colW, plain))
			}
		}
	}
	// Keep the sections below quota in place when readings cross a freshness tier.
	if !ic.nerd && ((plain && showQuotaKey) || (!plain && hasQuotaRows && len(lines)+4 <= maxH)) {
		key := ""
		if showQuotaKey {
			key = "Last seen  • 10m+  •• 1h+  ••• 6h+"
		}
		add("dim", key)
	}
	// Keep a session and activity row visible on short single-column panes.
	// The usage tab remains available when the summary does not fit.
	localHead := 1
	if !plain {
		localHead = 2
		if showRules {
			localHead = 3
		}
	}
	minRoom := len(usage) + localHead + reserveBottom
	if plain || maxH >= len(lines)+minRoom {
		if plain || maxH >= len(lines)+minRoom+4 {
			add("", "")
		}
		add("head", "LOCAL TOKENS (5h)")
		if !plain {
			add("colhead", fmt.Sprintf("%-11s  %-8s %s", "Provider", "Tokens", "Est."))
			if showRules {
				add("dim", strings.Repeat("─", max(1, colW)))
			}
		}
		for _, r := range usage {
			line, tone := usageMeterLine(r, colW)
			add(tone, line)
		}
	}
	return lines, hoverFooter
}

func (m *Model) renderSessionsAndActivity(colW, availH, startX, startY int, showRules bool, states []*sessions.State, codexModels map[string]schema.SessionModel, sessionTokens map[string]map[string]schema.TokenCounts, ic iconSet) ([]string, string) {
	var lines []string
	hoverFooter := ""
	add := func(tone, s string) {
		lines = append(lines, styleLine(tone, s, colW, false))
	}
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
	showSessionColHead := len(states) > 0 && availH >= 4
	if showSessionColHead {
		sessionRows++
	}
	spaced := availH >= sessionRows+5
	sessionsStart := len(lines)
	room := max(1, (availH-5)/2)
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
	add("head", sessionHead)
	visibleStates := states
	if len(states) > 0 {
		end := min(len(states), m.sessionScroll+room)
		visibleStates = states[m.sessionScroll:end]
	}
	agentWidth := 5
	for _, s := range visibleStates {
		agentWidth = max(agentWidth, min(ansi.StringWidth(sessionAgent(s.Last)), colW/4))
	}
	if showSessionColHead {
		if ic.nerd {
			add("colhead", fmt.Sprintf("%-2s %5s  %s  %s", "St", "Age", agentColumn("Agent", agentWidth), "Session"))
		} else {
			add("colhead", fmt.Sprintf("%-7s %5s  %s  %s", "Status", "Age", agentColumn("Agent", agentWidth), "Session"))
		}
	}
	if showRules && availH >= 3 {
		add("dim", strings.Repeat("─", max(1, colW)))
	}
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
	detailIndent := min(14, colW/3)
	if ic.nerd {
		detailIndent = min(9, colW/3)
	}
	for offset, s := range visibleStates {
		i := m.sessionScroll + offset
		e := s.Last
		status := s.Status(m.now)
		rowY := startY + len(lines)
		var prefix string
		if ic.nerd {
			glyph := ic.statusGlyph(status)
			if glyph == "" {
				glyph = status
			}
			pad := max(0, 2-ansi.StringWidth(glyph))
			prefix = fmt.Sprintf("%s%s %5s  %s  ", glyph, strings.Repeat(" ", pad), duration(m.now.Sub(e.TS)), agentColumn(sessionAgent(e), agentWidth))
			if len(lines) < availH && m.hovering && m.pointer.Y == rowY && m.pointer.X >= startX && m.pointer.X < startX+min(2, colW) {
				hoverFooter = "Status: " + status
			}
		} else {
			prefix = fmt.Sprintf("%-7s %5s  %s  ", status, duration(m.now.Sub(e.TS)), agentColumn(sessionAgent(e), agentWidth))
		}
		space := max(0, colW-ansi.StringWidth(prefix))
		label := sessionLabel(m.titles[e.Agent][string(e.Session)], e, space)
		detail := models[i]
		if showModelRows {
			add(status, prefix+label)
			if detail != "" {
				add("dim", strings.Repeat(" ", detailIndent)+detail)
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
	actLines, actHover := m.renderActivitySection(colW, actAvail, startX, startY+len(lines), showRules, false, ic)
	lines = append(lines, actLines...)
	if hoverFooter == "" {
		hoverFooter = actHover
	}
	return lines, hoverFooter
}

func (m *Model) renderActivitySection(colW, availH, startX, startY int, showRules, showEmpty bool, ic iconSet) ([]string, string) {
	var lines []string
	hoverFooter := ""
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
	if len(entries) == 0 {
		if showRules {
			add("dim", strings.Repeat("─", max(1, colW)))
		}
		if len(m.hookStatus) > 0 && !m.seen && !m.readFailed {
			if m.needsHooks {
				add("WAITING", "Run agentdash setup or agentdash doctor")
			} else {
				add("dim", "Waiting for activity (unverified)")
			}
			for _, line := range m.hookStatus {
				if len(lines) < availH {
					add("dim", line)
				}
			}
		} else if showEmpty {
			add("dim", "No activity yet")
		}
		return lines, ""
	}
	if showActivityColHead {
		add("colhead", "Time      Agent  Event")
	}
	if showRules {
		add("dim", strings.Repeat("─", max(1, colW)))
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
		actGlyph, actLabel := ic.activityIcon(e)
		detail = ic.prefix(actGlyph, detail)
		prefix := e.TS.Local().Format("15:04:05") + "  " + agentColumn(e.Agent, 5) + "  "
		rowY := startY + len(lines)
		iconCol := ansi.StringWidth(prefix)
		if actLabel != "" && len(lines) < availH && m.hovering && m.pointer.Y == rowY && m.pointer.X >= startX+iconCol && m.pointer.X < startX+min(iconCol+2, colW) {
			hoverFooter = "Event: " + actLabel
		}
		add(activityTone(e, m.now), prefix+detail)
	}
	return lines, hoverFooter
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

func renderStatusBar(width int, pillTone, pillText, leftText, rightAction, helpLabel string) string {
	if width <= 0 {
		return ""
	}
	bg := lipgloss.Color("236")
	barText := lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Background(bg)
	barFaint := lipgloss.NewStyle().Faint(true).Background(bg)
	fill := func(n int) string {
		if n <= 0 {
			return ""
		}
		return barText.Render(strings.Repeat(" ", n))
	}
	helpPill := lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Background(lipgloss.Color("238")).Padding(0, 1).Render(helpLabel)
	right := helpPill
	if rightAction != "" {
		candidate := barText.Render(" "+rightAction+" ") + barFaint.Render("|") + barText.Render(" ") + helpPill
		if ansi.StringWidth(candidate)+10 <= width {
			right = candidate
		}
	}
	rw := ansi.StringWidth(right)
	if rw >= width {
		return ansi.Truncate(right, width, "…")
	}
	var left string
	if pillText != "" {
		pillStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("214")).Padding(0, 1)
		if pillTone == "ERROR" {
			pillStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("9")).Padding(0, 1)
		}
		pill := pillStyle.Render(pillText)
		pw := ansi.StringWidth(pill)
		avail := max(0, width-rw-pw-2)
		if avail > 0 && leftText != "" {
			detail := ansi.Truncate(hooks.Safe(leftText), avail, "…")
			left = pill + barText.Render(" "+detail)
		} else {
			left = ansi.Truncate(pill, max(1, width-rw), "…")
		}
	} else {
		avail := max(0, width-rw-2)
		if avail > 0 && leftText != "" {
			trimmed := ansi.Truncate(hooks.Safe(leftText), avail, "…")
			left = barText.Render(" " + trimmed)
		}
	}
	pad := width - ansi.StringWidth(left) - rw
	return left + fill(pad) + right
}

func topAlert(states []*sessions.State) (*sessions.State, string, int) {
	var top *sessions.State
	topTone := ""
	count := 0
	for _, s := range states {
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
	return top, topTone, count
}

func (m *Model) statusAlert(states []*sessions.State) (string, string, string) {
	if top, topTone, count := topAlert(states); top != nil {
		e := top.Last
		parts := []string{sessionAgent(e)}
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
		return topTone, msg, "d ack"
	}
	for _, s := range m.sources {
		if s.failed {
			return "ERROR", s.name + " poll failed", "r retry"
		}
	}
	if m.readFailed {
		return "ERROR", "Spool read failed", ""
	}
	return "", "", ""
}

func (m *Model) footerHeight() int {
	if m.showHelp && m.height >= 5 {
		return 5
	}
	return 1
}

func (m *Model) sessionPulse(states []*sessions.State, ic iconSet) string {
	if len(states) == 0 {
		if m.demo {
			return ""
		}
		return "no sessions"
	}
	running, done := 0, 0
	for _, s := range states {
		switch s.Status(m.now) {
		case "RUNNING", "ACTIVE":
			running++
		case "DONE":
			done++
		}
	}
	if running > 0 {
		return ic.prefix(ic.statusGlyph("RUNNING"), fmt.Sprintf("%d running", running))
	}
	if done > 0 {
		return ic.prefix(ic.done, fmt.Sprintf("%d done", done))
	}
	return ic.prefix(ic.clock, fmt.Sprintf("%d idle", len(states)))
}

func (m *Model) syncStatus(ic iconSet) string {
	if m.demo {
		return "demo"
	}
	for _, s := range m.sources {
		if s.busy {
			return ic.prefix(ic.sync, "refreshing…")
		}
	}
	if !m.lastSync.IsZero() {
		d := duration(max(0, m.now.Sub(m.lastSync)))
		if ic.nerd {
			return ic.prefix(ic.sync, d)
		}
		return "synced " + d + " ago"
	}
	return ""
}

func (m *Model) activeScrollOffset() int {
	switch m.activeTab {
	case tabUsage:
		return m.usageScroll
	case tabActivity:
		return m.activityScroll
	default:
		if m.focusSessions && m.sessionScroll > 0 {
			return m.sessionScroll
		}
		if m.activityScroll > 0 {
			return m.activityScroll
		}
		return m.sessionScroll
	}
}

func (m *Model) footerLines(states []*sessions.State, hover string, ic iconSet) []styledLine {
	var out []styledLine
	if m.showHelp && m.height >= 5 {
		out = append(out, styledLine{tone: "dim", text: strings.Repeat("─", max(1, m.width))})
		if m.width >= 60 {
			out = append(out,
				styledLine{tone: "dim", text: "Nav     h/l ←→ tabs · 1-3 jump · u usage · ? help"},
				styledLine{tone: "dim", text: "Scroll  ↑↓/jk scroll · Tab focus · Esc top/close"},
				styledLine{tone: "dim", text: "Action  v verbose · b bell · c clear · d ack · r refresh · q quit"},
			)
		} else {
			out = append(out,
				styledLine{tone: "dim", text: "h/l ←→ tabs · 1-3 jump · u usage"},
				styledLine{tone: "dim", text: "↑↓/jk scroll · Tab focus · Esc top"},
				styledLine{tone: "dim", text: "v all · b bell · c clear · d ack · r refresh · q quit"},
			)
		}
	}
	if hover != "" && !m.showHelp {
		return append(out, styledLine{"raw", renderStatusBar(m.width, "", "", hover, "", "? help")})
	}
	if !m.showHelp {
		if tone, detail, action := m.statusAlert(states); tone != "" {
			pillText := ic.prefix(ic.statusGlyph(tone), tone)
			return append(out, styledLine{"raw", renderStatusBar(m.width, tone, pillText, detail, action, "? help")})
		}
	}
	var parts []string
	if pulse := m.sessionPulse(states, ic); pulse != "" {
		parts = append(parts, pulse)
	}
	if sync := m.syncStatus(ic); sync != "" {
		parts = append(parts, sync)
	}
	if m.verbose {
		if ic.nerd {
			parts = append(parts, ic.verbose)
		} else {
			parts = append(parts, "verbose")
		}
	}
	if m.bell {
		if ic.nerd {
			parts = append(parts, ic.bell)
		} else {
			parts = append(parts, "bell")
		}
	}
	if m.activeTab == tabOverview && m.focusSessions {
		parts = append(parts, "sessions ↑↓")
	}
	action := ""
	if scrolled := m.activeScrollOffset(); scrolled > 0 {
		parts = append(parts, fmt.Sprintf("scrolled ↑%d", scrolled))
		action = "Esc live"
	}
	helpLabel := "? help"
	if m.showHelp {
		helpLabel = "? close"
		action = ""
	}
	return append(out, styledLine{"raw", renderStatusBar(m.width, "", "", strings.Join(parts, " | "), action, helpLabel)})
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
		if f.tone == "raw" {
			lines = append(lines, f.text)
			continue
		}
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
	return statusBar(min(max(width, 1), 76), left, right)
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
