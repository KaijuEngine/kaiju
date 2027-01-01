package material_workspace

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
	"kaijuengine.com/materials"
)

func TestCompilerDiagnosticPresentation(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	d := materials.New("Rock", materials.DomainSurface)
	d.Nodes = []materials.Node{materials.Apply("Tint", "add", "Missing.X")}
	_, err = materials.Compile(d)
	if err == nil {
		t.Fatal("missing node should fail validation")
	}
	original := err.Error()
	w := Workspace{}
	if got := w.compilerDiagnostic(original); got != original {
		t.Fatalf("standalone: %s", got)
	}
	w.Host = &engine.Host{Messages: m}
	for _, locale := range []string{"pt-PT", "fr-CA", "it", "de", "es"} {
		if e := m.SetLocale(locale); e != nil {
			t.Fatal(e)
		}
		for raw, parts := range map[string][]string{
			original: {"nodes/Tint: ", `"Missing.X"`},
			"functions/f1/sub-2 (fragment): dependency cycle":                                   {"functions/f1/sub-2 (fragment): "},
			"nodes/paint/highlight: no active vertex value at this path":                        {"nodes/paint/highlight", "vertex"},
			"edit 3 (setParameter): unknown parameter \"{name} 40%\"":                           {"3", "(setParameter)", `"{name} 40%"`},
			"nodes/tint: add input 2 (b): got float, expected one of [vec2 color]":              {"nodes/tint: ", "add", "2", "(b)", "float", "[vec2 color]"},
			"Bake Output requires static material channels: outputs: expected surface or color": {"outputs: ", m.Text("editor.compiler.surface")},
		} {
			got := w.diagnostic(raw)
			if got == raw || strings.Contains(got, "[editor.") {
				t.Errorf("%s: untranslated %q", locale, raw)
			}
			for _, part := range parts {
				if !strings.Contains(got, part) {
					t.Errorf("%s: %q lost %q", locale, got, part)
				}
			}
		}
		for _, external := range []string{"shader.glsl:9: unsupported operation", "nodes/Tint: third-party compiler error", "edit 2 (rename): unknown external failure", "C:/textures/input.png: unknown operation"} {
			if got := w.compilerDiagnostic(external); got != external {
				t.Errorf("external error changed to %q", got)
			}
		}
	}
	if err.Error() != original {
		t.Fatal("compiler error changed")
	}
}
