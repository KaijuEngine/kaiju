package lighting_workspace

import (
	"bytes"
	"html/template"
	"strconv"
	"testing"

	"golang.org/x/net/html"
	"kaijuengine.com/rendering/lighting"
)

func TestLightingInspectorControls(t *testing.T) {
	p := lighting.Default().Default
	w := Workspace{slots: [3]int{3, 1, 1}}
	forms := w.environmentForms(&p)
	page, err := template.ParseFiles("../../editor_embedded_content/editor_content/editor/ui/workspace/lighting_workspace.go.html")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := page.Execute(&buf, map[string]any{"Shadows": numbers, "Sky": skyNumbers, "Forms": forms}); err != nil {
		t.Fatal(err)
	}
	tree, err := html.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]map[string]string{}
	for n := range tree.Descendants() {
		a := map[string]string{}
		for _, attr := range n.Attr {
			a[attr.Key] = attr.Val
		}
		if id := a["id"]; id != "" {
			if ids[id] != nil {
				t.Fatalf("duplicate id %q", id)
			}
			ids[id] = a
		}
	}
	bindings := map[string]any{}
	for _, panel := range forms {
		for _, suffix := range []string{"Panel", "Slot", "Tab", "Center"} {
			if ids[panel.ID+suffix] == nil {
				t.Fatal(panel.ID + suffix)
			}
		}
		for _, f := range panel.Fields {
			if f.ID == "" {
				continue
			}
			bindings[f.ID] = f.value
			if f.Kind == "asset" {
				if ids[f.ID+"Path"] == nil || ids[f.ID+"State"] == nil {
					t.Fatal(f.ID)
				}
				continue
			}
			check := func(id string) {
				if ids[id]["onchange"] != "environment" || ids[id]["data-panel"] != panel.ID {
					t.Fatal(id)
				}
			}
			if f.Kind == "vector" {
				for i := range 3 {
					check(f.ID + strconv.Itoa(i))
				}
			} else {
				check(f.ID)
			}
		}
	}
	if bindings["localFog"] != &p.Atmosphere.Volumes[3].Center || bindings["local"] != &p.Reflections.Probes[1].Map ||
		bindings["localTint"] != &p.Post.Volumes[1].Tint || bindings["grade"] != &p.Post.LUT || bindings["world"] != &p.Reflections.Map {
		t.Fatal("wrong selected slot or import target")
	}
}
