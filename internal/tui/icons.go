package tui

import (
	"agentdash/internal/schema"
	"strings"
)

type iconSet struct {
	nerd bool

	tabOverview string
	tabActivity string
	tabUsage    string

	barEmptyL, barEmptyM, barEmptyR string
	barFullL, barFullM, barFullR    string

	clock string

	status map[string]string

	alert    string
	errIcon  string
	done     string
	terminal string
	edit     string
	search   string
	file     string

	bell    string
	verbose string
	sync    string
}

var plainIcons = iconSet{
	barEmptyL: "░", barEmptyM: "░", barEmptyR: "░",
	barFullL: "█", barFullM: "█", barFullR: "█",
}

var nerdIcons = iconSet{
	nerd: true,

	tabOverview: "\uf469", // nf-oct-pulse
	tabActivity: "\uf49a", // nf-oct-bell
	tabUsage:    "\uf201", // nf-fa-line_chart

	barEmptyL: "\uee00", barEmptyM: "\uee01", barEmptyR: "\uee02",
	barFullL: "\uee03", barFullM: "\uee04", barFullR: "\uee05",

	clock: "\uf43a", // nf-oct-clock

	status: map[string]string{
		"WAITING": "\uf421", // nf-oct-alert
		"RUNNING": "\uead3", // nf-cod-play
		"ACTIVE":  "\uead3", // nf-cod-play
		"ERROR":   "\uf530", // nf-oct-x_circle
		"DONE":    "\uf42e", // nf-oct-check
		"IDLE":    "\uf43a", // nf-oct-clock
		"QUIET":   "\uf43a", // nf-oct-clock
	},

	alert:    "\uf421", // nf-oct-alert
	errIcon:  "\uf530", // nf-oct-x_circle
	done:     "\uf42e", // nf-oct-check
	terminal: "\uf489", // nf-oct-terminal
	edit:     "\uf448", // nf-oct-pencil
	search:   "\uf422", // nf-oct-search
	file:     "\uf4a5", // nf-oct-file

	bell:    "\uf49a", // nf-oct-bell
	verbose: "\uf441", // nf-oct-eye
	sync:    "\uf46a", // nf-oct-sync
}

func (ic iconSet) prefix(glyph, text string) string {
	if glyph == "" {
		return text
	}
	return glyph + "  " + text
}

func (ic iconSet) statusGlyph(status string) string {
	if !ic.nerd {
		return ""
	}
	return ic.status[status]
}

func (ic iconSet) activityIcon(e schema.Event) (string, string) {
	if !ic.nerd {
		return "", ""
	}
	switch e.Event {
	case "Error":
		return ic.errIcon, "Error"
	case "PermissionRequest", "Notification":
		return ic.alert, "Waiting"
	case "Stop":
		return ic.done, "Done"
	}
	text := strings.ToLower(e.Tool + " " + e.Detail)
	switch {
	case strings.Contains(text, "shell"), strings.Contains(text, "command"), strings.Contains(text, "bash"), strings.Contains(text, "exec"), strings.Contains(text, "terminal"):
		return ic.terminal, "Shell"
	case strings.Contains(text, "edit"), strings.Contains(text, "write"), strings.Contains(text, "patch"), strings.Contains(text, "replace"):
		return ic.edit, "Edit"
	case strings.Contains(text, "search"), strings.Contains(text, "grep"), strings.Contains(text, "find"), strings.Contains(text, "glob"):
		return ic.search, "Search"
	case strings.Contains(text, "read"), strings.Contains(text, "file"), strings.Contains(text, "view"):
		return ic.file, "Read"
	}
	return "", ""
}
