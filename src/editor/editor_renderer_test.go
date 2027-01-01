//go:build windows && amd64

package editor

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/rendering"
)

func TestEditorRendererRestart(t *testing.T) {
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "Roaming"))
	t.Setenv("KAIJU_RENDERER", "")
	t.Setenv("KAIJU_BUILD_D3D12", "")
	original := rendering.ConfiguredBackend()
	t.Cleanup(func() { rendering.SetDefaultBackend(original) })
	g := NewEditorGame()
	if rendering.ConfiguredBackend() != rendering.BackendVulkan {
		t.Fatal("new editor should use Vulkan")
	}
	for _, next := range []string{rendering.BackendD3D12, rendering.BackendVulkan} {
		current := rendering.ConfiguredBackend()
		g.settings.EditorRenderer = next
		if err := g.settings.Save(); err != nil {
			t.Fatal(err)
		}
		if rendering.ConfiguredBackend() != current {
			t.Fatal("saving changed the renderer before restart")
		}
		g = NewEditorGame()
		if g.settings.EditorRenderer != next || rendering.ConfiguredBackend() != next {
			t.Fatalf("restart did not select %s", next)
		}
		cmd := &exec.Cmd{}
		project.ConfigureGameRenderer(cmd)
		if cmd.Env != nil || os.Getenv("KAIJU_RENDERER") != "" || os.Getenv("KAIJU_BUILD_D3D12") != "" {
			t.Fatal("editor preference leaked into Play or game builds")
		}
	}
	t.Setenv("KAIJU_RENDERER", rendering.BackendD3D12)
	if NewEditorGame().settings.EditorRenderer != rendering.BackendVulkan || rendering.ConfiguredBackend() != rendering.BackendD3D12 {
		t.Fatal("environment override should leave the stored preference intact")
	}
}
