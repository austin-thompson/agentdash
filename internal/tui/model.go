package tui

import (
	"agentdash/internal/adapters"
	"agentdash/internal/hooks"
	"agentdash/internal/schema"
	"agentdash/internal/sessions"
	"agentdash/internal/spool"
	tea "charm.land/bubbletea/v2"
	"context"
	"os"
	"path/filepath"
	"time"
)

type source struct {
	name         string
	api          adapters.Source
	rows         []schema.Meter
	failed, busy bool
	usageOnly    bool
	next         time.Time
}
type tab int

const (
	tabOverview tab = iota
	tabActivity
	tabUsage
)

const tabCount = 3

type Model struct {
	hookStatus                      []string
	needsHooks                      bool
	sources                         []source
	reader                          *spool.Reader
	states                          sessions.Table
	feed                            []schema.Event
	now                             time.Time
	lastSync                        time.Time
	verbose, bell, readFailed, seen bool
	width, height                   int
	codexHome, userHome             string
	titles                          adapters.Titles
	titlesBusy                      bool
	nextTitles                      time.Time
	activeTab                       tab
	showHelp                        bool
	usageScroll                     int
	sessionScroll, activityScroll   int
	focusSessions                   bool
	sessionsX, sessionsY            [2]int
	sessionsOverflow                bool
	pointer                         tea.Mouse
	hovering                        bool
	demo, demoFresh                 bool
	version                         string
	plainIcons                      bool
}

func (m *Model) SetVersion(v string) {
	m.version = v
}

func (m *Model) SetPlainIcons(v bool) {
	m.plainIcons = v
}

func (m *Model) icons(plain bool) iconSet {
	if plain || m.plainIcons {
		return plainIcons
	}
	return nerdIcons
}

func New(path, dir string, verbose, bell bool) *Model {
	userHome, _ := os.UserHomeDir()
	agyBrain := ""
	if userHome != "" {
		agyBrain = filepath.Join(userHome, ".gemini", "antigravity-cli", "brain")
	}
	return &Model{
		sources: []source{
			{name: "agy", api: adapters.Agy{}},
			{name: "Codex", api: &adapters.Codex{Dir: dir}},
			{name: "Antigravity", api: &adapters.AgyUsage{Dir: agyBrain}, usageOnly: true},
		},
		reader: &spool.Reader{Path: path}, states: sessions.Table{}, now: time.Now(),
		width: 44, height: 24, verbose: verbose, bell: bell,
		codexHome: filepath.Dir(dir), userHome: userHome,
	}
}

type result struct {
	i    int
	rows []schema.Meter
	err  error
}

func (m *Model) poll(i int) tea.Cmd {
	s := &m.sources[i]
	s.busy = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rows, err := s.api.Poll(ctx)
		return result{i, rows, err}
	}
}
func (m *Model) accept(r result) {
	s := &m.sources[r.i]
	s.failed = r.err != nil
	s.busy = false
	s.next = m.now.Add(50 * time.Second)
	if !s.failed {
		s.rows = r.rows
		m.lastSync = m.now
	}
}
func (m *Model) Once() (string, bool) {
	if m.demo {
		return m.render(true), true
	}
	ch := make(chan result, len(m.sources))
	for i := range m.sources {
		cmd := m.poll(i)
		go func() { ch <- cmd().(result) }()
	}
	ok := true
	for range m.sources {
		r := <-ch
		m.accept(r)
		if r.err != nil {
			ok = false
		}
		for _, row := range r.rows {
			if row.Status == "error" {
				ok = false
			}
		}
	}
	m.now = time.Now()
	return m.render(true), ok
}

type batch struct {
	events []schema.Event
	err    error
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg { events, err := m.reader.Read(); return batch{events, err} })
}

func (m *Model) pollTitles() tea.Cmd {
	ids := make(map[string][]string)
	for key := range m.states {
		ids[key.Agent] = append(ids[key.Agent], key.Session)
	}
	if len(ids["codex"]) == 0 && len(ids["agy"]) == 0 {
		return nil
	}
	m.titlesBusy = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return adapters.SessionTitles(ctx, m.codexHome, m.userHome, ids)
	}
}
func (m *Model) ingest(events []schema.Event) bool {
	ring := false
	for _, e := range events {
		m.seen = true
		if m.states.Apply(e) {
			ring = true
		}
		m.feed = append(m.feed, e)
	}
	if len(m.feed) > 300 {
		m.feed = append([]schema.Event(nil), m.feed[len(m.feed)-300:]...)
	}
	return ring
}

func (m *Model) scrollBy(delta int, sessionsTarget bool) {
	switch m.activeTab {
	case tabUsage:
		m.usageScroll = max(0, m.usageScroll+delta)
	case tabActivity:
		m.activityScroll = max(0, m.activityScroll+delta)
	default:
		if sessionsTarget && m.sessionsOverflow {
			m.sessionScroll = max(0, m.sessionScroll+delta)
		} else {
			m.activityScroll = max(0, m.activityScroll+delta)
		}
	}
}

func (m *Model) switchTab(next tab) {
	if next == m.activeTab {
		return
	}
	m.activeTab = next
	m.showHelp = false
	m.hovering = false
	if next == tabUsage {
		m.usageScroll = 0
	}
}

func (m *Model) checkHooks() {
	m.hookStatus = nil
	m.needsHooks = false
	for _, p := range hooks.Providers(m.codexHome, m.userHome) {
		status := p.Status()
		m.needsHooks = m.needsHooks || status != hooks.Configured
		m.hookStatus = append(m.hookStatus, p.Name+"  "+status)
	}
}

func (m *Model) Start() error {
	if m.demo {
		return nil
	}
	m.checkHooks()
	events, err := m.reader.StartRecent(15*time.Minute, m.now)
	if err != nil {
		return err
	}
	m.ingest(events)
	return nil
}
func (m *Model) Init() tea.Cmd {
	if m.demo {
		return nil
	}
	cmds := []tea.Cmd{m.tick()}
	for i := range m.sources {
		cmds = append(cmds, m.poll(i))
	}
	return tea.Batch(cmds...)
}
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	m.now = time.Now()
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
		m.hovering = false
	case tea.MouseMotionMsg:
		m.pointer = tea.Mouse(v)
		m.hovering = true
	case tea.MouseWheelMsg:
		m.pointer = tea.Mouse(v)
		inSessions := v.Y >= m.sessionsY[0] && v.Y < m.sessionsY[1] &&
			(m.sessionsX[1] == 0 || (v.X >= m.sessionsX[0] && v.X < m.sessionsX[1]))
		switch v.Button {
		case tea.MouseWheelUp:
			m.scrollBy(-1, inSessions)
		case tea.MouseWheelDown:
			m.scrollBy(1, inSessions)
		}
	case tea.BlurMsg:
		m.hovering = false
	case tea.KeyPressMsg:
		switch v.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "left", "h":
			m.switchTab((m.activeTab + tabCount - 1) % tabCount)
		case "right", "l":
			m.switchTab((m.activeTab + 1) % tabCount)
		case "1":
			m.switchTab(tabOverview)
		case "2":
			m.switchTab(tabActivity)
		case "3":
			m.switchTab(tabUsage)
		case "v":
			m.verbose = !m.verbose
			m.activityScroll = 0
		case "u":
			if m.activeTab == tabUsage {
				m.switchTab(tabOverview)
			} else {
				m.switchTab(tabUsage)
			}
		case "?":
			m.showHelp = !m.showHelp
			m.hovering = false
		case "esc":
			if m.showHelp {
				m.showHelp = false
				break
			}
			m.hovering = false
			m.sessionScroll = 0
			m.activityScroll = 0
			m.usageScroll = 0
		case "tab":
			if m.activeTab == tabOverview && m.sessionsOverflow {
				m.focusSessions = !m.focusSessions
			}
		case "up", "k":
			m.scrollBy(-1, m.focusSessions)
		case "down", "j":
			m.scrollBy(1, m.focusSessions)
		case "b":
			m.bell = !m.bell
		case "c":
			m.feed = nil
			m.activityScroll = 0
		case "r":
			if m.demo {
				m.demoFresh = !m.demoFresh
				m.setDemoQuota()
				break
			}
			m.nextTitles = time.Time{}
			m.checkHooks()
			for i := range m.sources {
				m.sources[i].next = time.Time{}
			}
		case "d":
			if top, _, _ := topAlert(m.states.List(m.now)); top != nil {
				top.Acknowledge()
			}
		}
	case result:
		m.accept(v)
	case adapters.Titles:
		m.titles = v
		m.titlesBusy = false
		m.nextTitles = m.now.Add(10 * time.Second)
	case batch:
		m.readFailed = v.err != nil
		if m.ingest(v.events) && m.bell {
			cmds = append(cmds, tea.Raw("\a"))
		}
		cmds = append(cmds, m.tick())
	}
	if m.demo {
		return m, nil
	}
	if !m.titlesBusy && !m.now.Before(m.nextTitles) {
		cmds = append(cmds, m.pollTitles())
	}
	for i, s := range m.sources {
		if !s.busy && !m.now.Before(s.next) {
			cmds = append(cmds, m.poll(i))
		}
	}
	return m, tea.Batch(cmds...)
}
func (m *Model) View() tea.View {
	v := tea.NewView(m.render(false))
	v.AltScreen = true
	v.ReportFocus = true
	v.MouseMode = tea.MouseModeAllMotion
	return v
}
