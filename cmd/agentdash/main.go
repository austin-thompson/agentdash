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
)

func emit(path string, args []string) error {
	fs := flag.NewFlagSet("emit", flag.ContinueOnError)
	agent := fs.String("agent", "", "agent name")
	event := fs.String("event", "", "hook name")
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
	dir := filepath.Join(home, "sessions")
	if len(os.Args) == 2 && os.Args[1] == "doctor" {
		_, err := exec.LookPath("agy")
		fmt.Println("agy on PATH", err == nil)
		for _, p := range []string{dir, filepath.Join(home, "hooks.json"), path} {
			_, err = os.Stat(p)
			fmt.Println(p, err == nil)
		}
		if h, err := os.UserHomeDir(); err == nil {
			p := filepath.Join(h, ".gemini", "config", "hooks.json")
			_, err = os.Stat(p)
			fmt.Println(p, err == nil)
		}
		return nil
	}
	clearFile := flag.Bool("clear", false, "truncate shared spool and exit")
	verbose := flag.Bool("verbose", false, "show all events")
	bell := flag.Bool("bell", false, "ring on waiting or errors")
	once := flag.Bool("once", false, "print current meters and exit")
	demo := flag.Bool("demo", false, "show synthetic quota readings; r toggles freshness")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unknown command")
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
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
