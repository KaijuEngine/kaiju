package editor_settings

import (
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/rendering"
)

func TestEditorRendererDecoding(t *testing.T) {
	for _, raw := range []string{
		`{"RefreshRate":45}`,
		`{"RefreshRate":45,"EditorRenderer":true}`,
		`{"RefreshRate":45,"EditorRenderer":"unknown"}`,
		`{"RefreshRate":45,"EditorRenderer":"d3d12"}`,
	} {
		s := Settings{EditorRenderer: rendering.BackendD3D12}
		if err := s.decodeSettings(json.NewDecoder(strings.NewReader(raw))); err != nil {
			t.Fatal(err)
		}
		want := rendering.BackendVulkan
		if SupportsD3D12 && strings.Contains(raw, "d3d12") {
			want = rendering.BackendD3D12
		}
		if s.EditorRenderer != want || s.RefreshRate != 45 {
			t.Fatalf("%s loaded renderer %q and refresh rate %d", raw, s.EditorRenderer, s.RefreshRate)
		}
	}
}
