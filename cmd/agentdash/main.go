package main

import (
	"agentdash/internal/adapters"
	"agentdash/internal/hooks"
	"agentdash/internal/spool"
	"agentdash/internal/tui"
	tea "charm.land/bubbletea/v2"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

var version = ""

func buildVersion() string {
	if v := strings.TrimSpace(version); v != "" {
		return v
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	if v := strings.TrimSpace(info.Main.Version); v != "" && v != "(devel)" && !strings.Contains(v, "-0.") {
		return v
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if rev != "" {
		if dirty {
			return rev + "*"
		}
		return rev
	}
	return "dev"
}

func emit(path string, args []string) error {
	fs := flag.NewFlagSet("emit", flag.ContinueOnError)
	agent := fs.String("agent", "", "agent name")
	event := fs.String("event", "", "hook name")
	fs.Bool("managed", false, "installed by agentdash setup")
	node := fs.String("node", "", "optional node label")
	if err := fs.Parse(args); err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 8<<20))
	if err != nil {
		return err
	}
	e, err := hooks.Normalize(data, *agent, *event, *node)
	if err != nil {
		return err
	}
	return spool.Append(path, e)
}
func run() error {
	path, err := spool.Path()
	if err != nil {
		return err
	}
	if len(os.Args) > 1 && os.Args[1] == "emit" {
		if err := emit(path, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "agentdash: event dropped")
		}
		fmt.Println("{}")
		return nil
	}
	home, err := adapters.Home()
	if err != nil {
		return err
	}
	if len(os.Args) > 1 && (os.Args[1] == "setup" || os.Args[1] == "uninstall") {
		user, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return configure(os.Args[1], home, user, os.Args[2:], os.Stdin)
	}
	dir := filepath.Join(home, "sessions")
	if len(os.Args) == 2 && os.Args[1] == "doctor" {
		for _, name := range []string{"agentdash", "codex", "agy"} {
			exe, err := exec.LookPath(name)
			if err != nil {
				exe = "missing"
			}
			fmt.Println(name, "on PATH:", exe)
		}
		_, statErr := os.Stat(dir)
		fmt.Println("Codex sessions", dir, statErr == nil)
		last, spoolErr := spool.LastEvents(path)
		fmt.Println("Event spool readable and writable:", spoolErr == nil, path)
		h, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		needsSetup := false
		for _, provider := range hooks.Providers(home, h) {
			seen := "unverified"
			if spoolErr != nil {
				seen = "unavailable"
			} else if ts, ok := last[provider.ID]; ok {
				seen = ts.Local().Format(time.RFC3339)
			}
			status := provider.Status()
			needsSetup = needsSetup || status != hooks.Configured
			fmt.Printf("%s  %s  last event: %s  %s\n", provider.Name, status, seen, provider.Path)
		}
		if spoolErr != nil {
			return fmt.Errorf("check spool permissions: %w", spoolErr)
		}
		if needsSetup {
			fmt.Println("Check PATH and hook commands for missing executables. Review invalid JSON before setup.")
			fmt.Println("Run agentdash setup --dry-run to preview missing hooks. Restart agents after changes.")
		}
		return nil
	}
	clearFile := flag.Bool("clear", false, "truncate shared spool and exit")
	verbose := flag.Bool("verbose", false, "show all events")
	bell := flag.Bool("bell", false, "ring on waiting or errors")
	once := flag.Bool("once", false, "print current meters and exit")
	demo := flag.Bool("demo", false, "show synthetic quota readings; r toggles freshness")
	plainIcons := flag.Bool("plain-icons", plainIconsDefault(), "use plain Unicode instead of Nerd Font icons")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unknown command")
	}
	if *showVersion {
		fmt.Println("agentdash", buildVersion())
		return nil
	}
	if *clearFile && *demo {
		return fmt.Errorf("--demo cannot be combined with --clear")
	}
	if *clearFile {
		return spool.Clear(path)
	}
	var model *tui.Model
	if *demo {
		model = tui.NewDemo()
	} else {
		model = tui.New(path, dir, *verbose, *bell)
	}
	model.SetVersion(buildVersion())
	model.SetPlainIcons(*plainIcons)
	if *once {
		out, ok := model.Once()
		fmt.Println(out)
		if !ok {
			return fmt.Errorf("incomplete meters")
		}
		return nil
	}
	if err := model.Start(); err != nil {
		return err
	}
	_, err = tea.NewProgram(model).Run()
	return err
}
func plainIconsDefault() bool {
	return os.Getenv("AGENTDASH_PLAIN_ICONS") == "1"
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
