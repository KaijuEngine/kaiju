//go:build darwin && !ios

package editor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/editor/editor_action"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
)

// Exercise the editor's real job runner with an exported SDK, Xcode and
// MoltenVK. Opt in separately to opening Finder and launching in Simulator.
func TestIOSApplication(t *testing.T) {
	if os.Getenv("KAIJU_TEST_IOS") != "1" {
		t.Skip("set KAIJU_TEST_IOS=1 on macOS")
	}
	original := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = original })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("..").(pfs.EngineFileSystemInterface)
	t.Setenv("KAIJU_SDK_ROOT", filepath.Join(t.TempDir(), "runtime"))
	content, err := assets.NewFileDatabase("editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer content.Close()
	ed := &Editor{host: engine.NewHost("Build", nil, content), mcpServer: &editorMCP{unlock: func() {}}}
	ed.history.Initialize(8)
	p := &ed.project
	if err := p.Initialize(filepath.Join(t.TempDir(), "Test Game"), "", 1); err != nil {
		t.Fatal(err)
	}
	fs := p.FileSystem()
	// Finder may create a final .DS_Store as the opened folder disappears.
	// Remove the products first, before TempDir removes the whole fixture.
	defer os.RemoveAll(fs.FullPath("build/ios/Debug-iphoneos/Products"))
	defer fs.Close()
	p.SetName("Kaiju Test")
	p.Settings.IOS.BundleID = "org.kaijuengine.EditorBuildTest"
	p.Settings.EntryPointStage = "scene"
	const path = "Content/scene.stage"
	if err := fs.WriteFile(path, []byte(`{"Id":"scene"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := db.ContentConfig{ID: "scene", Name: "scene", Type: "Stage"}
	if err := db.WriteConfig(path, cfg, fs); err != nil {
		t.Fatal(err)
	}
	ed.Cache().IndexCachedContent(db.CachedContent{Path: path, Config: cfg})
	build := func(id editor_action.ActionID, platform, mode string) {
		t.Helper()
		job, err := ed.planBuild(editor_action.Request{ID: id, Source: editor_action.SourceMCP, Params: buildActionArgs{Platform: platform, Mode: mode}})
		if err != nil {
			t.Fatal(err)
		}
		job.ID = string(id) + platform
		ed.runBuild(job, "")
		got, ok := ed.buildJobs.lookup(job.ID)
		if !ok || got.State != "succeeded" {
			t.Fatalf("%s %s: %s", platform, id, got.Error)
		}
		if filepath.Base(got.Executable) != "Kaiju-Test.app" || fs.Exists("src/main.ios.go") {
			t.Fatal(got.Executable)
		}
		if id != ActionEditorBuild && got.outputFolder != filepath.Dir(got.Executable) {
			t.Fatal("missing follow-up", got)
		}
		ar, err := assets.NewArchiveDatabase(got.Archive, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer ar.Close()
		if !ar.Exists("scene") {
			t.Fatal("missing entry stage")
		}
		if mode == "debug" && (!ar.Exists("console.html") || !ar.Exists("OpenSans-Regular.bin")) {
			t.Fatal("missing debug console assets")
		}
	}
	// A device run is opt-in and uses an explicit, disposable bundle ID.
	if bundle := os.Getenv("KAIJU_TEST_IOS_DEVICE_BUNDLE"); bundle != "" {
		p.Settings.IOS.BundleID = bundle
		ed.settings.BuildTools.IOSTeamID = os.Getenv("KAIJU_TEST_IOS_TEAM")
		ed.settings.BuildTools.IOSDevice = os.Getenv("KAIJU_TEST_IOS_DEVICE")
		build(ActionEditorBuildAndRun, "ios", "debug")
		return
	}
	build(ActionEditorBuild, "ios", "release")
	if os.Getenv("KAIJU_TEST_IOS_LAUNCH") == "1" {
		build(ActionEditorBuildAndOpen, "ios", "debug")
		build(ActionEditorBuildAndRun, "ios-simulator", "debug")
		// A successful simctl launch alone can mask an early startup crash.
		time.Sleep(5 * time.Second)
		procs, err := exec.Command("xcrun", "simctl", "spawn", "booted", "launchctl", "list").Output()
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(procs)) {
			if strings.Contains(line, p.Settings.IOS.BundleID) && !strings.HasPrefix(line, "-") {
				return
			}
		}
		t.Fatal("iOS application exited during startup")
	} else {
		build(ActionEditorBuild, "ios-simulator", "debug")
	}
}
