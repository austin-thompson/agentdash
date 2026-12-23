package schema

import "time"

type Event struct {
	TS      time.Time `json:"ts"`
	Agent   string    `json:"agent"`
	Session string    `json:"session_id"`
	Node    string    `json:"node,omitempty"`
	CWD     string    `json:"cwd"`
	Event   string    `json:"event"`
	Detail  string    `json:"detail"`
	Model   string    `json:"model,omitempty"`
	Tool    string    `json:"tool_name,omitempty"`
	ID      string    `json:"tool_use_id,omitempty"`
}

type Window struct {
	Name  string
	Value float64
	Unit  string
	Reset time.Time
}
type Meter struct {
	Label    string
	Windows  []Window
	Observed time.Time
	Status   string
	Mode     string
}
