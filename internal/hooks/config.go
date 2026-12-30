package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Provider struct {
	ID, Name, Path, Group string
	Events                []string
}

func Providers(codexHome, userHome string) []Provider {
	return []Provider{
		{"codex", "Codex", filepath.Join(codexHome, "hooks.json"), "hooks", []string{"PreToolUse", "PostToolUse", "Stop", "UserPromptSubmit", "PermissionRequest"}},
		{"agy", "Antigravity", filepath.Join(userHome, ".gemini", "config", "hooks.json"), "agentdash", []string{"PreToolUse", "PostToolUse", "Stop", "PreInvocation"}},
	}
}

type object = map[string]any

func read(path string) (object, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var root object
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !json.Valid(raw) || d.Decode(&root) != nil || root == nil {
		return nil, nil, errors.New("invalid hook configuration")
	}
	return root, raw, nil
}

func (p Provider) nested(event string) bool {
	return p.ID == "codex" || event == "PreToolUse" || event == "PostToolUse"
}

func (p Provider) commands(entry any, event string) ([]any, bool) {
	obj, ok := entry.(object)
	if !ok {
		return nil, false
	}
	if !p.nested(event) {
		return []any{obj}, true
	}
	list, ok := obj["hooks"].([]any)
	return list, ok
}

func (p Provider) args(event string) string {
	return " emit --agent " + p.ID + " --event " + event
}

func (p Provider) matches(item any, event string) bool {
	obj, _ := item.(object)
	cmd, _ := obj["command"].(string)
	exe, tail, ok := strings.Cut(cmd, p.args(event))
	if !ok || obj["type"] != "command" || (tail != "" && !strings.HasPrefix(tail, " --node ")) {
		return false
	}
	name := filepath.Base(strings.Trim(exe, "\""))
	return name == "agentdash" || name == "agentdash.exe"
}

const Configured = "Configured"

func (p Provider) Status() string {
	root, _, err := read(p.Path)
	if os.IsNotExist(err) {
		return "Missing hooks"
	}
	if err != nil {
		return "Check config"
	}
	found := 0
	groups := []any{root[p.Group]}
	if p.ID == "agy" {
		groups = nil
		for _, g := range root {
			groups = append(groups, g)
		}
	}
	for _, event := range p.Events {
		matched := false
		for _, g := range groups {
			if g == nil {
				continue
			}
			group, ok := g.(object)
			if !ok {
				return "Check config"
			}
			value, exists := group[event]
			if !exists {
				continue
			}
			entries, ok := value.([]any)
			if !ok {
				return "Check config"
			}
			for _, entry := range entries {
				items, ok := p.commands(entry, event)
				if !ok {
					return "Check config"
				}
				for _, item := range items {
					if p.matches(item, event) {
						matched = true
					}
				}
			}
		}
		if matched {
			found++
		}
	}
	if found == 0 {
		return "Missing hooks"
	}
	if found < len(p.Events) {
		return "Incomplete hooks"
	}
	return Configured
}
