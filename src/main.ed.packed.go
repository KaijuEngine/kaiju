//go:build editor && !rawsrc && kaiju_packed

package main

import (
	_ "embed"
	"fmt"

	"kaijuengine.com/editor/project/project_file_system"
)

// Only the build overlay from generators/embed_src supplies this file.
//
//go:embed kaiju-build.zip
var srcZip []byte

func editorSources() project_file_system.EngineFileSystemInterface {
	zfs, err := project_file_system.NewZipEngineFS(srcZip)
	if err != nil {
		panic(fmt.Sprintf("failed to open embedded editor sources: %v", err))
	}
	return zfs
}
