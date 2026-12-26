// Command browse shows a folder on the browser screen. It changes nothing.
//
//	go run ./examples/browse [folder]
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	etui "github.com/locusipse/etui-go"
)

// folder is a tree of files. An item's ID is its path below the folder.
type folder struct{ root string }

func (f folder) Index(context.Context) (etui.Index, error) {
	return etui.Index{Views: []etui.View{{ID: "files", Title: "Files"}}}, nil
}

func (f folder) Items(_ context.Context, _, parent string) ([]etui.Item, error) {
	entries, err := os.ReadDir(filepath.Join(f.root, parent))
	if err != nil {
		return nil, err
	}
	var items []etui.Item
	for _, e := range entries {
		item := etui.Item{ID: filepath.Join(parent, e.Name()), Title: e.Name(), Branch: e.IsDir()}
		if e.Type().IsRegular() {
			item.Actions = []etui.Action{{Key: "o", Label: "open in less", Handover: f.less(item.ID)}}
		}
		items = append(items, item)
	}
	return items, nil
}

// less gives the terminal to another program until it ends.
func (f folder) less(id string) func(context.Context, *os.File, *os.File) error {
	return func(ctx context.Context, in, out *os.File) error {
		cmd := exec.CommandContext(ctx, "less", "--", filepath.Join(f.root, id))
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, os.Stderr
		return cmd.Run()
	}
}

func (f folder) Detail(_ context.Context, _, id string) (string, error) {
	info, err := os.Lstat(filepath.Join(f.root, id))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s\n\n%d bytes\n%s", id, info.Size(), info.Mode()), nil
}

// plain is what is printed where there is no terminal.
func (f folder) plain() error {
	return filepath.WalkDir(f.root, func(path string, _ fs.DirEntry, err error) error {
		if err == nil {
			fmt.Println(path)
		}
		return err
	})
}

func main() {
	f := folder{root: "."}
	if len(os.Args) > 1 {
		f.root = os.Args[1]
	}
	err := etui.Browse(context.Background(), f, etui.BrowseOptions{Title: f.root})
	if errors.Is(err, etui.ErrNoTerminal) {
		err = f.plain()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
