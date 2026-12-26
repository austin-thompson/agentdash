package adapters

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const supportedWorkspaceSchema = 1

// WorkspaceTaskView is a read-only projection of a workspace schema 1 task handoff.
// AgentDash displays task status and blockers and hands interaction off to Switchboard.
type WorkspaceTaskView struct {
	Supported         bool
	UnsupportedReason string
	TaskID            string
	Repository        string
	Stage             string
	Group             string
	Blocked           bool
	BlockerReason     string
	PendingApproval   string
	NextDecision      string
	HandoffTarget     string
}

type workspaceEnvelope struct {
	Schema *int            `json:"schema"`
	OK     *bool           `json:"ok"`
	Code   *int            `json:"code"`
	Data   json.RawMessage `json:"data"`
	Error  *string         `json:"error"`
}

type workspaceHandoffData struct {
	ID              string   `json:"id"`
	Stage           string   `json:"stage"`
	Group           string   `json:"group"`
	Next            string   `json:"next"`
	Repository      string   `json:"repository"`
	PendingApproval string   `json:"pending_approval"`
	Warnings        []string `json:"warnings"`
}

// ParseWorkspaceHandoffJSON decodes a `ws --json handoff ID` payload read-only.
// Unknown schema versions fail closed with Supported=false without erroring into a write.
func ParseWorkspaceHandoffJSON(raw []byte) (WorkspaceTaskView, error) {
	var env workspaceEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return WorkspaceTaskView{}, fmt.Errorf("invalid workspace JSON: %w", err)
	}
	if env.Schema == nil || *env.Schema != supportedWorkspaceSchema {
		return WorkspaceTaskView{
			Supported:         false,
			UnsupportedReason: "unsupported workspace schema version",
			HandoffTarget:     "switchboard",
		}, nil
	}
	if env.OK == nil || env.Code == nil {
		return WorkspaceTaskView{}, errors.New("workspace envelope missing ok or code")
	}
	var data workspaceHandoffData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return WorkspaceTaskView{}, fmt.Errorf("invalid workspace handoff payload: %w", err)
	}
	if strings.TrimSpace(data.ID) == "" || strings.TrimSpace(data.Stage) == "" {
		return WorkspaceTaskView{}, errors.New("workspace handoff missing required task id or stage")
	}

	reasons := make([]string, 0, len(data.Warnings)+2)
	if strings.TrimSpace(data.PendingApproval) != "" {
		reasons = append(reasons, data.PendingApproval)
	}
	for _, w := range data.Warnings {
		if trimmed := strings.TrimSpace(w); trimmed != "" {
			reasons = append(reasons, trimmed)
		}
	}
	if data.Stage == "blocked" && len(reasons) == 0 {
		reasons = append(reasons, "task checkpoint is blocked")
	}

	repo := data.Repository
	if strings.TrimSpace(repo) == "" {
		repo = "."
	}

	return WorkspaceTaskView{
		Supported:       true,
		TaskID:          data.ID,
		Repository:      repo,
		Stage:           data.Stage,
		Group:           data.Group,
		Blocked:         len(reasons) > 0,
		BlockerReason:   strings.Join(reasons, "; "),
		PendingApproval: data.PendingApproval,
		NextDecision:    data.Next,
		HandoffTarget:   "switchboard",
	}, nil
}

// FormatTaskSummary renders a compact read-only status line for narrow terminal panes.
func FormatTaskSummary(v WorkspaceTaskView) string {
	if !v.Supported {
		return fmt.Sprintf("WORKSPACE UNSUPPORTED (%s) -> open %s", v.UnsupportedReason, v.HandoffTarget)
	}
	state := v.Group
	if state == "" {
		state = v.Stage
	}
	if v.Blocked {
		return fmt.Sprintf("%s [%s] BLOCKED (%s): %s -> act in %s", v.TaskID, v.Repository, state, v.BlockerReason, v.HandoffTarget)
	}
	return fmt.Sprintf("%s [%s] %s: %s -> %s", v.TaskID, v.Repository, state, v.NextDecision, v.HandoffTarget)
}
