//go:build editor && !rawsrc

/******************************************************************************/
/* main.ed.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"

	"kaijuengine.com/bootstrap"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/project/project_file_system"
)

// The editor carries the matching runtime source for offline SDK installation
// and for projects that embed a private copy of the engine.
// Run `go run ./generators/embed_src` (or `go generate ./main.ed.go`) from src/
// before building without the `rawsrc` tag.

//go:generate go run ./generators/embed_src
//go:embed src.zip
var srcZip []byte

func init() {
	flag.Usage = editor.AutomationUsage
	zfs, err := project_file_system.NewZipEngineFS(srcZip)
	if err != nil {
		panic(fmt.Sprintf("failed to open embedded src.zip: %v", err))
	}
	project_file_system.EngineFS.EngineFileSystemInterface = zfs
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
