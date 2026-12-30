package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

type Change struct {
	Path          string
	before, after []byte
}

func (p Provider) managed(event string) object {
	cmd := object{"type": "command", "command": "agentdash" + p.args(event) + " --managed"}
	if !p.nested(event) {
		return cmd
	}
	entry := object{"hooks": []any{cmd}}
	if p.ID == "agy" {
		entry["matcher"] = ".*"
	}
	return entry
}

func (p Provider) Plan(remove bool) (Change, error) {
	root, raw, err := read(p.Path)
	if os.IsNotExist(err) {
		root = object{}
	} else if err != nil {
		return Change{}, err
	}
	found, err := p.inspect(root)
	if err != nil {
		return Change{}, err
	}
	group, exists := root[p.Group].(object)
	if !exists {
		group = object{}
	}
	changed := false
	for _, event := range p.Events {
		entries, _ := group[event].([]any)
		managed := p.managed(event)
		if remove {
			kept := entries[:0]
			for _, entry := range entries {
				if reflect.DeepEqual(entry, managed) {
					changed = true
					continue
				}
				kept = append(kept, entry)
			}
			if len(kept) == len(entries) {
				continue
			}
			if len(kept) == 0 {
				delete(group, event)
			} else {
				group[event] = kept
			}
		} else if found[event] == "" {
			group[event] = append(entries, managed)
			changed = true
		}
	}
	if !changed {
		return Change{}, nil
	}
	root[p.Group] = group
	if len(group) == 0 {
		delete(root, p.Group)
	}
	data, err := json.MarshalIndent(root, "", "  ")
	return Change{p.Path, raw, append(data, '\n')}, err
}

func writeTemp(path string, data []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err = errors.Join(err, closeErr); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (c Change) Apply() error {
	if err := os.MkdirAll(filepath.Dir(c.Path), 0700); err != nil {
		return err
	}
	tmp, err := writeTemp(c.Path, c.after)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	info, err := os.Lstat(c.Path)
	if c.before == nil {
		if !os.IsNotExist(err) {
			return errors.New("target appeared or inaccessible")
		}
		return os.Link(tmp, c.Path)
	}
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("expected regular hook file")
	}
	current, err := os.ReadFile(c.Path)
	if err != nil || !bytes.Equal(current, c.before) {
		return errors.New("configuration changed, rerun command")
	}
	backup, err := writeTemp(c.Path+".bak", current)
	if err != nil {
		return err
	}
	fmt.Println("Backup", backup)
	return os.Rename(tmp, c.Path)
}
