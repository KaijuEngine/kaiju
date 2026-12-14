package editor

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func extensionCLI(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := runExtensionCLI(t.Context(), args, &out); err != nil {
		t.Fatalf("extension %v: %v\n%s", args, err, out.String())
	}
	return out.String()
}

func TestExtensionCLIScaffold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "block-row")
	extensionCLI(t, "new", path, "--id", "org.example.blocks", "--name", "Block Row")
	for format, file := range map[string]string{"md": "kaiju-api.md", "json": "kaiju-api.json", "lua": "kaiju.d.lua"} {
		data, err := os.ReadFile(filepath.Join(path, file))
		if err != nil || len(data) == 0 || string(data) != extensionCLI(t, "api", "--format", format) {
			t.Fatalf("unexpected %s: %v", file, err)
		}
	}
	out := extensionCLI(t, "validate", path)
	if !json.Valid([]byte(out)) || !strings.Contains(out, "org.example.blocks.Block Row") || !strings.Contains(out, "inputSchema") {
		t.Fatal(out)
	}
	if out = extensionCLI(t, "test", path); !strings.Contains(out, `"passed":1`) {
		t.Fatal(out)
	}
	for _, args := range [][]string{
		{"new", path}, {"validate", t.TempDir()}, {"preview", path, "--params", `{"count":-1}`},
		{"preview", path, "--stage", "Missing"}, {"api", "--format", "invalid"},
	} {
		if err := runExtensionCLI(t.Context(), args, &bytes.Buffer{}); err == nil {
			t.Errorf("expected failure for %v", args)
		}
	}
	if err := os.WriteFile(filepath.Join(path, "main.lua"), []byte("broken definition"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runExtensionCLI(t.Context(), []string{"validate", path}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "main.lua") {
		t.Fatal(err)
	}
}

func TestExtensionCLIIsolatesTests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "row")
	extensionCLI(t, "new", path)
	for name, script := range map[string]string{
		"a.lua":    `kaiju.stage.current():create("cube")`,
		"b.lua":    `assert(kaiju.stage.current():summary().count == 0)`,
		"bad.lua":  `error("expected diagnostic")`,
		"save.lua": `kaiju.stage.current():save()`,
	} {
		if err := os.WriteFile(filepath.Join(path, "tests", name), []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	err := runExtensionCLI(t.Context(), []string{"test", path}, &out)
	if err == nil || !strings.Contains(err.Error(), "expected diagnostic") || !strings.Contains(err.Error(), "permission") ||
		!strings.Contains(out.String(), `"passed":3`) || !strings.Contains(out.String(), `"failed":2`) {
		t.Fatal(err, out.String())
	}
}

func TestExtensionCLIProject(t *testing.T) {
	root, user := t.TempDir(), t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, user)
	}
	for _, dir := range []string{"database", "Content"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(root, "database", "project.json")
	if err := os.WriteFile(config, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	example := filepath.Join("..", "..", "docs", "examples", "extensions", "stairs")
	if out := extensionCLI(t, "test", example); !strings.Contains(out, `"passed":2`) {
		t.Fatal(out)
	}
	preview := extensionCLI(t, "preview", example, "--project", root, "--params", `{"steps":3}`)
	if !strings.Contains(preview, `"value":3`) || !strings.Contains(preview, `"added":`) {
		t.Fatal(preview)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "Content")); err != nil || len(entries) != 0 {
		t.Fatal(err, entries)
	}
	if data, err := os.ReadFile(config); err != nil || string(data) != "{}" {
		t.Fatal("preview changed project settings", err)
	}
	extensionCLI(t, "install", example, "--project", root)
	for _, tc := range []struct{ cmd, arg, want string }{
		{"inspect", "extensions.list", "org.kaiju.stairs.Create Stairs"},
		{"help", "tools.org.kaiju.stairs", "inputSchema"},
		{"eval", `return kaiju.editor.run_tool("org.kaiju.stairs.Create Stairs", {steps=2})`, `"value":2`},
	} {
		var out bytes.Buffer
		err := runAutomationCLI(tc.cmd, []string{tc.arg, "--project", root}, nil, &out)
		if err != nil || !strings.Contains(out.String(), tc.want) {
			t.Fatal(tc.cmd, err, out.String())
		}
	}
	if os.Getenv("KAIJU_TEST_VULKAN") == "1" {
		path := filepath.Join(root, "preview.png")
		extensionCLI(t, "preview", example, "--out", path)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	}
}
