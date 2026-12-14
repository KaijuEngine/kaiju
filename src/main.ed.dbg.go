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

	"kaijuengine.com/bootstrap"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/project/project_file_system"
)

type srcRoot struct{ *os.Root }

func (r srcRoot) Open(name string) (fs.File, error) { return r.Root.FS().Open(name) }
func (r srcRoot) ReadDir(name string) ([]os.DirEntry, error) {
	return os.ReadDir(filepath.Join(r.Root.Name(), name))
}

func init() {
	flag.Usage = editor.AutomationUsage
	// TODO:  A different working directory could be set, "src" wouldn't work
	fs, err := os.OpenRoot("src")
	if err != nil {
		panic(err)
	}
	project_file_system.EngineFS.EngineFileSystemInterface = srcRoot{fs}
}

func getGame() bootstrap.GameInterface {
	if handled, err := editor.CLI(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	return editor.EditorGame{}
}
