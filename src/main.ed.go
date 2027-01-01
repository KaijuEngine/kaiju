//go:build editor && !rawsrc

/******************************************************************************/
/* main.ed.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import (
	"flag"
	"fmt"
	"os"

	"kaijuengine.com/bootstrap"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/project/project_file_system"
)

func init() {
	flag.Usage = editor.AutomationUsage
	project_file_system.EngineFS.EngineFileSystemInterface = editorSources()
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
