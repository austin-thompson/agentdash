package sessions

import (
	"agentdash/internal/schema"
	"sort"
	"time"
)

type Key struct{ Agent, Node, Session string }
type State struct {
	Last    schema.Event
	Tools   map[string]int
	Model   string
	waiting map[string]struct{}
	failed  bool
}
type Table map[Key]*State

func (s *State) Alert() string {
	if len(s.waiting) > 0 {
		return "WAITING"
	}
	if s.failed {
		return "ERROR"
	}
	return ""
}

func (s *State) Acknowledge() {
	clear(s.waiting)
	s.failed = false
}

func (t Table) Apply(e schema.Event) bool {
	k := Key{e.Agent, e.Node, string(e.Session)}
	s := t[k]
	if s == nil {
		s = &State{Tools: map[string]int{}, waiting: map[string]struct{}{}}
		t[k] = s
	}
	wasWaiting, wasFailed := len(s.waiting) > 0, s.failed
	s.Last = e
	if e.Model != "" {
		s.Model = e.Model
	}
	id := e.ID
	if id == "" {
		id = e.Tool
	}
	switch e.Event {
	case "Notification", "PermissionRequest":
		s.waiting[id] = struct{}{}
	case "PreToolUse":
		delete(s.waiting, id)
		s.failed = false
		if e.ID != "" {
			s.Tools[id] = 1
		} else {
			s.Tools[id]++
		}
	case "PostToolUse", "Error":
		delete(s.waiting, id)
		if s.Tools[id] <= 1 {
			delete(s.Tools, id)
		} else {
			s.Tools[id]--
		}
		s.failed = e.Event == "Error"
	case "Stop", "UserPromptSubmit":
		clear(s.Tools)
		s.Acknowledge()
	case "PreInvocation":
		s.failed = false
	}
	return (!wasWaiting && len(s.waiting) > 0) || (!wasFailed && s.failed)
}
func (s *State) Status(now time.Time) string {
	age := now.Sub(s.Last.TS)
	if alert := s.Alert(); alert != "" {
		return alert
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
		if age < 30*time.Second {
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
		aAlert, bAlert := a.Alert(), b.Alert()
		if (aAlert == "") != (bAlert == "") {
			return aAlert != ""
		}
		return a.Last.TS.After(b.Last.TS)
	})
	return out
}
