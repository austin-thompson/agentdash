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

func StripControl(s string) string {
	return unsafe.ReplaceAllString(s, "")
}

func Safe(s string) string {
	r := []rune(StripControl(s))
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
		e.Detail = toolDetail(e.Tool)
		if event == "PostToolUse" {
			e.Detail += " done"
		}
	case "PermissionRequest", "Notification":
		e.Detail = "WAITING"
		if label := toolShortLabel(e.Tool); label != "" {
			e.Detail += " (" + label + ")"
		}
	case "Error":
		e.Detail = "ERROR"
		if label := toolShortLabel(e.Tool); label != "" {
			e.Detail += " (" + label + ")"
		}
	case "UserPromptSubmit":
		e.Detail = "Prompt submitted"
	case "Stop":
		e.Detail = "Turn complete"
	default:
		e.Detail = e.Event
	}
	return e, nil
}

func toolDetail(tool string) string {
	switch strings.ToLower(tool) {
	case "bash", "shell", "exec_command", "shell_command", "run_command":
		return "Shell command"
	case "edit", "write", "apply_patch", "write_file", "edit_file", "multiedit":
		return "Edit"
	default:
		return tool
	}
}

func toolShortLabel(tool string) string {
	label := toolDetail(tool)
	if label == "Shell command" {
		return "Shell"
	}
	return label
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
