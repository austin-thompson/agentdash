package schema

import "time"

type SessionID string

type Event struct {
	TS      time.Time `json:"ts"`
	Agent   string    `json:"agent"`
	Session SessionID `json:"session_id"`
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
	Source   string
	Label    string
	Windows  []Window
	Observed time.Time
	Status   string
	Mode     string
	Usage    *UsageSummary
}

type SessionModel struct {
	Model, Effort string
}

type TokenCounts struct {
	Total, Input, Output, Cached, Reasoning int64
}

func (c TokenCounts) Add(other TokenCounts) TokenCounts {
	return TokenCounts{
		Total: c.Total + other.Total, Input: c.Input + other.Input,
		Output: c.Output + other.Output, Cached: c.Cached + other.Cached,
		Reasoning: c.Reasoning + other.Reasoning,
	}
}

type UsageSummary struct {
	Agent         string
	Models        map[string]TokenCounts
	Sessions      map[string]SessionModel
	SessionTokens map[string]TokenCounts
}
