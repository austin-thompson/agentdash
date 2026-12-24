package hooks

import (
	"agentdash/internal/schema"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"strings"
	"time"
)

var unsafe = regexp.MustCompile("[[:cntrl:]\\p{Cf}\\p{Zl}\\p{Zp}\\x{0080}-\\x{009f}]")

func Safe(s string) string {
	r := []rune(unsafe.ReplaceAllString(s, ""))
	if len(r) > 80 {
		r = r[:80]
	}
	return string(r)
}

func Normalize(data []byte, agent, event, node string) (schema.Event, error) {
	var p struct {
		Session                                      string `json:"session_id"`
		ConversationID, CWD, Model, ModelName, Error string
		Tool                                         string `json:"tool_name"`
		ID                                           string `json:"tool_use_id"`
		ToolCall                                     struct{ ID, Name string }
		ToolResponse                                 json.RawMessage `json:"tool_response"`
	}
	var e schema.Event
	if err := json.Unmarshal(data, &p); err != nil {
		return e, err
	}
	if agent == "agy" {
		p.Session = p.ConversationID
		p.Tool = p.ToolCall.Name
		p.ID = p.ToolCall.ID
		p.Model = p.ModelName
	}
	if Safe(p.Session) == "" || agent == "" || event == "" {
		return e, errors.New("missing hook identity")
	}
	e = schema.Event{TS: time.Now().UTC(), Agent: Safe(agent), Node: Safe(node), Session: schema.SessionID(Safe(p.Session)), Event: Safe(event), CWD: Safe(path.Base(strings.ReplaceAll(p.CWD, "\\", "/"))), Tool: Safe(p.Tool), ID: Safe(p.ID), Model: Safe(p.Model)}
	var response struct{ Success *bool }
	_ = json.Unmarshal(p.ToolResponse, &response)
	if p.Error != "" || (response.Success != nil && !*response.Success) || event == "PostToolUseFailure" {
		e.Event = "Error"
	}
	switch e.Event {
	case "PreToolUse", "PostToolUse":
		switch strings.ToLower(e.Tool) {
		case "bash", "shell", "exec_command", "shell_command", "run_command":
			e.Detail = "Shell command"
		case "edit", "write", "apply_patch", "write_file", "edit_file", "multiedit":
			e.Detail = "Edit"
		default:
			e.Detail = e.Tool
		}
		if event == "PostToolUse" {
			e.Detail += " done"
		}
	case "PermissionRequest", "Notification":
		e.Detail = "WAITING"
	case "Error":
		e.Detail = "ERROR"
	case "UserPromptSubmit":
		e.Detail = "Prompt submitted"
	case "Stop":
		e.Detail = "Turn complete"
	default:
		e.Detail = e.Event
	}
	return e, nil
}

func Visible(e schema.Event) bool {
	switch e.Event {
	case "UserPromptSubmit", "Stop", "Error", "Notification", "PermissionRequest":
		return true
	case "PreToolUse":
		return e.Detail == "Shell command" || e.Detail == "Edit"
	}
	return false
}
