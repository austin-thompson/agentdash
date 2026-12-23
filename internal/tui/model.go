package tui

import (
	"agentdash/internal/adapters"
	"agentdash/internal/schema"
	"agentdash/internal/sessions"
	"agentdash/internal/spool"
	tea "charm.land/bubbletea/v2"
	"context"
	"time"
)

type source struct {
	name         string
	api          adapters.Source
	rows         []schema.Meter
	failed, busy bool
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
}

func New(path, dir string, verbose, bell bool) *Model {
	return &Model{sources: []source{{name: "agy", api: adapters.Agy{}}, {name: "Codex", api: &adapters.Codex{Dir: dir}}}, reader: &spool.Reader{Path: path}, states: sessions.Table{}, now: time.Now(), width: 44, height: 24, verbose: verbose, bell: bell}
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
func (m *Model) Start() error { return m.reader.Start() }
func (m *Model) Init() tea.Cmd {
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
	case tea.KeyPressMsg:
		switch v.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "v":
			m.verbose = !m.verbose
		case "b":
			m.bell = !m.bell
		case "r":
			for i := range m.sources {
				m.sources[i].next = time.Time{}
			}
		case "d":
			for _, s := range m.states.List(m.now) {
				if s.Alert != "" {
					s.Alert = ""
					break
				}
			}
		}
	case result:
		m.accept(v)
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
	return v
}
