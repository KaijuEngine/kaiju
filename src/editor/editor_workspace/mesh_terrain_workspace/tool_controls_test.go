package mesh_terrain_workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/automation"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

// Keep the real Lua and MCP codecs, tool discovery and revision checks. The
// adapter bridges the isolated UI host directly instead of running a window.
type inspectorAdapter struct {
	*automation.Offline
	w *Workspace
}

// Use each advertised template on a visible, evaluated mesh. A second
// request must see the artist's update, including all untouched settings.
func TestInspectorMCPAllTools(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "8")
	submit("opSize0", "32")
	submit("opSize2", "32")
	click("apply")
	inspectorRun(t, h, `local s=t.current()
local r=t.patch{revision=s.revision,edits={{op="tool",tool="attribute",channel="Grass",value=.5}}}
t.apply{revision=r.revision}`)
	base, err := w.TerrainSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range terrain.Tools() {
		t.Run(entry.ID, func(t *testing.T) {
			w.replace(base.Clone())
			inspectorRun(t, h, fmt.Sprintf(`local s=t.current()
local edit=t.tools{tool=%q}.template
edit.label="From MCP"
if edit.tool=="heightmap" or edit.tool=="texture" then
 edit.raster={width=2,height=2,values={0,1,0,1}}
elseif edit.tool=="convert" or edit.tool=="mesh" then
 edit.source={positions={{-2,1,-1},{0,1,2},{2,1,-1}},indices={0,1,2}}
elseif edit.tool=="spline" or edit.tool=="splineRemesh" or edit.tool=="drawSpline" or edit.tool=="water" then
 edit.points={{-3,1,-3},{3,1,3}}
end
local r=t.patch{revision=s.revision,edits={edit}}
t.apply{revision=r.revision}`, entry.ID))
			click("loadOperation")
			before := w.session.Layer(w.session.Active).Operations[1]
			if before.Tool != entry.ID || !reflect.DeepEqual(before, w.op) || w.el("opLabel").UI.ToInput().Text() != "From MCP" {
				t.Fatalf("loaded %s instead of the advertised %s operation", w.op.Tool, entry.ID)
			}
			verifyInspectorFields(t, w)
			submit("opLabel", "Artist "+entry.ID)
			// Exercise a meaningful edit with this operation still enabled.
			// The second pass below covers the rest of the inspector.
			before.Label = "Artist " + entry.ID
			switch {
			case entry.ID == "water":
				submit("opWaterWidth", "6")
				before.WaterWidth = 6
			case !w.el("rowopStrength").HasClass("hidden"):
				submit("opStrength", "0.625")
				before.Strength = .625
			case !w.el("rowopSize").HasClass("hidden") && entry.ID != "boolean":
				submit("opSize0", "12")
				before.Size[0] = 12
			case !w.el("rowopDelta").HasClass("hidden"):
				submit("opDelta0", "4")
				before.Delta[0] = 4
			case entry.ID == "split" || entry.ID == "boolean" || entry.ID == "remesh" || entry.ID == "splineRemesh":
				submit("opRadius", "4")
				before.Radius = 4
			case entry.ID == "editAttributes":
				w.el("opMode").UI.ToSelect().PickOptionByLabel("section")
				before.Mode = "section"
			case entry.ID == "merge":
				w.el("opMode").UI.ToSelect().PickOptionByLabel("weld")
				before.Mode = "weld"
			case entry.ID == "resection":
				submit("opSectionsX", "3")
				before.SectionsX = 3
			case entry.ID == "pivot":
				submit("opCenter2", "2")
				before.Center[2] = 2
			case !w.el("rowopValue").HasClass("hidden"):
				submit("opValue", "0.25")
				before.Value = .25
			default:
				t.Fatal("missing live edit")
			}
			click("updateOperation")
			if !reflect.DeepEqual(before, w.session.Layer(w.session.Active).Operations[1]) {
				t.Fatal("artist update lost a setting or an embedded source", w.el("status").InnerLabel().Text())
			}
			checkInspectorReadback(t, h, before)
			exerciseToolControls(t, w, h, click, submit)
		})
	}
}

func verifyInspectorFields(t *testing.T, w *Workspace) {
	t.Helper()
	visible := terrain.VisibleToolControls(w.op)
	for _, id := range []string{"source", "raster", "points", "outputs"} {
		if w.el(id+"Panel").HasClass("hidden") == slices.Contains(visible, id) {
			t.Fatalf("incorrect %s panel visibility for %s", id, w.op.Mode)
		}
	}
	for _, f := range toolFields {
		hidden := w.el("row" + f.ID).HasClass("hidden")
		if hidden == slices.Contains(visible, f.ID) {
			t.Fatalf("incorrect %s visibility for %s", f.ID, w.op.Mode)
		}
		if hidden {
			continue
		}
		v := fieldValue(&w.op, f.ID)
		for i := range max(1, len(f.Axes())) {
			id, value := f.ID, v
			if len(f.Axes()) > 0 {
				id += strconv.Itoa(i)
				value = v.Index(i)
			}
			control := w.el(id).UI
			want := fieldText(value)
			var got string
			switch f.Kind {
			case "select":
				got = control.ToSelect().Value()
				if want == "" {
					want = choices(w.op.Tool, id)[0]
				}
			case "check":
				got = strconv.FormatBool(control.ToCheckbox().IsChecked())
			default:
				got = control.ToInput().Text()
			}
			if got != want {
				t.Fatalf("%s shows %q, want %q", id, got, want)
			}
		}
	}
}

// Exercise bindings separately from geometry. Disable the evaluated
// operation while switching between incompatible inputs (for example a
// source mesh and a primitive cutter) and retain the artist's hidden flag.
func exerciseToolControls(t *testing.T, w *Workspace, h mcp.Handler, click func(string), submit func(string, string)) {
	t.Helper()
	if err := w.operationAction("hide"); err != nil {
		t.Fatal(err)
	}
	click("loadOperation")
	all := terrain.ToolControls(w.op.Tool)
	seen := map[string]bool{}
	editVisible := func() {
		t.Helper()
		verifyInspectorFields(t, w)
		for _, f := range toolFields {
			if seen[f.ID] || f.Kind == "select" || w.el("row"+f.ID).HasClass("hidden") {
				continue
			}
			// Change a driver only after its dependent settings are exercised.
			if f.ID == "opSkipRotation" && !seen["opRotation"] || f.ID == "opWeldEdges" && !seen["opValue"] {
				continue
			}
			if f.ID == "opAlignNormal" && w.op.AlignNormal && !seen["opNormal"] {
				continue
			}
			if f.ID == "opChannel" || f.ID == "opSize" && w.op.Tool == "boolean" {
				continue
			}
			editInspectorValue(t, w, f, submit)
			seen[f.ID] = true
		}
		verifyInspectorFields(t, w)
	}
	cycleChoices := func() {
		t.Helper()
		for _, f := range toolFields {
			if f.Kind != "select" || w.el("row"+f.ID).HasClass("hidden") {
				continue
			}
			picker := w.el(f.ID).UI.ToSelect()
			options := choices(w.op.Tool, f.ID)
			for j := range options {
				value := options[(j+1)%len(options)]
				picker.PickOptionByLabel(value)
				if fieldValue(&w.op, f.ID).String() != value {
					t.Fatalf("failed to set %s to %s", f.ID, value)
				}
				editVisible()
			}
			seen[f.ID] = true
		}
	}
	editVisible()
	cycleChoices()
	switch w.op.Tool {
	case "vertexPaint":
		w.el("opMode").UI.ToSelect().PickOptionByLabel("swapChannels")
		for _, id := range []string{"brushSourceComponent", "brushTargetComponent"} {
			if w.el("row" + id).HasClass("hidden") {
				t.Fatalf("missing swap control %s", id)
			}
			w.el(id).UI.ToSelect().PickOptionByLabel("b")
			seen[id] = true
		}
		w.el("opMode").UI.ToSelect().PickOptionByLabel("copyWeight")
	case "attribute":
		w.el("brushAction").UI.ToSelect().PickOptionByLabel("unpack")
		w.el("brushSourceComponent").UI.ToSelect().PickOptionByLabel("a")
		seen["brushSourceComponent"] = true
		w.el("brushAction").UI.ToSelect().PickOptionByLabel("fill")
	case "pattern":
		choose := func(field, value string) {
			w.el(field).UI.ToSelect().PickOptionByLabel(value)
			seen[field] = true
			editVisible()
		}
		choose("opPatternSpacing", "delta")
		choose("opMode", "grid")
		choose("opMode", "linear")
		choose("opPatternSpacing", "count")
		choose("opPatternElements", "random")
		choose("opPatternAxis", "z")
		choose("opPatternOutput", "combined")
		choose("opMode", "grid")
		choose("opPatternPlane", "xy")
		choose("opPatternRowSpacing", "step")
		choose("opMode", "radial")
	case "split":
		submit("opRadius", "0")
	case "resection":
		for _, key := range []string{"opSectionsX", "opSectionsY", "opSectionsZ", "opMaxTriangles"} {
			submit(key, "0")
		}
	case "boolean":
		w.el("opMode").UI.ToSelect().PickOptionByLabel("subtract")
		w.el("opEmbedding").UI.ToSelect().PickOptionByLabel("inside")
		seen["opEmbedding"] = true
		submit("opSize0", "2")
		submit("opSize1", "3")
		submit("opSize2", "4")
		seen["opSize"] = true
	case "texture":
		submit("opIterations", "0")
	}
	editVisible()
	if slices.Contains(all, "outputs") {
		click("modifierAddOutput")
		submit("outputChannel", "Secondary")
		submit("outputSource", "constant")
		submit("outputValue", "0.75")
		submit("outputOpacity", "0.5")
		w.el("outputBlend").UI.ToSelect().PickOptionByLabel("max")
		if len(w.op.Outputs) != 1 || w.op.Outputs[0].Channel != "Secondary" || w.op.Outputs[0].Opacity == nil || *w.op.Outputs[0].Opacity != .5 || w.op.Outputs[0].Blend != "max" {
			t.Fatal("modifier output settings lost")
		}
		seen["outputs"] = true
	}
	if slices.Contains(all, "opChannel") {
		submit("opChannel", "Snow")
		if w.op.Channel != "Snow" {
			t.Fatal("channel edit lost")
		}
		seen["opChannel"] = true
		editVisible()
	}
	if slices.Contains(all, "points") {
		if w.op.Tool == "patch" || w.op.Tool == "texture" || w.op.Tool == "mesh" {
			w.el("opMode").UI.ToSelect().PickOptionByLabel("instances")
			if opts := choices(w.op.Tool, "opInstanceMode"); len(opts) > 0 {
				for _, opt := range opts {
					w.el("opInstanceMode").UI.ToSelect().PickOptionByLabel(opt)
					if w.op.InstanceMode != opt {
						t.Fatalf("failed to set instance mode %s", opt)
					}
				}
				seen["opInstanceMode"] = true
			}
		}
		if w.op.Tool == "water" {
			submit("opPathLabel", "")
		}
		if w.op.Tool == "vertexPaint" {
			w.el("opMode").UI.ToSelect().PickOptionByLabel("brush")
		}
		if w.el("pointsPanel").HasClass("hidden") {
			t.Fatal("points not editable")
		}
		click("pointAdd")
		submit("point0", "2.5")
		if w.op.Points[w.pointIndex].X() != 2.5 {
			t.Fatal("point edit lost")
		}
		seen["points"] = true
		editVisible()
	}
	if slices.Contains(all, "raster") {
		if w.el("rasterPanel").HasClass("hidden") {
			t.Fatal("raster not editable")
		}
		w.op.Raster = &terrain.Raster{Width: 2, Height: 2, Values: []matrix.Float{0, .25, .5, 1}}
		w.showTool()
		seen["raster"] = true
	}
	if slices.Contains(all, "source") {
		if w.el("sourcePanel").HasClass("hidden") {
			t.Fatal("source not editable")
		}
		if w.op.Source != nil {
			w.asset("source", true)
			editVisible()
			cycleChoices()
		}
		source, err := terrain.Grid(2, 2, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		source.Weights = map[string][]matrix.Float{"Path": {0, .25, .5, 1}}
		w.op.Source = &source
		w.showTool()
		editVisible()
		cycleChoices()
		seen["source"] = true
	}
	for _, id := range all {
		if !seen[id] {
			t.Errorf("unreachable control %s", id)
		}
	}
	want := w.op
	want.Hidden = true
	click("updateOperation")
	if !reflect.DeepEqual(w.session.Layer(w.session.Active).Operations[1], want) {
		t.Fatalf("inspector update failed: %s", w.el("status").InnerLabel().Text())
	}
	click("loadOperation")
	verifyInspectorFields(t, w)
	checkInspectorReadback(t, h, want)
}

func checkInspectorReadback(t *testing.T, h mcp.Handler, want terrain.Operation) {
	t.Helper()
	// Embedded sources use detail pages rather than the operation list.
	r := inspectorRun(t, h, `local d=t.current()
local layer=d.layers[d.active]
local op=layer.operations[2]
for _,s in ipairs(layer.sources or {}) do
 if s.source then assert(t.inspect{detail="source",index=2}.detail.vertices[1]) end
 if s.raster then assert(t.inspect{detail="raster",index=2}.detail.values[1]) end
end
return op`)
	raw, err := json.Marshal(r.Data.(automation.Args)["value"])
	if err != nil {
		t.Fatal(err)
	}
	want.Source, want.Raster = nil, nil
	var op terrain.Operation
	if err = json.Unmarshal(raw, &op); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(op, want) {
		t.Fatalf("edited settings lost on readback: %s, want %+v", raw, want)
	}
}

func TestInspectorBrushSwitch(t *testing.T) {
	w, click, _ := inspectorControls(t)
	w.op = terrain.Operation{Tool: "paint", Mode: "fill", Strength: .5, Mask: "Stone", Brush: terrain.BrushOptions{InvertMask: true}}
	click("tabSculpt")
	if w.op.Radius <= 0 || w.op.Falloff <= 0 || w.op.Mask != "Stone" || !w.op.Brush.InvertMask {
		t.Fatal("whole-region paint did not preserve mask settings and a usable brush radius")
	}
	w.op = terrain.Operation{Tool: "attribute", Channel: "Grass"}
	click("tabSculpt")
	if w.op.Radius <= 0 || w.op.Strength <= 0 {
		t.Fatal("non-brush attribute settings replaced the brush defaults")
	}
}

func editInspectorValue(t *testing.T, w *Workspace, f field, submit func(string, string)) {
	t.Helper()
	for i := range max(1, len(f.Axes())) {
		id := f.ID
		v := fieldValue(&w.op, id)
		if len(f.Axes()) > 0 {
			id += strconv.Itoa(i)
			v = v.Index(i)
		}
		value := "0.375"
		switch v.Kind() {
		case reflect.Int:
			value = "3"
		case reflect.Pointer:
			if v.Type().Elem().Kind() == reflect.Array {
				value = "1 2 3"
			}
		case reflect.String:
			value = "Rock"
			if id == "brushChannels" {
				value = "rg"
			}
		case reflect.Bool:
			value = strconv.FormatBool(!v.Bool())
			control := w.el(id).UI
			control.ToCheckbox().SetCheckedWithoutEvent(!v.Bool())
			control.ExecuteEvent(ui.EventTypeChange)
		}
		if v.Kind() != reflect.Bool {
			submit(id, value)
		}
		if got := fieldText(v); got != value {
			t.Fatalf("editing %s produced %q, want %q", id, got, value)
		}
	}
}

func (a inspectorAdapter) Invoke(ctx context.Context, name string, args automation.Args) (any, error) {
	switch name {
	case "terrain.view":
		return a.w.TerrainView()
	case "terrain.set_view":
		return a.w.SetTerrainView(args)
	case "terrain.pick":
		return a.w.PickTerrain(args)
	case "terrain.current":
		return a.w.TerrainSnapshot()
	case "terrain.trial":
		return a.w.TerrainTrial()
	case "terrain.inspector":
		return a.w.InspectTerrainTool(args)
	case "terrain.set_tool":
		if err := a.w.SetTerrainTool(args["input"].(automation.TerrainToolInput)); err != nil {
			return nil, err
		}
		return a.w.TerrainInspector(), nil
	case "terrain.tool_action":
		if err := a.w.TerrainToolCommand(args); err != nil {
			return nil, err
		}
		return a.w.TerrainInspector(), nil
	case "terrain.apply":
		if args["base"] != automation.TerrainRevision(a.w.session) {
			return nil, errors.New("terrain changed during script")
		}
		return true, a.w.ApplyTerrain(args["draft"].(*terrain.Session))
	}
	return a.Offline.Invoke(ctx, name, args)
}

func inspectorMCP(w *Workspace) mcp.Handler {
	d := &automation.Document{Stage: stages.Stage{Id: "stage"}, Name: "Main", Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
	a := inspectorAdapter{&automation.Offline{Current: d}, w}
	return automation.Session("editor", a, automation.Permissions{}).Handler()
}

func inspectorRun(t *testing.T, h mcp.Handler, script string) mcp.Result {
	t.Helper()
	raw, err := json.Marshal(automation.Args{"script": "local t=kaiju.terrain\n" + script})
	if err != nil {
		t.Fatal(err)
	}
	result, err := h(t.Context(), "execute", raw)
	if err != nil {
		t.Fatalf("%s: %v", script, err)
	}
	return result
}
