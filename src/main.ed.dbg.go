//go:build editor && rawsrc

/******************************************************************************/
/* main.ed.dbg.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/mod/modfile"
	"kaijuengine.com/bootstrap"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/project/project_file_system"
)

type srcRoot struct{ *os.Root }

func (r srcRoot) Open(name string) (fs.File, error) { return r.Root.FS().Open(name) }
func (r srcRoot) ReadDir(name string) ([]os.DirEntry, error) {
	return fs.ReadDir(r.Root.FS(), filepath.ToSlash(name))
}

// Prefer the checkout that owns the binary. IDEs and go run may put the
// executable elsewhere, so also accept a checkout as the working directory.
// Never chdir: scripts, --project and --out are relative to the caller.
func rawSourceRoot(executableDir, cwd string) (*os.Root, error) {
	for _, dir := range []string{executableDir, cwd} {
		if dir == "" {
			continue
		}
		for _, candidate := range []string{filepath.Join(dir, "src"), dir} {
			root, err := os.OpenRoot(candidate)
			if err != nil {
				continue
			}
			mod, err := root.ReadFile("go.mod")
			if err == nil && modfile.ModulePath(mod) == "kaijuengine.com" {
				if _, err := root.Stat("main.ed.dbg.go"); err == nil {
					return root, nil
				}
			}
			root.Close()
		}
	}
	return nil, fmt.Errorf("rawsrc editor: cannot find Kaiju engine sources beside the executable (%q) or in the working directory (%q). Run from the Kaiju checkout root or build the editor without rawsrc", executableDir, cwd)
}

func init() {
	flag.Usage = editor.AutomationUsage
	var dir string
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	cwd, _ := os.Getwd()
	root, err := rawSourceRoot(dir, cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	project_file_system.EngineFS.EngineFileSystemInterface = srcRoot{root}
}

func getGame() bootstrap.GameInterface {
	if handled, err := editor.CLI(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	return editor.NewEditorGame()
}
