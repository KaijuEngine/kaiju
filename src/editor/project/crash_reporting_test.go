package project

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/systems/crashreport"
)

// Compile the generated init and linker flags against the actual SDK. The
// probe reads configuration only and never starts a monitor or opens a URL.
func TestCrashReportingGameBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a game configuration probe")
	}
	t.Setenv("GOWORK", "")
	t.Setenv("GOFLAGS", "")
	t.Setenv("CGO_ENABLED", "0")
	engine, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var p Project
	p.fileSystem.Root = root
	if err := root.Mkdir("src", 0755); err != nil {
		t.Fatal(err)
	}
	for file, source := range map[string]string{
		"go.work":    fmt.Sprintf("go 1.27.0\nuse ./src\nuse %q\n", filepath.ToSlash(engine)),
		"src/go.mod": "module game\ngo 1.27.0\n",
		"src/main.go": `package main
import (
 "fmt"
 "kaijuengine.com/engine/systems/crashreport"
)
func main(){ fmt.Print(crashreport.Game.Target, " ", crashreport.Revision) }
`,
	} {
		if err := root.WriteFile(file, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p.Settings.CrashReporting = crashreport.Config{Destination: crashreport.GitHub, Target: "Org/project"}
	for _, file := range p.titleFiles(EngineConfig{Mode: "custom"}) {
		if err := root.WriteFile(file.path, file.data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(root.Name(), "probe.exe")
	if err := p.compileTo(exe, "abc123"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(exe).CombinedOutput(); err != nil || string(out) != "Org/project abc123" {
		t.Fatalf("probe: %s %v", out, err)
	}
}

func TestCrashReportingSettings(t *testing.T) {
	engineFixture(t)
	p := testEngineProject(t)
	fs := p.FileSystem()
	for _, want := range []crashreport.Config{
		{Destination: crashreport.GitHub, Target: "Example/game", Version: "preview \"v1\"", Debug: true, Hardware: true},
		{Destination: crashreport.HTTPS, Target: "https://example.org/reports", Logs: true, Restart: true},
		{},
	} {
		p.Settings.CrashReporting = want
		if err := p.Settings.Save(fs); err != nil {
			t.Fatal(err)
		}
		var saved Settings
		if err := saved.load(fs); err != nil || saved.CrashReporting != want {
			t.Fatalf("reopen: %+v %v", saved, err)
		}
		if err := p.writeProjectTitle(); err != nil {
			t.Fatal(err)
		}
		generated := readProjectFile(t, p, gameConfigFile)
		if _, err := parser.ParseFile(token.NewFileSet(), gameConfigFile, generated, 0); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(generated, "crashreport.Game") != (want.Destination != "") || !strings.Contains(generated, want.Target) {
			t.Fatal(generated)
		}
	}
}
