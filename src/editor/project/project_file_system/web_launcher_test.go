package project_file_system

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Exercise the same SDK and game sources as a new project, including the
// generated config reference for projects with desktop reporting enabled.
func TestWebLauncherSDK(t *testing.T) {
	if testing.Short() {
		t.Skip("exports an SDK and links a browser game")
	}
	p, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := EmbedSDK(p.Name(), "../../.."); err != nil {
		t.Fatal(err)
	}
	sdk := filepath.Join(p.Name(), KaijuSrcFolder)
	if err := p.createCodeProject(sdk); err != nil {
		t.Fatal(err)
	}
	work, err := p.Workspace(sdk)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteFile(ProjectWorkFile, work, 0644); err != nil {
		t.Fatal(err)
	}
	const config = `package main
import "kaijuengine.com/engine/systems/crashreport"
func init() { crashreport.Game = crashreport.Config{Destination: crashreport.GitHub, Target: "owner/repo"} }
`
	if err := p.WriteFile("src/kaiju_config.gen.go", []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = p.Name()
		cmd.Env = append(os.Environ(), "GOWORK="+filepath.Join(p.Name(), ProjectWorkFile), "GOFLAGS=", "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	deps := strings.Fields(run("list", "-deps", "./src"))
	for _, pkg := range []string{"kaijuengine.com/integration_testing", "kaijuengine.com/tools/html_preview", "kaijuengine.com/platform/profiler", "runtime/pprof", "net/http", "crypto/tls"} {
		if slices.Contains(deps, pkg) {
			t.Errorf("browser launcher imports %s", pkg)
		}
	}
	run("build", "-trimpath", "-ldflags=-s -w", "-o", "build/game.wasm", "./src")
}
