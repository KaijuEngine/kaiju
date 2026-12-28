package automation

import (
	"errors"
	"maps"
	"strings"

	"kaijuengine.com/automation/session"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

var terrainHandoffMethods = []method{
	table("terrain.inspector", session.Read, "kaiju.terrain.inspector() reads the active editor tool, uncommitted settings, selected indices, foliage candidates, trial status and inspector revision. Use this revision for set_tool and tool_action. Use {detail='source' or 'raster',offset=0,limit=128} to inspect an uncommitted mesh or image. Use detail='pcg' for staged PCG points and .pcg for the active row. Use terrain.current for accepted layers.", terrainHandoff),
	table("terrain.set_tool", session.Command, "kaiju.terrain.set_tool{revision=t.inspector().revision,tool='heightSculpt',settings={radius=4}} prepares editable controls without applying. Omit tool to patch current settings, or use layer and operation to load an existing entry. Select a weight output row with output. Indices start at 1. Select a saved tool preset by name with preset instead of tool. Use terrain.tools for fields. Use foliageMode and candidates for the Foliage palette. Send pcg alone with revision to edit the PCG points panel. Example pcg={action='query',label='Rock',min={-1,-1,-1},max={1,1,1},channels={'Rock'},subpriority=10}, then pcg={index=1,position={0,2,0},channel='Rock',weight=.8}. Use action='load' for an existing group, 'queryLayer' or 'queryFinal' for other checkpoints, 'add' or 'remove' for spawn points, 'reset' to clear the draft. Run separately.", terrainHandoff),
	table("terrain.tool_action", session.Command, "kaiju.terrain.tool_action{revision=t.inspector().revision,action='preview'} operates the inspector. relaunch returns to the last committed operation or brush on this revision. shapeDocument creates an independent editable terrain from the active shape on a clean document. preview and apply append, previewUpdate and update edit a loaded operation, previewReplace and replace substitute a different tool. Inspect the visible trial before explicitly applying, updating or discarding it. Use addPreset with name and optional description to save the current tool. Use updatePreset with preset (old name), name and description to overwrite. buildLayer and buildOperation preview the stack through the selected row. muteOperation previews the whole stack without that operation. Toggle its bounds with buildBounds and return with discard. Use profileStack or profileSelection to populate terrain.inspector().stackProfile for all rows or rows intersecting the Stage selection. Page with profileNext and profilePrevious. Use clearProfile to dismiss. Use previewStroke with samples={{origin={0,10,0},direction={0,-1,0},pressure=.8}} or pixel samples={{screen={100,100},dt=.016,shift=true}} to replay one brush drag as a proposal. Review and explicitly accept or discard it. Use writePoints to commit the complete queried batch, spawnPoints with the active Patch, Texture or Mesh settings, or clearGroup to remove the named group. Use terrain.accept or discard for agent proposals.", terrainHandoff),
	table("terrain.trial", session.Read, "kaiju.terrain.trial() inspects an artist's uncommitted tool preview with terrain.inspect detail options. Leaves the current draft unchanged. Use terrain.review for an AI proposal.", terrainHandoff),
	table("terrain.show", session.Command, "kaiju.terrain.show{path='Content/Terrains/Ridge.terrain'} opens a saved source in the active Terrain tab. Use assetId instead of path to follow folder moves. Use {new=true,name='Ridge'} to start a blank document. Refuses unsaved changes, strokes and trials. Run separately. Use terrain.current() after opening.", terrainHandoff),
	table("terrain.preview", session.Command, "kaiju.terrain.preview{revision=d.revision} proposes a patched terrain.current draft in the live viewport for artist review. No save or history entry. Use capture target terrain, then terrain.review().", terrainHandoff),
	table("terrain.review", session.Read, "kaiju.terrain.review() inspects the pending proposal and its revision. Pass terrain.inspect detail options to compare its surface, topology or placements. terrain.current() still sees the accepted terrain.", terrainHandoff),
	table("terrain.accept", session.Command, "kaiju.terrain.accept{revision=kaiju.terrain.review().revision} accepts the reviewed proposal in one undo step. The artist can also accept it in the workspace. Save separately.", terrainHandoff),
	table("terrain.discard", session.Command, "kaiju.terrain.discard{revision=kaiju.terrain.review().revision} removes only an agent proposal. Leaves the artist's accepted source and history unchanged.", terrainHandoff),
	table("terrain.view", session.Read, "kaiju.terrain.view() reports the live camera, framing, display modes, mask channel, visible bounds and preview status. rvtTargets lists four terrain slots followed by unique foliage outputs. rvtTarget is the selected one-based slot or zero when unconfigured. foliageMainPass and rvtFoliageWriters count placements in the current region eligible for Shaded and the selected projection.", terrainHandoff),
	table("terrain.set_view", session.Command, "kaiju.terrain.set_view{mode='Mask',channel='grass',frame=true} adjusts the live preview only. Use region={min={-5,-2,-5},max={5,2,5}} and/or region.section to limit preview draws and hits. Clear with region={clear=true}. Edits retain their full reach. Use yaw and pitch in degrees, zoom in scene units, target, eye, relative orbit or pan. In Clusters mode, previewSimplify=true enables preview-only reduction with previewEdgeLength and previewMinVertices. Set mode='RVT' and optional rvtTarget to a populated slot in terrain.view().rvtTargets to inspect that projection. Check terrain.view().rvt and capture terrain separately.", terrainHandoff),
	table("terrain.pick", session.Read, "kaiju.terrain.pick{screen={320,180},channel='grass'} intersects the preview at a pixel from the top left. Omit screen for center or use origin and direction in terrain coordinates. Use point as center and hitFace as brush.hitFace.", terrainHandoff),
}

var terrainHandoffClasses = map[string][]luaField{
	"KaijuTerrainWorkspace":  {opt("allTools", "boolean"), opt("shortLabels", "boolean"), opt("hideExperimental", "boolean"), opt("acceptOnEscape", "boolean"), opt("acceptOnExit", "boolean"), opt("grid", "number")},
	"KaijuTerrainPCG":        {opt("action", "'query'|'queryLayer'|'queryFinal'|'load'|'add'|'remove'|'reset'|'dropWeight'|'inherit'"), opt("label", "string"), opt("subpriority", "integer"), opt("min", "number[]"), opt("max", "number[]"), opt("channels", "string[]"), opt("strength", "number"), opt("index", "integer"), opt("position", "number[]"), opt("rotation", "number[]"), opt("scale", "number[]"), opt("channel", "string"), opt("weight", "number"), opt("offset", "number[]"), opt("all", "boolean")},
	"KaijuTerrainSetTool":    {field("revision", "string"), opt("pcg", "KaijuTerrainPCG"), opt("tool", "string"), opt("preset", "string"), opt("inputPreset", "string"), opt("workspace", "KaijuTerrainWorkspace"), opt("layer", "integer"), opt("operation", "integer"), opt("point", "integer"), opt("output", "integer"), opt("settings", "table"), opt("species", "integer"), opt("pin", "integer"), opt("placement", "integer"), opt("vertex", "integer"), opt("face", "integer"), opt("sourceChannel", "string"), opt("sample", "integer"), opt("foliageMode", "'scatter'|'paint'|'single'|'select'|'lasso'|'move'|'reapply'|'erase'|'fill'|'deselect'"), opt("candidates", "integer[]")},
	"KaijuTerrainInspector":  {opt("detail", "'source'|'raster'|'pcg'"), opt("offset", "integer"), opt("limit", "integer")},
	"KaijuTerrainPointer":    {opt("origin", "number[]"), opt("direction", "number[]"), opt("screen", "number[]"), opt("dt", "number"), opt("pressure", "number"), opt("ctrl", "boolean"), opt("shift", "boolean")},
	"KaijuTerrainToolAction": {field("revision", "string"), opt("samples", "KaijuTerrainPointer[]"), field("action", "'previewStroke'|'writePoints'|'spawnPoints'|'clearGroup'|'relaunch'|'shapeDocument'|'preview'|'previewUpdate'|'previewReplace'|'buildLayer'|'buildOperation'|'buildBounds'|'muteOperation'|'profileStack'|'profileSelection'|'profilePrevious'|'profileNext'|'clearProfile'|'apply'|'update'|'replace'|'discard'|'addPreset'|'updatePreset'"), opt("preset", "string"), opt("name", "string"), opt("description", "string")},
	"KaijuTerrainShow":       {opt("path", "string"), opt("assetId", "string"), opt("new", "boolean"), opt("name", "string")},
	"KaijuTerrainView": {opt("mode", "string"), opt("channel", "string"), opt("frame", "boolean"), opt("target", "number[]"), opt("eye", "number[]"), opt("yaw", "number"), opt("pitch", "number"), opt("zoom", "number"), opt("orbit", "number[]"), opt("pan", "number[]"), opt("previewSimplify", "boolean"), opt("previewEdgeLength", "number"), opt("previewMinVertices", "integer"),
		opt("rvtTarget", "integer"), opt("region", "KaijuTerrainRegion"), opt("selection", "KaijuTerrainSelection"), opt("diagnostics", "KaijuTerrainDiagnostics")},
	"KaijuTerrainRegion": {opt("min", "number[]"), opt("max", "number[]"), opt("section", "integer"), opt("clear", "boolean")},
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
		if err == nil {
			includeTerrainAsset(b.doc, out)
		}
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
			} else if action == "previewStroke" {
				var stroke struct {
					Action, Revision string
					Samples          []TerrainPointer
				}
				if err := materialDecode(a, &stroke); err != nil {
					return nil, err
				}
				if len(stroke.Samples) == 0 || len(stroke.Samples) > 4096 {
					return nil, errors.New("provide 1 to 4096 brush samples")
				}
				a = Args{"action": action, "revision": stroke.Revision, "samples": stroke.Samples}
			} else if action == "" || len(a) != 2 {
				return nil, errors.New("provide an inspector action and revision")
			}
		} else {
			var input TerrainToolInput
			if err := materialDecode(a, &input); err != nil {
				return nil, err
			}
			if input.PCG != nil && len(a) != 2 {
				return nil, errors.New("prepare PCG points separately with the inspector revision")
			}
			a = Args{"input": input}
		}
	case "terrain.show":
		var err error
		if a, err = terrainSourceArgs(b.doc, a); err != nil {
			return nil, err
		}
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
	PCG                                              *TerrainPCGInput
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

// TerrainPCGInput updates an uncommitted point batch. Only tool_action can
// publish it into the editable operation stack.
type TerrainPCGInput struct {
	Action                                      string
	Label, Channel                              *string
	Subpriority, Index                          *int
	Strength, Weight                            *matrix.Float
	Channels                                    []string
	Min, Max, Position, Rotation, Scale, Offset []matrix.Float
	All                                         bool
}

type TerrainPCGRow struct {
	mt.TerrainPoint
	Rotation *matrix.Vec3 `json:"rotation,omitempty"`
	Scale    *matrix.Vec3 `json:"scale,omitempty"`
}

func (r TerrainPCGRow) Clone() TerrainPCGRow {
	r.Weights = maps.Clone(r.Weights)
	if r.Rotation != nil {
		v := *r.Rotation
		r.Rotation = &v
	}
	if r.Scale != nil {
		v := *r.Scale
		r.Scale = &v
	}
	return r
}

// TerrainPointer is one input frame in the Mesh Terrain viewport. Coordinates
// are either preview pixels from the upper left or a terrain-local ray.
type TerrainPointer struct {
	Origin, Direction, Screen []matrix.Float
	DT                        float64
	Pressure                  *matrix.Float
	Ctrl, Shift               bool
}
