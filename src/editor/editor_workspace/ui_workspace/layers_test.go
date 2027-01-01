package ui_workspace

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/localization"
)

func TestLayerPages(t *testing.T) {
	nodes := []*kui.Element{{Key: "root", Tag: "body"}}
	for i := range 1000 {
		nodes = append(nodes, &kui.Element{Key: fmt.Sprintf("card%d", i), Tag: "div", Parent: "root"})
	}
	state := layersState{folded: map[string]bool{}}
	rows, total := state.hierarchyPage(nodes, "card998")
	if total != 1001 || len(rows) > hierarchyPageSize || rows[len(rows)-2].node.Key != "card998" {
		t.Fatal(len(rows), total)
	}
	state.folded["root"] = true
	rows, total = state.hierarchyPage(nodes, "card998")
	if total != 1 || len(rows) != 1 || !rows[0].hasChildren {
		t.Fatal(rows, total)
	}
	state.query = "card998"
	rows, total = state.hierarchyPage(nodes, "")
	if total != 1 || rows[0].depth != 1 || rows[0].node.Key != "card998" {
		t.Fatal(rows, total)
	}
	state.query = "none"
	rows, total = state.hierarchyPage(nodes, "")
	if total != 0 || len(rows) > 0 {
		t.Fatal(rows, total)
	}
}

func TestLayerPresetsCompile(t *testing.T) {
	for _, preset := range layerPresets {
		t.Run(preset.name, func(t *testing.T) {
			source := strings.Replace(kui.Blank, "</body>", strings.ReplaceAll(preset.markup, "$", preset.key)+"</body>", 1)
			result, err := kui.Compile(source, nil, nil)
			if err != nil || len(result.Nodes) != 2 || result.Nodes[1].Key != preset.key {
				t.Fatal(result, err)
			}
		})
	}
}

func TestLayerExtractAndInstance(t *testing.T) {
	const screen = `<kui version="1"><prop name="Title" type="string" default="North"/>
<action name="selectItem"/><style>.item { color: white }</style>
<body key="root"><button key="item" class="item" onclick="selectItem">{Title}</button>
<slot key="footer" name="actions"/></body></kui>`
	parent, err := kui.Parse(screen)
	if err != nil {
		t.Fatal(err)
	}
	componentSource, n, err := extractedLayer(screen, "item")
	if err != nil {
		t.Fatal(err)
	}
	component, err := kui.Parse(componentSource)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(componentSource, "footer") || !strings.Contains(componentSource, `.item) { color: white }`) {
		t.Fatal(componentSource)
	}
	instance, err := layerInstance(parent, component, "item", "cardID")
	if err != nil {
		t.Fatal(err)
	}
	final := screen[:n.Start] + instance + screen[n.End:]
	result, err := kui.Compile(final, map[string]any{"Title": "Café"}, func(id string) (string, error) {
		if id != "cardID" {
			t.Fatal(id)
		}
		return componentSource, nil
	})
	if err != nil || !strings.Contains(result.HTML, `onclick="selectItem"`) || !strings.Contains(result.HTML, "Café") || result.Nodes[3].Source != "cardID" {
		t.Fatal(result, err)
	}
	if _, _, err := extractedLayer(screen, "root"); err == nil {
		t.Fatal("extracted screen as its own child")
	}
}
func TestExtractedStyleIsolation(t *testing.T) {
	const screen = `<kui version="1"><style src="base"></style><style>
	:root { --accent: red } body { margin: 0 }
	.card, .sibling { color: var(--accent) }
	@media (max-width: 640px) { .name:hover {color: gold} }
	@keyframes intro { from {opacity:0} }
	</style><body key="root"><div key="card" class="card"><span class="name" key="name">Text</span></div>
	<div key="sibling" class="sibling"></div></body></kui>`
	src, _, err := extractedLayer(screen, "card")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{":root", "margin", "sibling", "@keyframes"} {
		if strings.Contains(src, bad) {
			t.Fatal(src)
		}
	}
	for _, want := range []string{`src="base"`, ":where(.component-", ".card)", "@media (max-width: 640px)", ".name):hover"} {
		if !strings.Contains(src, want) {
			t.Fatal(src)
		}
	}
	if _, err := kui.Compile(src, nil, func(string) (string, error) { return ":root { --accent: red }", nil }); err != nil {
		t.Fatal(src, err)
	}
}
func TestLayerInstanceRequiredProps(t *testing.T) {
	component, err := kui.Parse(`<kui version="1"><prop name="mode" type="enum" values="wide slim"/><prop name="list" type="list"/><body key="root"></body></kui>`)
	if err != nil {
		t.Fatal(err)
	}
	parent, _ := kui.Parse(kui.Blank)
	if _, err := layerInstance(parent, component, "row", "card"); err == nil {
		t.Fatal("accepted missing list")
	}
	parent.Props = []kui.Prop{{Name: "list", Type: "list"}}
	instance, err := layerInstance(parent, component, "row", "card")
	if err != nil || instance != `<use key="row" src="card" mode="wide" list="{list}"></use>` {
		t.Fatal(instance, err)
	}
}
func TestLayerDataPaths(t *testing.T) {
	d := &kui.Document{Props: []kui.Prop{{Name: "items", Type: "list"}, {Name: "user", Type: "object"}}}
	paths := layerBindings(d, map[string]any{
		"items": []any{map[string]any{"id": float64(1), "active": true}, map[string]any{"ignore": "extra"}},
		"user":  map[string]any{"name": "Aya"},
	})
	if !slices.Equal(paths, []layerBinding{{"items", "list"}, {"item.active", "bool"}, {"item.id", "number"}, {"user", "object"}, {"user.name", "string"}}) {
		t.Fatal(paths)
	}
}

func TestLocalizedLayerHelp(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range m.Languages() {
		if err := m.SetLocale(locale.Tag); err != nil {
			t.Fatal(err)
		}
		help := m.Text("editor.studio.infoNameTheListToRenderThis")
		if !strings.Contains(help, "{item.name}") || strings.Contains(help, "{{") {
			t.Errorf("%s changed binding syntax: %q", locale.Tag, help)
		}
		field := layerBinding{path: "player.stats.health", kind: "number"}
		if got := field.help(m); !strings.Contains(got, field.path) {
			t.Errorf("%s lost field path: %q", locale.Tag, got)
		}
		for _, preset := range layerPresets {
			if got := preset.label(m); got == "" || strings.Contains(got, "editor.studio.") {
				t.Errorf("%s missing preset %s: %q", locale.Tag, preset.key, got)
			}
		}
	}
}
