package tui

import (
	"agentdash/internal/adapters"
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
type Model struct {
	sources                         []source
	reader                          *spool.Reader
	states                          sessions.Table
	feed                            []schema.Event
	now                             time.Time
	verbose, bell, readFailed, seen bool
	width, height                   int
	codexHome, userHome             string
	titles                          adapters.Titles
	titlesBusy                      bool
	nextTitles                      time.Time
	showUsage                       bool
	usageScroll                     int
	pointer                         tea.Mouse
	hovering                        bool
	demo, demoFresh                 bool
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
func (m *Model) Start() error {
	if m.demo {
		return nil
	}
	return m.reader.Start()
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
	case tea.BlurMsg:
		m.hovering = false
	case tea.KeyPressMsg:
		switch v.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "v":
			m.verbose = !m.verbose
		case "u":
			m.showUsage = !m.showUsage
			m.usageScroll = 0
			m.hovering = false
		case "esc":
			m.hovering = false
		case "up":
			if m.showUsage {
				m.usageScroll = max(0, m.usageScroll-1)
			}
		case "down":
			if m.showUsage {
				m.usageScroll++
			}
		case "b":
			m.bell = !m.bell
		case "r":
			if m.demo {
				m.demoFresh = !m.demoFresh
				m.setDemoQuota()
				break
			}
			m.nextTitles = time.Time{}
			for i := range m.sources {
				m.sources[i].next = time.Time{}
			}
		case "d":
			for _, s := range m.states.List(m.now) {
				if s.Alert() != "" {
					s.Acknowledge()
					break
				}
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
		ring := false
		for _, e := range v.events {
			m.seen = true
			if m.states.Apply(e) {
				ring = true
			}
			m.feed = append(m.feed, e)
		}
		if len(m.feed) > 300 {
			m.feed = append([]schema.Event(nil), m.feed[len(m.feed)-300:]...)
		}
		if ring && m.bell {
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
	if !m.showUsage {
		v.MouseMode = tea.MouseModeAllMotion
	}
	return v
}
