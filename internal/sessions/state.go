package sessions

import (
	"agentdash/internal/schema"
	"sort"
	"time"
)

type Key struct{ Agent, Node, Session string }
type State struct {
	Last  schema.Event
	Tools map[string]int
	Alert string
}
type Table map[Key]*State

func (t Table) Apply(e schema.Event) bool {
	k := Key{e.Agent, e.Node, e.Session}
	s := t[k]
	if s == nil {
		s = &State{Tools: map[string]int{}}
		t[k] = s
	}
	old := s.Alert
	s.Last = e
	id := e.ID
	if id == "" {
		id = e.Tool
	}
	switch e.Event {
	case "Notification", "PermissionRequest":
		s.Alert = "WAITING"
	case "PreToolUse":
		s.Alert = ""
		if e.ID != "" {
			s.Tools[id] = 1
		} else {
			s.Tools[id]++
		}
	case "PostToolUse", "Error":
		if s.Tools[id] <= 1 {
			delete(s.Tools, id)
		} else {
			s.Tools[id]--
		}
		s.Alert = ""
		if e.Event == "Error" {
			s.Alert = "ERROR"
		}
	case "Stop", "UserPromptSubmit":
		clear(s.Tools)
		s.Alert = ""
	case "PreInvocation":
		s.Alert = ""
	}
	return s.Alert != "" && s.Alert != old
}
func (s *State) Status(now time.Time) string {
	age := now.Sub(s.Last.TS)
	if s.Alert != "" {
		return s.Alert
	}
	if len(s.Tools) > 0 {
		if age >= 15*time.Minute {
			return ""
		}
		if age >= 5*time.Minute {
			return "QUIET"
		}
		return "RUNNING"
	}
	if age >= 10*time.Minute {
		return ""
	}
	if age >= 90*time.Second {
		return "IDLE"
	}
	if s.Last.Event == "Stop" {
		if age < 5*time.Second {
			return "DONE"
		}
		return "IDLE"
	}
	return "ACTIVE"
}
func (t Table) List(now time.Time) []*State {
	var out []*State
	for k, s := range t {
		if s.Status(now) == "" {
			delete(t, k)
		} else {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Alert == "") != (b.Alert == "") {
			return a.Alert != ""
		}
		return a.Last.TS.After(b.Last.TS)
	})
	return out
}
