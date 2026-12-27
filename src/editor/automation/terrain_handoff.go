package automation

import (
	"errors"
	"strings"

	"kaijuengine.com/automation/session"
	mt "kaijuengine.com/editor/mesh_terrain"
)

var terrainHandoffMethods = []method{
	table("terrain.inspector", session.Read, "kaiju.terrain.inspector() reads the active editor tool, uncommitted settings, selected indices, foliage candidates, trial status and inspector revision. Use this revision for set_tool and tool_action. Use {detail='source' or 'raster',offset=0,limit=128} to inspect an uncommitted mesh or image. Use terrain.current for accepted layers.", terrainHandoff),
	table("terrain.set_tool", session.Command, "kaiju.terrain.set_tool{revision=t.inspector().revision,tool='heightSculpt',settings={radius=4}} prepares editable controls without applying. Omit tool to patch current settings, or use layer and operation to load an existing entry. Select a weight output row with output. Indices start at 1. Select a saved tool preset by name with preset instead of tool. Use terrain.tools for fields. Use foliageMode and candidates for the Foliage palette. Run separately.", terrainHandoff),
	table("terrain.tool_action", session.Command, "kaiju.terrain.tool_action{revision=t.inspector().revision,action='preview'} operates the inspector. preview and apply append, previewUpdate and update edit a loaded operation, previewReplace and replace substitute a different tool. Inspect the visible trial before explicitly applying, updating or discarding it. Use addPreset with name and optional description to save the current tool. Use updatePreset with preset (old name), name and description to overwrite. buildLayer and buildOperation preview the stack through the selected row. muteOperation previews the whole stack without that operation. Toggle its bounds with buildBounds and return with discard. Use profileStack or profileSelection to populate terrain.inspector().stackProfile for all rows or rows intersecting the Stage selection. Page with profileNext and profilePrevious. Use clearProfile to dismiss. Use terrain.accept or discard for agent proposals.", terrainHandoff),
	table("terrain.trial", session.Read, "kaiju.terrain.trial() inspects an artist's uncommitted tool preview with terrain.inspect detail options. Leaves the current draft unchanged. Use terrain.review for an AI proposal.", terrainHandoff),
	table("terrain.show", session.Command, "kaiju.terrain.show{path='database/terrain/Ridge.terrain.json'} opens a saved editable source in the active Mesh Terrain workspace. Use {new=true,name='Ridge'} to start a blank document. Refuses unsaved changes, strokes and trials. Run separately. Use terrain.current() after opening.", terrainHandoff),
	table("terrain.preview", session.Command, "kaiju.terrain.preview{revision=d.revision} proposes a patched terrain.current draft in the live viewport for artist review. No save or history entry. Use capture target terrain, then terrain.review().", terrainHandoff),
	table("terrain.review", session.Read, "kaiju.terrain.review() inspects the pending proposal and its revision. Pass terrain.inspect detail options to compare its surface, topology or placements. terrain.current() still sees the accepted terrain.", terrainHandoff),
	table("terrain.accept", session.Command, "kaiju.terrain.accept{revision=kaiju.terrain.review().revision} accepts the reviewed proposal in one undo step. The artist can also accept it in the workspace. Save separately.", terrainHandoff),
	table("terrain.discard", session.Command, "kaiju.terrain.discard{revision=kaiju.terrain.review().revision} removes only an agent proposal. Leaves the artist's accepted source and history unchanged.", terrainHandoff),
	table("terrain.view", session.Read, "kaiju.terrain.view() reports the live camera, framing, display modes, mask channel, visible bounds and preview status.", terrainHandoff),
	table("terrain.set_view", session.Command, "kaiju.terrain.set_view{mode='Mask',channel='grass',frame=true} adjusts the live preview only. Use yaw and pitch in degrees, zoom in scene units, target, eye, relative orbit or pan. In Clusters mode, previewSimplify=true enables preview-only reduction with previewEdgeLength and previewMinVertices. Capture terrain separately.", terrainHandoff),
	table("terrain.pick", session.Read, "kaiju.terrain.pick{screen={320,180},channel='grass'} intersects the preview at a pixel from the top left. Omit screen for center or use origin and direction in terrain coordinates. Use point as center and hitFace as brush.hitFace.", terrainHandoff),
}

var terrainHandoffClasses = map[string][]luaField{
	"KaijuTerrainWorkspace":  {opt("allTools", "boolean"), opt("shortLabels", "boolean"), opt("hideExperimental", "boolean"), opt("acceptOnEscape", "boolean"), opt("acceptOnExit", "boolean"), opt("grid", "number")},
	"KaijuTerrainSetTool":    {field("revision", "string"), opt("tool", "string"), opt("preset", "string"), opt("inputPreset", "string"), opt("workspace", "KaijuTerrainWorkspace"), opt("layer", "integer"), opt("operation", "integer"), opt("point", "integer"), opt("output", "integer"), opt("settings", "table"), opt("species", "integer"), opt("pin", "integer"), opt("placement", "integer"), opt("vertex", "integer"), opt("face", "integer"), opt("sourceChannel", "string"), opt("sample", "integer"), opt("foliageMode", "'scatter'|'paint'|'single'|'select'|'lasso'|'move'|'reapply'|'erase'|'fill'|'deselect'"), opt("candidates", "integer[]")},
	"KaijuTerrainInspector":  {opt("detail", "'source'|'raster'"), opt("offset", "integer"), opt("limit", "integer")},
	"KaijuTerrainToolAction": {field("revision", "string"), field("action", "'preview'|'previewUpdate'|'previewReplace'|'buildLayer'|'buildOperation'|'buildBounds'|'muteOperation'|'profileStack'|'profileSelection'|'profilePrevious'|'profileNext'|'clearProfile'|'apply'|'update'|'replace'|'discard'|'addPreset'|'updatePreset'"), opt("preset", "string"), opt("name", "string"), opt("description", "string")},
	"KaijuTerrainShow":       {opt("path", "string"), opt("new", "boolean"), opt("name", "string")},
	"KaijuTerrainView": {opt("mode", "string"), opt("channel", "string"), opt("frame", "boolean"), opt("target", "number[]"), opt("eye", "number[]"), opt("yaw", "number"), opt("pitch", "number"), opt("zoom", "number"), opt("orbit", "number[]"), opt("pan", "number[]"), opt("previewSimplify", "boolean"), opt("previewEdgeLength", "number"), opt("previewMinVertices", "integer"),
		opt("selection", "KaijuTerrainSelection"), opt("diagnostics", "KaijuTerrainDiagnostics")},
	"KaijuTerrainDiagnostics": {opt("wireframe", "boolean"), opt("boundaryEdges", "boolean"), opt("bowtieVertices", "boolean"), opt("polygonBorders", "boolean"), opt("uvSeams", "boolean"), opt("uvBowties", "boolean"), opt("missingUVs", "boolean"), opt("normalSeams", "boolean"), opt("tangentSeams", "boolean"), opt("normalVectors", "boolean"), opt("tangentVectors", "boolean"), opt("drawHidden", "boolean"), opt("flatShading", "boolean"), opt("twoSided", "boolean"),
		opt("uvSet", "string"),
		opt("material", "'original'|'flatShaded'|'grey'|'transparent'|'tangentNormal'|'vertexColor'|'groupColor'|'checkerboard'|'override'"), opt("indices", "'none'|'vertex'|'triangle'|'group'|'edge'"),
		opt("normalLength", "number"), opt("tangentLength", "number"), opt("checkerDensity", "number"), opt("tint", "number[]"), opt("opacity", "number"), opt("override", "string")},
	"KaijuTerrainSelection": {opt("mode", "'object'|'face'|'vertex'|'edge'|'group'|'corner'|'border'"), opt("ids", "integer[]"), opt("action", "'replace'|'all'|'clear'|'invert'|'connected'|'invertConnected'|'expand'|'contract'|'add'|'remove'|'toggle'"), opt("drag", "'click'|'path'"), opt("frame", "'object'|'geometry'"), opt("gizmo", "'off'|'move'|'rotate'|'scale'"), opt("locked", "boolean"), opt("snap", "number")},
	"KaijuTerrainRay":       {opt("origin", "number[]"), opt("direction", "number[]"), opt("screen", "number[]"), opt("channel", "string"), opt("limit", "number")},
}

func terrainHandoff(b *batch, name string, a Args) (any, error) {
	switch name {
	case "terrain.pick", "terrain.view", "terrain.inspector":
		if name == "terrain.view" && len(a) != 0 {
			return nil, errors.New(name + " takes no options")
		}
		return b.a.Invoke(b.ctx, name, a)
	case "terrain.current", "terrain.review", "terrain.trial":
		for key := range a {
			if strings.EqualFold(key, "path") {
				return nil, errors.New("use terrain.inspect to read a saved path")
			}
		}
		v, err := b.a.Invoke(b.ctx, name, nil)
		if err != nil {
			return nil, err
		}
		s, ok := v.(*mt.Session)
		if !ok || s == nil {
			return nil, errors.New("no Mesh Terrain snapshot available")
		}
		snapshot := terrainDraft{s: s}
		out, err := snapshot.inspect(nil, a)
		if err == nil && name == "terrain.current" {
			// Only the accepted document can become the base of a new edit.
			snapshot.liveBase = out["revision"].(string)
			b.terrain = snapshot
		}
		return out, err
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	switch name {
	case "terrain.set_tool", "terrain.tool_action":
		if rev, _ := a["revision"].(string); rev == "" {
			return nil, errors.New("provide the revision from terrain.inspector")
		}
		if name == "terrain.tool_action" {
			if action, _ := a["action"].(string); action == "addPreset" || action == "updatePreset" {
				var p struct{ Revision, Action, Name, Description, Preset string }
				if err := materialDecode(a, &p); err != nil {
					return nil, err
				}
				if p.Name == "" || (p.Action == "updatePreset") != (p.Preset != "") {
					return nil, errors.New("provide name, plus preset for updatePreset")
				}
			} else if action == "" || len(a) != 2 {
				return nil, errors.New("provide an inspector action and revision")
			}
		} else {
			var input TerrainToolInput
			if err := materialDecode(a, &input); err != nil {
				return nil, err
			}
			a = Args{"input": input}
		}
	case "terrain.show":
		var o struct {
			Path, Name string
			New        bool
		}
		if err := materialDecode(a, &o); err != nil {
			return nil, err
		}
		if o.New == (o.Path != "") || (!o.New && o.Name != "") || (o.Name != "" && strings.TrimSpace(o.Name) == "") {
			return nil, errors.New("specify a saved path or new=true with an optional name")
		}
		a = Args{"path": o.Path, "new": o.New, "name": o.Name}
	case "terrain.preview", "terrain.accept", "terrain.discard":
		rev, _ := a["revision"].(string)
		if rev == "" || len(a) != 1 {
			return nil, errors.New("expected a revision")
		}
		if name == "terrain.preview" {
			t := b.terrain
			if t.liveBase == "" || t.s == nil || TerrainRevision(t.s) != rev {
				return nil, errors.New("preview requires the latest revision from a terrain.current draft")
			}
			a = Args{"base": t.liveBase, "draft": t.s}
		}
	}
	// As with terrain.apply, don't change a visible workspace if the
	// rest of the Lua request fails or is cancelled.
	b.action, b.params = name, a
	return true, nil
}

// Optional indices distinguish "keep my selection" from an invalid zero.
type TerrainToolInput struct {
	InputPreset                                      string
	Workspace                                        Args
	Preset                                           string
	SourceChannel                                    string
	Vertex, Face, Sample, Output                     *int
	Revision, Tool, FoliageMode                      string
	Layer, Operation, Point, Species, Pin, Placement *int
	Settings                                         Args
	Candidates                                       []uint64
}
