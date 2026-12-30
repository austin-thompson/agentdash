package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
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
	if !utf8.Valid(raw) || !json.Valid(raw) || !uniqueKeys(json.NewDecoder(bytes.NewReader(raw))) || d.Decode(&root) != nil || root == nil {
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
	if !ok || obj["type"] != "command" || (tail != "" && tail != " --managed" && !strings.HasPrefix(tail, " --node ")) {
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
	found, err := p.inspect(root)
	if err != nil {
		return "Check config"
	}
	if len(found) == 0 {
		return "Missing hooks"
	}
	if len(found) < len(p.Events) {
		return "Incomplete hooks"
	}
	return Configured
}

func (p Provider) inspect(root object) (map[string]bool, error) {
	found := map[string]bool{}
	invalid := errors.New("invalid hook group or handler")

	var groups []any
	if group, exists := root[p.Group]; exists {
		groups = append(groups, group)
	}
	if p.ID == "agy" {
		groups = nil
		for _, g := range root {
			groups = append(groups, g)
		}
	}
	for _, event := range p.Events {
		for _, g := range groups {
			group, ok := g.(object)
			if !ok {
				return nil, invalid
			}
			value, exists := group[event]
			if !exists {
				continue
			}
			entries, ok := value.([]any)
			if !ok {
				return nil, invalid
			}
			for _, entry := range entries {
				items, ok := p.commands(entry, event)
				if !ok {
					return nil, invalid
				}
				for _, item := range items {
					cmd, ok := item.(object)
					if !ok || cmd["type"] == nil {
						return nil, invalid
					}
					if cmd["type"] == "command" {
						if text, _ := cmd["command"].(string); text == "" {
							return nil, invalid
						}
					}
					if p.matches(item, event) {
						found[event] = true
					}
				}
			}
		}
	}
	return found, nil
}

// Reject duplicate keys before map decoding could silently discard user settings.
// Called only on syntactically valid JSON.
func uniqueKeys(d *json.Decoder) bool {
	t, err := d.Token()
	if err != nil {
		return false
	}
	if t != json.Delim('{') && t != json.Delim('[') {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if t == json.Delim('{') {
			key, _ := d.Token()
			name := key.(string)
			if seen[name] {
				return false
			}
			seen[name] = true
		}
		if !uniqueKeys(d) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
