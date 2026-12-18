package project_file_system

import (
	"testing"
	"testing/fstest"
)

func TestAndroidTemplateSkipsLocalBuildState(t *testing.T) {
	const from = "editor/project_templates/android"
	src := fstest.MapFS{}
	for _, path := range []string{"app/src/main/AndroidManifest.xml", "gradle/wrapper/gradle-wrapper.jar", "app/build.gradle.kts", "local.properties", ".idea/workspace.xml", ".gradle/cache", "app/.cxx/Debug/build.ninja", "app/build/generated/old", "build/results/log"} {
		src[from+"/"+path] = &fstest.MapFile{Data: []byte("sample")}
	}
	root, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := (EngineFileSystem{src}).CopyFolder(&root, from, "android", nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"app/src/main/AndroidManifest.xml", "gradle/wrapper/gradle-wrapper.jar", "app/build.gradle.kts"} {
		if !root.FileExists("android/" + path) {
			t.Errorf("missing %s", path)
		}
	}
	for _, path := range []string{"local.properties", ".idea", ".gradle", "app/.cxx", "app/build", "build"} {
		if root.Exists("android/" + path) {
			t.Errorf("copied local state %s", path)
		}
	}
}
