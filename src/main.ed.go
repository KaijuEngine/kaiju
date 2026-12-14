//go:build editor && !rawsrc

/******************************************************************************/
/* main.ed.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import (
	"embed"
	"flag"
	"fmt"
	"os"

	"kaijuengine.com/bootstrap"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/project/project_file_system"
)

// The editor carries the matching runtime source for offline SDK installation
// and for projects that embed a private copy of the engine.

//go:embed *
var src embed.FS

func init() {
	flag.Usage = editor.AutomationUsage
	project_file_system.EngineFS.EngineFileSystemInterface = src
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
