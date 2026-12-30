// Run from the checkout's src/ directory. This wraps the existing Android builder.
package main

import (
	"log"
	"os"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/project"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

func main() {
	if len(os.Args) != 6 || os.Args[5] != "debug" && os.Args[5] != "release" {
		log.Fatal("usage: android.go project ndk java outputDirectory debug|release")
	}
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS(".").(pfs.EngineFileSystemInterface)
	release, err := authoring.AcquireEditorLock(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer release()
	var p project.Project
	if err = p.Open(os.Args[1]); err != nil {
		log.Fatal(err)
	}
	defer p.FileSystem().Close()
	if p.Settings.EntryPointStage == "" || !strings.HasPrefix(p.Settings.Android.ApplicationId, "com.kaijuengine.giprobe.benchmark.") {
		log.Fatal("set an entry Stage and unique Android ID in the isolated project")
	}
	var tags []string
	if os.Args[5] == "debug" {
		tags = []string{"debug"}
	}
	if err = p.BuildAndroidTo(&editor_embedded_content.EditorContent{Pfs: p.FileSystem()},
		os.Args[2], os.Args[3], tags, os.Args[4]); err != nil {
		log.Fatal(err)
	}
}
