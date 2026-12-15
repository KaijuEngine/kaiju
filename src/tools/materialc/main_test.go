package main

import (
	"bytes"
	"encoding/json"
	"kaijuengine.com/rendering"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMaterialCLI(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	out := filepath.Join(t.TempDir(), "test.material")
	args := []string{"-id", "a", "-out", out, "-include", "../../editor/editor_embedded_content/editor_content/renderer/src", "-picking", "-shadows", "stock-pbr"}
	if err := run(t.Context(), args); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var d rendering.MaterialData
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	if err := d.ValidateProgram(); err != nil {
		t.Fatal(err)
	}
	if !d.IsLit || d.Program.Shadow == nil || d.Program.Picking == nil {
		t.Fatal("missing requested variant")
	}
	args[5] = "missing path"
	if err := run(t.Context(), args); err == nil {
		t.Fatal("expected missing include")
	}
	next, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(data, next) {
		t.Fatal("failed compile replaced good asset")
	}
}
