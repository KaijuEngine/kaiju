package stage_workspace

import (
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"weak"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type propertyEditor struct {
	editor_workspace.WorkspaceEditorInterface
	history memento.History
}

func (e *propertyEditor) History() *memento.History { return &e.history }

func TestShaderPropertyInspector(t *testing.T) {
	asset := rendering.ShaderData{
		Name: "custom", LayoutVersion: rendering.ShaderLayoutVersion, PropertyVersion: rendering.ShaderPropertyVersion,
		LayoutGroups: []rendering.ShaderLayoutGroup{{Type: "Vertex", Layouts: []rendering.ShaderLayout{
			{Location: 12, Source: "in", Type: "vec4", Binding: -1},
			{Location: 13, Source: "in", Type: "float", Binding: -1},
			{Location: 14, Source: "in", Type: "uint", Binding: -1},
			{Location: 15, Source: "in", Type: "vec3", Binding: -1},
		}}},
		Properties: []rendering.ShaderProperty{
			{ID: "loc12", Location: 12, Type: "vec4", Color: true, Label: "Tint", Active: true, Visible: true, Default: []float64{1, 1, 1, 1}},
			{ID: "loc13", Location: 13, Type: "float", Label: "Intensity", Active: true, Visible: true, Default: []float64{1}},
			{ID: "loc14", Location: 14, Type: "uint", Label: "Hidden", Active: true, Default: []float64{3}},
			{ID: "loc15", Location: 15, Type: "vec3", Label: "Warp", Visible: true, Active: true, Default: []float64{1, 2, 3}},
		},
	}
	if err := asset.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	shader := rendering.NewShader(asset.Compile())
	draw, ok := editor_stage_manager.NewMaterialDraw(shader).(*rendering.PropertyDrawInstance)
	if !ok {
		t.Fatal("material did not create a custom draw")
	}
	host := engine.NewHost("Shader inspector", nil, assets.NewMockDB(nil))
	host.Window = windowing.NewHeadless(1024, 768)
	host.UIUpdater, host.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	manager := &ui.Manager{}
	manager.Init(host)
	editor := &propertyEditor{}
	editor.history.Initialize(10)
	workspace := &StageWorkspace{ed: editor}
	defer runtime.KeepAlive(workspace)
	dui := &workspace.detailsUI
	dui.workspace = weak.Make(workspace)
	dui.pinned = &editor_stage_manager.StageEntity{}
	dui.pinned.StageData.ShaderData = draw
	dui.propertyDraw = draw
	dui.propertyRevision = draw.PropertyRevision()
	dui.TargetedElementValueReload = make(map[reflect.Value]func())
	raw, err := os.ReadFile("../../editor_embedded_content/editor_content/editor/ui/workspace/stage_workspace_details.go.html")
	if err != nil {
		t.Fatal(err)
	}
	const start = `<div id="shaderInstanceData"`
	_, body, ok := strings.Cut(string(raw), start)
	if !ok {
		t.Fatal("missing shader area")
	}
	body, _, _ = strings.Cut(body, `<div id="detailsEntityDataTable"`)
	html := `<!DOCTYPE html><html data-kaiju-trim-indent><body>` + start + body + "</body></html>"
	dui.doc = markup.DocumentFromHTMLString(manager, html, "", nil, dui.setupFuncs(), nil)
	dui.shaderInstanceDataTemplate, _ = dui.doc.GetElementById("shaderInstanceDataTemplate")
	dui.shaderInstanceDataTemplate.UI.Hide()
	dui.createPropertyEntry(draw)
	list, _ := dui.doc.GetElementById("shaderInstanceDataList")
	rows := list.Children[1].Children[1].Children
	if len(rows) != 3 || rows[1].Children[0].InnerLabel().Text() != "Intensity" || rows[2].Attribute("data-property") != "loc15" {
		t.Fatalf("incorrect property rows, got %d", len(rows))
	}
	for _, row := range rows {
		if !strings.Contains(row.Attribute("title"), row.Children[0].InnerLabel().Text()) {
			t.Errorf("missing shader help for %s", row.Attribute("data-property"))
		}
	}
	color := rows[0].Children[6].Children[0]
	setColorField(color, matrix.ColorRed())
	dui.changeShaderData(color)
	if got, _ := draw.Property("loc12"); got != matrix.ColorRed() {
		t.Fatalf("color edit failed: %v", got)
	}
	input := rows[1].Children[1].Children[0].UI
	input.ToInput().SetTextWithoutEvent("1.0")
	input.ExecuteEvent(ui.EventTypeChange)
	if draw.PropertyOverridden("loc13") {
		t.Fatal("formatting an inherited value created an override")
	}
	input.ToInput().SetTextWithoutEvent("0.125")
	input.ExecuteEvent(ui.EventTypeChange)
	if value, _ := draw.Property("loc13"); value != float32(0.125) {
		t.Fatalf("scalar edit failed: %v", value)
	}
	y := rows[2].Children[4].Children[1].UI
	y.ToInput().SetTextWithoutEvent("-")
	y.ExecuteEvent(ui.EventTypeChange)
	y.ExecuteEvent(ui.EventTypeBlur)
	if y.ToInput().Text() != "2" {
		t.Fatal("invalid number replaced the last valid value")
	}
	y.ToInput().SetTextWithoutEvent("-2.5")
	y.ExecuteEvent(ui.EventTypeChange)
	if value, _ := draw.Property("loc15"); value != (matrix.Vec3{1, -2.5, 3}) {
		t.Fatalf("vector edit failed: %v", value)
	}
	editor.history.Undo()
	editor.history.Undo()
	if y.ToInput().Text() != "2" || input.ToInput().Text() != "1" {
		t.Fatal("undo failed to refresh the inspector")
	}
	if draw.PropertyOverridden("loc13") || draw.PropertyOverridden("loc15") {
		t.Fatal("undo did not resume inheritance")
	}
	editor.history.Redo()
	if input.ToInput().Text() != "0.125" || !draw.PropertyOverridden("loc13") {
		t.Fatal("redo failed to refresh the inspector")
	}
	asset.Properties[1].Label = "Brightness"
	asset.Properties[1].Default[0] = 2
	asset.Properties[2].Visible = true
	asset.Properties[3].Active = false
	asset.LayoutGroups[0].Layouts = asset.LayoutGroups[0].Layouts[:3]
	shader.Reload(asset.Compile())
	if draw.PropertyRevision() == dui.propertyRevision {
		t.Fatal("live draw did not receive the new schema")
	}
	dui.propertyRevision = draw.PropertyRevision()
	dui.doc.RemoveElementWithoutApplyStyles(list.Children[1])
	dui.createPropertyEntry(draw)
	rows = list.Children[1].Children[1].Children
	if len(rows) != 3 || rows[1].Children[0].InnerLabel().Text() != "Brightness" ||
		rows[1].Children[1].Children[0].UI.ToInput().Text() != "0.125" || rows[2].Attribute("data-property") != "loc14" {
		t.Fatal("inspector lost values or exposed an inactive field after recompile")
	}
	editor.history.Undo()
	if draw.PropertyOverridden("loc13") || rows[1].Children[1].Children[0].UI.ToInput().Text() != "2" {
		t.Fatal("undo pinned an obsolete value after reload")
	}
	count := rows[2].Children[1].Children[0].UI
	count.ToInput().SetTextWithoutEvent("-1")
	count.ExecuteEvent(ui.EventTypeChange)
	if value, _ := draw.Property("loc14"); value != uint32(3) {
		t.Fatalf("invalid unsigned edit was applied: %v", value)
	}
	count.ToInput().SetTextWithoutEvent("4294967295")
	count.ExecuteEvent(ui.EventTypeChange)
	if value, _ := draw.Property("loc14"); value != uint32(4294967295) {
		t.Fatalf("valid unsigned edit was lost: %v", value)
	}
}
