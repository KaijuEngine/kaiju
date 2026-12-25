// Copyright (c) 2015-present Brent Farris. MIT License.

// Run from the matching Kaiju src directory. This game uses the same
// registered components on Windows and Android, so the release game.dat
// and generated bindings can be shared by both builds.
package main

import (
	"fmt"
	"log"
	"os"

	"kaijuengine.com/editor/project"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("expected absolute game directory and optional tags")
	}
	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS(root).(pfs.EngineFileSystemInterface)
	if err := os.Chdir(os.Args[1]); err != nil {
		log.Fatal(err)
	}
	var p project.Project
	if err := p.Open(os.Args[1]); err != nil {
		log.Fatal(err)
	}
	defer p.Close()
	// Existing projects keep their original stock shaders until explicitly
	// refreshed. Use the current editor modules for a copied research game.
	if os.Getenv("AFTERLIGHT_REFRESH_STOCK") == "1" {
		if err := p.FileSystem().RefreshStock(); err != nil {
			log.Fatal(err)
		}
	}
	db, err := assets.NewDebugContentDatabase()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	result, err := p.BuildDesktopResult(db, nil, os.Args[2:]...)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Revision %s\nArchive %s\n", result.Revision, result.Archive)
}
