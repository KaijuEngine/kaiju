package project_file_system

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Compile the actual Markdown, including the game template emitted by the
// editor. Keep the workspace outside the checkout so a missing exported file
// cannot be supplied by the editor's module.
func TestDocumentedSDKExamples(t *testing.T) {
	if testing.Short() {
		t.Skip("exports a game SDK and builds the documented examples")
	}
	project, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	const engineDir = "../../.."
	if err := EmbedSDK(project.Name(), engineDir); err != nil {
		t.Fatal(err)
	}
	sdk := filepath.Join(project.Name(), KaijuSrcFolder)
	if err := project.createCodeProject(sdk); err != nil {
		t.Fatal(err)
	}
	work, err := project.Workspace(sdk)
	if err != nil {
		t.Fatal(err)
	}
	if err := project.WriteFile(ProjectWorkFile, work, 0644); err != nil {
		t.Fatal(err)
	}

	// Only game and SDK examples are standalone. The integration_testing
	// example in AGENTS.md requires the editor's private test harness.
	// Keep a minimum per guide so dropping a fence can't turn CI green.
	complete := regexp.MustCompile("(?ms)^```go\n(package (?:main|example|gameplay)\n.*?)^```[ \\t]*$")
	for _, doc := range []struct {
		path string
		min  int
	}{
		{"AGENTS.md", 2},
		{"agent_skill/kaijuengine-game-dev/SKILL.md", 1},
		{"agent_skill/kaijuengine-game-dev/reference/making-a-game.md", 1},
		{"agent_skill/kaijuengine-game-dev/reference/ui.md", 1},
		{"docs/engine/gameplay_components.md", 1},
		{"docs/engine/game_display.md", 1},
		{"docs/engine/localization.md", 1},
		{"docs/engine/navigation.md", 1},
		{"docs/engine/pixels_per_unit.md", 1},
		{"docs/engine/surface_queries.md", 1},
		{"docs/engine/procedural_animation.md", 1},
		{"docs/engine/runtime_drawing.md", 1},
		{"docs/engine/motion.md", 5},
		{"docs/engine/motion_export.md", 1},
		{"docs/engine/ui/kui.md", 1},
		{"docs/engine/stage_references.md", 1},
		{"docs/editor/content/workspace.md", 1},
		{"docs/editor/programming/data_binding.md", 1},
		{"docs/engine/automation.md", 1},
		{"docs/engine/automation_mcp.md", 1},
	} {
		path, err := filepath.Abs(filepath.Join(engineDir, "..", doc.path))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		md := strings.ReplaceAll(string(raw), "\r\n", "\n")
		blocks := complete.FindAllStringSubmatchIndex(md, -1)
		if len(blocks) < doc.min {
			t.Fatalf("%s: expected at least %d complete Go examples, found %d", doc.path, doc.min, len(blocks))
		}
		for _, block := range blocks {
			line := 1 + strings.Count(md[:block[2]], "\n")
			code := md[block[2]:block[3]]
			dir := fmt.Sprintf("src/%s-%d", strings.TrimSuffix(filepath.Base(doc.path), ".md"), line)
			if err := project.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(code, "package main\n") {
				for _, entry := range []string{"main.go", "main.std.go", "main.darwin.go"} {
					data, err := project.ReadFile(ProjectCodeFolder + "/" + entry)
					if err != nil {
						t.Fatal(err)
					}
					if err := project.WriteFile(dir+"/"+entry, data, 0644); err != nil {
						t.Fatal(err)
					}
				}
			}
			src := fmt.Sprintf("//line %s:%d\n%s", path, line, code)
			if err := project.WriteFile(dir+"/example.go", []byte(src), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", "../build/", "./...")
	cmd.Dir = filepath.Join(project.Name(), ProjectCodeFolder)
	// Set PWD from cmd.Dir so Go sees the same path as GOWORK even when
	// the temporary directory is under a symlink (e.g. /var on macOS).
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0", "GOFLAGS=", "GOWORK="+filepath.Join(project.Name(), ProjectWorkFile))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build documented examples against exported SDK: %v\n%s", err, out)
	}
}
