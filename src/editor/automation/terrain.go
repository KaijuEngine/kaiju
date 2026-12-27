package automation

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
)

var terrainMethods = []method{
	table("terrain.trace", session.Read, "kaiju.terrain.trace{origins={{0,10,0},{1,10,0}},direction={0,-1,0},limit=50} projects local points onto triangles and returns hits in input order. Select channels by name or omit for all. Pass path to sample a saved source, layer and optional operation or exclusive subpriority for a prefix, or water=1 to trace the first visible water surface. Face and vertex indices start at 1.", terrainCall),
	table("terrain.list", session.Read, "kaiju.terrain.list() lists saved terrain paths under Content recursively, including legacy project sources. Use {query='hill',offset=0,limit=25} to match part of a name without regard to case and page through matches. Inspect defaults to 100 results. Use assets.list{kind='Terrain'} for Content IDs.", terrainCall),
	table("terrain.select_foliage", session.Read, "kaiju.terrain.select_foliage{index=1,center={0,0,0},radius=2,lasso=true} returns candidate IDs for a 1-based species index or unique name on a draft or saved path. Omit lasso to pick only the nearest. Use {index=1,all=true} to select the entire species or {index=1,invalid=true} to find detached or floating plants. Supply IDs to editFoliage in terrain.patch with action='snap' to reattach.", terrainCall),
	table("terrain.sample", session.Read, "kaiju.terrain.sample{vertex=1} returns the evaluated local position, normal, color, UV and weights at a 1-based vertex index. Pass path to sample a saved source.", terrainCall),
	table("terrain.tools", session.Read, "kaiju.terrain.tools() lists Mesh Terrain tool IDs by group. Use terrain.tools{tool='heightSculpt'} to inspect controls before patching.", terrainCall),
	table("terrain.create", session.Draft, "kaiju.terrain.create{name='Ridge',width=64,depth=64,columns=64,rows=64} creates a private draft with an editable Base rectangle and an active Sculpt layer. Use mesh=meshID for a converted Base or empty=true for a blank document.", terrainCall),
	table("terrain.open", session.Draft, "kaiju.terrain.open{path='Content/Terrains/Ridge.terrain'} opens a private draft. Use assetId instead of path to follow folder moves. The returned id identifies the terrain on Stage, assetId identifies the Content asset.", terrainCall),
	table("terrain.inspect", session.Read, terrainInspectHelp, terrainCall),
	table("terrain.patch", session.Draft, terrainPatchHelp, terrainCall),
	table("terrain.query", session.Read, "kaiju.terrain.query{layer=2,subpriority=10,min={-4,-4,-4},max={4,4,4},channels={'Rock'}} returns up to 4096 vertices in a closed terrain-space box before this layer's writers at subpriority 10 or higher. Missing channels read as zero. Omit layer and subpriority to read the final mesh.", terrainCall),
	table("terrain.write", session.Draft, "Edit position and weights in a terrain.query result from an explicit layer and subpriority, set its label, then call kaiju.terrain.write(result). Set optional strength in [0,1]. Preserve source and vertex order. Inspect the saved operation's pointBounds, pointWrites and pcgGroup to regenerate. A new run replaces the same generator label within the layer.", terrainCall),
	table("terrain.spawn", session.Draft, "kaiju.terrain.spawn{revision=d.revision,layer=2,subpriority=20,label='Ledges',tool='patch',settings={radius=2},points={{position={0,2,0}}}} replaces a named group in one undo step. Use tool='mesh' with a mesh or source in settings for projection, with optional rotation and scale per point. Use mesh mode='instances' to share a transform, or tool='texture' for an instanced image. Shared centers take positions only. Pass an empty points array to remove the group.", terrainCall),
	table("terrain.undo", session.Draft, "kaiju.terrain.undo{revision=d.revision} undoes one private patch.", terrainCall),
	table("terrain.redo", session.Draft, "kaiju.terrain.redo{revision=d.revision} redoes one private patch.", terrainCall),
	table("terrain.save", session.Save, "kaiju.terrain.save{revision=d.revision} saves the editable draft after script success. New assets default to Content/Terrains. Optional path such as 'Content/World/Ridge.terrain' creates an independent copy when different. Read action.path and action.assetId after commit. Separate from compile and Stage edits.", terrainCall),
	table("terrain.save_definition", session.Save, "kaiju.terrain.save_definition{revision=d.revision,name='Mountain'} shares root priorities, active settings, profiles and build targets. This writes only the project definition. Use terrain.patch with op='definition', action='bind', name='Mountain' on a terrain to link it.", terrainCall),
	table("terrain.compile", session.Save, "kaiju.terrain.compile{revision=d.revision} writes immutable section meshes from an unchanged saved terrain through the project import and virtual geometry pipeline. Run separately from terrain.save and terrain.place.", terrainCall),
	table("terrain.place", session.Edit, "kaiju.terrain.place{assetId=id,position=vec3(12,0,6)} drops a saved, compiled Terrain at its world-space pivot. Each drop adds a separately movable root linked to the same source. Use revision=d.revision instead of assetId for an unchanged draft. Omit position with revision to refresh all placements or create the first. Compile first in a separate request. Use stage:save() for persistence.", terrainCall),
}

var liveTerrainMethods = []method{
	table("terrain.current", session.Read, "kaiju.terrain.current() copies the document in the Terrain tab including unsaved edits into this script. Use terrain.inspect detail options such as {detail='topology'} to request only a summary and detail.", terrainHandoff),
	table("terrain.apply", session.Command, "kaiju.terrain.apply{revision=d.revision} applies a terrain.current draft to the unchanged workspace as one undoable edit. No disk write.", terrainCall),
}

type terrainDraft struct {
	s        *mt.Session
	liveBase string
}

type terrainSource struct {
	mt.SavedSource
	path string
}

type terrainSources map[string]terrainSource

func (sources terrainSources) selected(ids []string) terrainSources {
	if len(sources) == 0 || ids == nil {
		return maps.Clone(sources)
	}
	// Generated section and foliage IDs start with the root ID and a slash.
	// Accepting unrelated entities from a mixed preview remains independent.
	out := terrainSources{}
	for _, id := range ids {
		root, _, _ := strings.Cut(id, "/")
		if source, ok := sources[root]; ok {
			out[root] = source
		}
	}
	return out
}

func (sources terrainSources) check(b *batch) error {
	checked := make(map[mt.SavedSource]bool)
	for _, source := range sources {
		if checked[source.SavedSource] {
			continue
		}
		if b.doc.Files == nil {
			return errors.New("terrain placement requires an open project")
		}
		if live, ok := b.a.(interface {
			CheckTerrainDrop(context.Context, string) error
		}); ok {
			if err := live.CheckTerrainDrop(b.ctx, source.path); err != nil {
				return err
			}
		}
		if err := source.Check(b.doc.Files.Root); err != nil {
			return err
		}
		checked[source.SavedSource] = true
	}
	return nil
}

// A private revision must also distinguish documents reopened with the same
// local undo counter. Include selection because it controls the next stroke.
func TerrainRevision(s *mt.Session) string {
	h := sha256.New()
	e := json.NewEncoder(h)
	_ = mt.EncodeSource(h, &s.Doc)
	_ = e.Encode(s.Path)
	_ = e.Encode(s.Active)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func terrainSummary(s *mt.Session) Args {
	return Args{"id": s.Doc.ID, "name": s.Doc.Name, "path": s.Path, "revision": TerrainRevision(s), "active": s.Active + 1,
		"vertices": len(s.Mesh.Positions), "triangles": len(s.Mesh.Indices) / 3,
		"placements": len(s.Placements), "layerCount": len(s.Layers()), "dirty": s.Dirty}
}

func terrainInspect(s *mt.Session) Args {
	out := terrainSummary(s)
	species := append([]mt.Foliage{}, s.Doc.Foliage...)
	placements := make([]int, len(species))
	for _, plant := range s.Placements {
		placements[plant.Species]++
	}
	countsBySpecies := make([]Args, len(species))
	for i := range species {
		countsBySpecies[i] = Args{"index": i + 1, "pins": len(species[i].Pins), "placements": placements[i]}
		species[i].Pins = nil
		countsBySpecies[i]["overrides"] = len(species[i].Overrides)
		species[i].Overrides = nil
		species[i].NextPin = 0
	}
	out["foliageCounts"] = countsBySpecies
	out["presets"] = TerrainPresets(&s.Doc)
	out["base"] = meshDescription(&s.Doc.Base)
	out["material"], out["collision"], out["foliage"] = s.Doc.Material, s.Doc.Collision, species
	out["sectionTriangleLimit"] = s.Doc.SectionTriangleLimit
	out["gridSize"], out["outputChannels"] = s.Doc.GridSize, s.Doc.OutputChannels
	out["textureChannels"], out["channelTexelWidth"] = s.Doc.TextureChannels, s.Doc.ChannelTexelWidth
	out["runtimeVirtualTexture"] = s.Doc.RuntimeVirtualTexture
	out["additionalVirtualTextures"] = s.Doc.AdditionalVirtualTextures
	out["collisionSurfaces"], out["streamDistance"] = s.Doc.CollisionSurfaces, s.Doc.StreamDistance
	out["hlodDistance"], out["hlodCellSize"], out["hlodEdgeLength"] = s.Doc.HLODDistance, s.Doc.HLODCellSize, s.Doc.HLODEdgeLength
	out["hlodLevels"] = append([]mt.HLODLevel{}, s.Doc.HLODLevels...)
	out["profiles"] = append([]mt.BuildProfile{}, s.Doc.Profiles...)
	out["definition"], out["definitionHash"] = s.Doc.Definition, s.Doc.DefinitionHash
	out["variants"] = append([]mt.BuildVariant{}, s.Doc.Variants...)
	channels := slices.AppendSeq([]string{}, maps.Keys(s.Mesh.Weights))
	slices.Sort(channels)
	out["channels"] = channels
	out["pivot"] = s.Mesh.Pivot
	sections := map[int]int{}
	for _, id := range s.Mesh.Sections {
		sections[id]++
	}
	if len(sections) == 0 && len(s.Mesh.Indices) > 0 {
		sections[0] = len(s.Mesh.Indices) / 3
	}
	counts := []Args{}
	for _, id := range slices.Sorted(maps.Keys(sections)) {
		counts = append(counts, Args{"id": id, "triangles": sections[id]})
	}
	out["sections"] = counts
	water := make([]Args, len(s.Mesh.Water))
	for i, body := range s.Mesh.Water {
		water[i] = Args{"index": i + 1, "id": body.ID, "name": body.Name, "material": body.Material, "vertices": len(body.Mesh.Positions), "triangles": len(body.Mesh.Indices) / 3}
	}
	out["water"] = water
	layers := []Args{}
	for i, state := range s.LayerStack() {
		l := state.Layer
		sources := []Args{}
		ops := append([]mt.Operation{}, l.Operations...)
		for j := range ops {
			if ops[j].Source != nil || ops[j].Raster != nil {
				sources = append(sources, terrainInput(j+1, ops[j]))
			}
			ops[j].Source = nil
			ops[j].Raster = nil
		}
		blend := l.Blend
		if blend == "" {
			blend = "normal"
		}
		layers = append(layers, Args{
			"index": i + 1, "parent": state.Parent + 1, "name": l.Name, "depth": state.Depth,
			"priority": l.Priority, "opacity": l.Opacity, "hidden": l.Hidden, "locked": l.Locked, "effectiveLocked": state.Locked,
			"effectiveHidden": state.Hidden, "mask": l.Mask, "blend": blend, "invertMask": l.InvertMask,
			"operations": ops, "operationCount": len(ops), "sources": sources,
		})
	}
	out["layers"] = layers
	return out
}

// Reading an explicit source does not replace the script draft.
func (t *terrainDraft) read(d *Document, p string) (*mt.Session, error) {
	if p != "" && d != nil && d.Files != nil {
		return mt.Open(d.Files.Root, p)
	}
	if t.s == nil || p != "" {
		return nil, errors.New("create or open a Mesh Terrain draft, or provide a saved terrain path")
	}
	return t.s, nil
}

func placeTerrain(b *batch, s *mt.Session, a Args) (any, error) {
	if err := materialOptions("terrain.place", a, "assetId", "position"); err != nil {
		return nil, err
	}
	if b.doc.Files == nil {
		return nil, errors.New("terrain placement requires an open project")
	}
	source, err := s.SavedSource()
	if err != nil {
		return nil, err
	}
	var result publish.Result
	raw, drop := a["position"]
	if drop {
		var xyz []matrix.Float
		if err := materialDecode(raw, &xyz); err != nil || len(xyz) != 3 {
			return nil, errors.New("terrain.place position requires three world coordinates")
		}
		result, err = publish.PlaceAt(b.doc, &s.Doc, matrix.Vec3(xyz))
	} else {
		result, err = publish.Place(b.doc, &s.Doc)
	}
	if err != nil {
		return nil, err
	}
	if b.terrainSources == nil {
		b.terrainSources = terrainSources{}
	}
	roots := []string{result.Root}
	if !drop {
		// A selective history.accept can target any refreshed placement.
		roots = publish.LinkedRoots(b.doc, s.Doc.ID)
	}
	for _, id := range roots {
		b.terrainSources[id] = terrainSource{source, s.Path}
	}
	return result, nil
}

func terrainCall(b *batch, name string, a Args) (any, error) {
	t := &b.terrain
	switch name {
	case "terrain.open", "terrain.inspect", "terrain.sample", "terrain.select_foliage", "terrain.query", "terrain.trace":
		var err error
		if a, err = terrainSourceArgs(b.doc, a); err != nil {
			return nil, err
		}
	}
	switch name {
	case "terrain.query":
		return terrainPointQuery(b, a)
	case "terrain.trace":
		return t.trace(b.doc, a)
	case "terrain.list":
		if b.doc.Files == nil {
			return nil, errors.New("terrain.list requires an open project")
		}
		var opts struct {
			Query  string
			Offset int
			Limit  *int
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if opts.Offset < 0 || (opts.Limit != nil && *opts.Limit < 1) {
			return nil, errors.New("terrain.list requires a nonnegative offset and a positive limit")
		}
		files, err := mt.SourcePaths(b.doc.Files.Root)
		if err != nil {
			return nil, err
		}
		query := strings.ToLower(opts.Query)
		paths := []string{}
		for _, p := range files {
			n := mt.SourceName(p)
			if !strings.Contains(strings.ToLower(n), query) {
				continue
			}
			if opts.Offset > 0 {
				opts.Offset--
				continue
			}
			paths = append(paths, p)
			if opts.Limit != nil && len(paths) >= *opts.Limit {
				break
			}
		}
		return paths, nil
	case "terrain.tools":
		var opts struct{ Tool string }
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		return terrainToolDiscovery(opts.Tool)
	case "terrain.create":
		opts := struct {
			Name, Mesh    string
			Empty         bool
			Width, Depth  matrix.Float
			Columns, Rows int
		}{Name: "Terrain", Width: 64, Depth: 64, Columns: 64, Rows: 64}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		s, err := mt.New(opts.Name, mt.Mesh{})
		if err != nil {
			return nil, err
		}
		var base mt.Operation
		if opts.Empty {
			if err := materialOptions(name, a, "name", "empty"); err != nil {
				return nil, err
			}
		} else if opts.Mesh != "" {
			if err := materialOptions(name, a, "name", "mesh"); err != nil {
				return nil, err
			}
			input, err := publish.Convert(b.doc.Files, b.doc.Cache, opts.Mesh)
			if err != nil {
				return nil, err
			}
			base = mt.Operation{Tool: "convert", Source: &input}
		} else {
			if opts.Width <= 0 || opts.Depth <= 0 || opts.Columns <= 0 || opts.Rows <= 0 {
				return nil, errors.New("width, depth, columns and rows must be positive")
			}
			base = mt.Operation{Tool: "rectangle", Size: matrix.Vec3{opts.Width, 1, opts.Depth}, SegmentsX: opts.Columns, SegmentsZ: opts.Rows}
		}
		if !opts.Empty {
			s.Doc.Layers[0].Name = "Base"
			if err := s.ApplyBase(base); err != nil {
				return nil, err
			}
			s = s.Clone() // Creation is the baseline for private undo.
		}
		*t = terrainDraft{s: s}
		return terrainSummary(s), nil
	case "terrain.inspect":
		out, err := t.inspect(b.doc, a)
		if err == nil {
			includeTerrainAsset(b.doc, out)
		}
		return out, err
	case "terrain.open", "terrain.sample":
		var opts struct {
			Path   string
			Vertex int
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if name == "terrain.open" && opts.Path == "" {
			return nil, errors.New("provide a saved terrain path in an open project")
		}
		s, err := t.read(b.doc, opts.Path)
		if err != nil {
			return nil, err
		}
		if name == "terrain.sample" {
			v, ok := s.Mesh.InspectVertex(opts.Vertex)
			if !ok {
				return nil, errors.New("provide a 1-based vertex index in range")
			}
			r := Args{"position": v.Position, "normal": v.Normal, "weights": v.Weights, "color": v.Color}
			if len(s.Mesh.UVs) > 0 {
				r["uv"] = v.UV
			}
			return r, nil
		}
		if opts.Vertex != 0 {
			return nil, errors.New("vertex requires terrain.sample")
		}
		if name == "terrain.open" {
			*t = terrainDraft{s: s}
		}
		out := terrainInspect(s)
		includeTerrainAsset(b.doc, out)
		return out, nil
	case "terrain.select_foliage":
		if err := validateTerrainVectors(a); err != nil {
			return nil, err
		}
		var opts struct {
			Path    string
			Name    string
			Index   int
			Center  matrix.Vec3
			Radius  matrix.Float
			Lasso   bool
			All     bool
			Invalid bool
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		s, err := t.read(b.doc, opts.Path)
		if err != nil {
			return nil, err
		}
		if _, named := a["name"]; named {
			if _, indexed := a["index"]; indexed {
				return nil, errors.New("choose index or name")
			}
			i, err := speciesIndex(s.Doc.Foliage, opts.Name)
			if err != nil {
				return nil, err
			}
			opts.Index = i + 1
		}
		if opts.Index < 1 || opts.Index > len(s.Doc.Foliage) {
			return nil, errors.New("provide a valid species index")
		}
		if opts.All || opts.Invalid {
			if a["radius"] != nil || a["center"] != nil || opts.Lasso || opts.All && opts.Invalid {
				return nil, errors.New("choose all, invalid or a spatial selection")
			}
			if opts.Invalid {
				return s.InvalidFoliageCandidates(opts.Index - 1), nil
			}
			return s.AllFoliageCandidates(opts.Index - 1), nil
		}
		if opts.Radius <= 0 {
			return nil, errors.New("provide a positive pick radius or all=true")
		}
		ids := s.SelectFoliage(opts.Index-1, opts.Center, opts.Radius, opts.Lasso)
		if ids == nil {
			ids = []uint64{}
		}
		return ids, nil
	}
	s := t.s
	if value, byID := a["assetId"]; name == "terrain.place" && byID {
		if _, hasRevision := a["revision"]; hasRevision || a["position"] == nil {
			return nil, errors.New("terrain.place with assetId requires position and no revision")
		}
		id, _ := value.(string)
		cc, err := terrainAsset(b.doc, id)
		if err != nil {
			return nil, err
		}
		// Keep unrelated drafts intact and respect any edits to this source.
		if s == nil || s.Path != cc.Path {
			s, err = t.read(b.doc, cc.Path)
			if err != nil {
				return nil, err
			}
		}
		return placeTerrain(b, s, a)
	}
	if s == nil {
		return nil, errors.New("create or open a Mesh Terrain draft first")
	}
	rev, _ := a["revision"].(string)
	if rev == "" || rev != TerrainRevision(s) {
		return nil, errors.New("missing or stale Mesh Terrain revision")
	}
	switch name {
	case "terrain.patch":
		if err := materialOptions(name, a, "edits"); err != nil {
			return nil, err
		}
		edits, ok := a["edits"].([]any)
		if !ok || len(edits) == 0 {
			return nil, errors.New("edits must be a nonempty array")
		}
		// Keep the draft intact even when Lua catches an error halfway through.
		candidate := s.Clone()
		for i, raw := range edits {
			if err := b.ctx.Err(); err != nil {
				return nil, err
			}
			e, _ := raw.(Args)
			if err := terrainEdit(b.doc, candidate, e); err != nil {
				return nil, fmt.Errorf("terrain edit %d: %w", i+1, err)
			}
		}
		if err := s.Edit(func(d *mt.Document) error { *d = candidate.Doc; return nil }); err != nil {
			return nil, err
		}
		s.Active = candidate.Active
		return terrainSummary(s), nil
	case "terrain.write", "terrain.spawn":
		return terrainGenerate(b, s, name, a)
	case "terrain.undo", "terrain.redo":
		if err := materialOptions(name, a); err != nil {
			return nil, err
		}
		if (name == "terrain.undo" && !s.Undo()) || (name == "terrain.redo" && !s.Redo()) {
			return nil, errors.New("empty terrain history")
		}
		return terrainSummary(s), nil
	case "terrain.place":
		return placeTerrain(b, s, a)
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	if name == "terrain.apply" {
		if err := materialOptions(name, a); err != nil {
			return nil, err
		}
		if t.liveBase == "" {
			return nil, errors.New("apply requires a terrain.current draft")
		}
		b.action = name
		b.params = Args{"base": t.liveBase, "draft": s}
		return true, nil
	}
	var definitionName string
	if name == "terrain.save_definition" {
		if err := materialOptions(name, a, "name"); err != nil {
			return nil, err
		}
		definitionName, _ = a["name"].(string)
		if definitionName == "" {
			return nil, errors.New("provide a definition name")
		}
		a = maps.Clone(a)
		delete(a, "name")
	}
	var opts struct{ Revision, Path string }
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	if b.doc.Files == nil || b.doc.Cache == nil {
		return nil, errors.New("terrain writes require an open project")
	}
	if name == "terrain.save" || name == "terrain.save_definition" {
		if t.liveBase != "" {
			return nil, errors.New("use terrain.apply to update unsaved editor work")
		}
		if opts.Path == "" {
			opts.Path = s.Path
		}
		if opts.Path == "" {
			opts.Path = mt.DefaultPath(s.Doc.Name)
		}
	} else if opts.Path != "" {
		return nil, errors.New("terrain.compile takes only revision")
	} else if _, err := s.SavedSource(); err != nil {
		return nil, err
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if !b.live {
			release, err := authoring.AcquireEditorLock(d.Files.Root.Name())
			if err != nil {
				return nil, err
			}
			defer release()
		}
		if name == "terrain.compile" {
			if err := s.CheckSaved(d.Files.Root); err != nil {
				return nil, err
			}
		}
		if err := mcp.BeginCommit(ctx); err != nil {
			return nil, err
		}
		if name == "terrain.save_definition" {
			if err := s.SaveDefinition(d.Files.Root, definitionName); err != nil {
				return nil, err
			}
			return Args{"definition": s.Doc.Definition, "definitionHash": s.Doc.DefinitionHash}, nil
		}
		if name == "terrain.save" {
			dest, err := mt.ResolvePath(d.Files.Root, opts.Path)
			if err != nil {
				return nil, err
			}
			if live, ok := b.a.(interface{ CheckTerrainWrite(string) error }); ok {
				if err := live.CheckTerrainWrite(dest); err != nil {
					return nil, err
				}
			}
			_, lookupErr := d.Cache.Resolve(dest)
			asset, err := db.SaveTerrain(d.Files, d.Cache, s, dest)
			if err != nil {
				return nil, err
			}
			out := terrainSummary(s)
			if asset.Id() != "" {
				out["assetId"], out["kind"] = asset.Id(), "Terrain"
				if lookupErr == nil {
					out["updated"] = true
				} else {
					out["ids"] = []string{asset.Id()}
				}
			}
			return out, nil
		}
		result, err := publish.Compile(d, &s.Doc)
		if err != nil {
			return nil, err
		}
		out := Args{"ids": result.Assets, "sections": result.Sections, "revision": rev}
		if len(result.WeightMaps) != 0 {
			out["weightMaps"] = result.WeightMaps
		}
		if len(result.WaterAssets) != 0 {
			out["waterAssets"] = result.WaterAssets
		}
		if len(result.HLODAssets) != 0 {
			out["hlodAssets"] = result.HLODAssets
			out["hlodAssetLevels"] = result.HLODAssetLevels
		}
		if len(result.HLODWeightMaps) != 0 {
			out["hlodWeightMaps"] = result.HLODWeightMaps
		}
		if len(result.CollisionAssets) != 0 {
			out["collisionAssets"] = result.CollisionAssets
		}
		return out, nil
	}
	return true, nil
}

func terrainEdit(d *Document, s *mt.Session, a Args) error {
	op, _ := a["op"].(string)
	a = maps.Clone(a)
	delete(a, "op")
	if raw, ok := a["inputPreset"]; ok {
		name, _ := raw.(string)
		if name == "" || (op != "tool" && op != "update" && op != "replace") {
			return errors.New("inputPreset requires a name on a tool, update or replace edit")
		}
	}
	if err := resolveTerrainIndex(s, op, a); err != nil {
		return err
	}
	index := func() (int, error) {
		var i int
		if err := materialDecode(a["index"], &i); err != nil || i < 1 {
			return 0, errors.New("expected a 1-based index")
		}
		delete(a, "index")
		return i - 1, nil
	}
	switch op {
	case "select":
		i, err := index()
		if err != nil {
			return err
		}
		if len(a) != 0 || i >= len(s.Layers()) {
			return errors.New("invalid terrain layer selection")
		}
		s.Active = i
		return nil
	case "add":
		var e struct{ Name string }
		if err := materialDecode(a, &e); err != nil {
			return err
		}
		return s.AddLayer(e.Name)
	case "up", "down", "nest", "unnest", "group", "merge", "ungroup", "duplicate", "delete", "hide", "lock":
		if len(a) != 0 {
			return fmt.Errorf("%s takes no options", op)
		}
		return s.LayerAction(op)
	case "variant":
		var v struct{ Action, BuildTarget, Name string }
		if err := materialDecode(a, &v); err != nil {
			return err
		}
		return s.EditVariant(v.Action, v.BuildTarget, v.Name)
	case "definition":
		var def struct{ Action, Name string }
		if err := materialDecode(a, &def); err != nil {
			return err
		}
		if def.Action == "unlink" {
			return s.UnbindDefinition()
		}
		if d == nil || d.Files == nil {
			return errors.New("terrain definitions require an open project")
		}
		switch def.Action {
		case "bind":
			return s.BindDefinition(d.Files.Root, def.Name)
		case "refresh":
			return s.RefreshDefinition(d.Files.Root)
		default:
			return errors.New("choose bind, refresh or unlink for a terrain definition")
		}
	case "profile":
		var p struct{ Action, Name string }
		if err := materialDecode(a, &p); err != nil {
			return err
		}
		return s.EditBuildProfile(p.Action, p.Name)
	case "preset":
		return terrainPresetEdit(d, s, a)
	case "tool":
		tool, err := toolWithInput(d, s, a)
		if err != nil {
			return err
		}
		return s.Apply(tool)
	case "layer":
		if len(a) == 0 {
			return errors.New("provide layer settings to update")
		}
		if s.LayerLocked(s.Active) {
			if l := s.Layer(s.Active); l != nil && l.Locked && len(a) == 1 && a["locked"] == false {
				return s.LayerAction("lock")
			}
			return errors.New("unlock the layer first")
		}
		return s.Edit(func(doc *mt.Document) error {
			l := (&mt.Session{Doc: *doc}).Layer(s.Active)
			if l == nil {
				return errors.New("select a layer first")
			}
			if err := materialOptions(op, a, "name", "priority", "opacity", "mask", "hidden", "locked", "blend", "invertMask"); err != nil {
				return err
			}
			return materialDecode(a, l)
		})
	case "replace", "update", "remove", "operation":
		i, err := index()
		if err != nil {
			return err
		}
		if op == "replace" {
			tool, err := toolWithInput(d, s, a)
			if err != nil {
				return err
			}
			return s.OperationAction(i, "update", tool)
		}
		if op == "update" {
			return updateTerrainOperation(d, s, i, a)
		}
		if op == "remove" {
			if len(a) != 0 {
				return errors.New("remove takes only index or targetLabel")
			}
			return s.OperationAction(i, "delete", mt.Operation{})
		}
		if a["action"] == "move" {
			var to struct {
				Action            string
				Destination, Rank int
			}
			if err := materialDecode(a, &to); err != nil {
				return err
			}
			return s.MoveOperation(i, to.Destination-1, to.Rank-1)
		}
		var e struct{ Action string }
		if err := materialDecode(a, &e); err != nil {
			return err
		}
		if e.Action == "update" {
			return errors.New("use op='update' to change individual fields or op='replace' to replace the entire operation")
		}
		return s.OperationAction(i, e.Action, mt.Operation{})
	case "editFoliage":
		i, err := index()
		if err != nil {
			return err
		}
		var e struct{ Edit mt.FoliageEdit }
		if raw, ok := a["edit"].(Args); ok {
			for key, value := range raw {
				if strings.EqualFold(key, "offset") {
					if values, ok := value.([]any); !ok || len(values) != 3 || values[0] == nil || values[1] == nil || values[2] == nil {
						return errors.New("plant offset needs three coordinates")
					}
				}
			}
			if err := validateTerrainVectors(raw); err != nil {
				return err
			}
		}
		if err := materialDecode(a, &e); err != nil {
			return err
		}
		return s.EditFoliage(i, e.Edit)
	case "duplicateFoliage", "removeFoliage":
		i, err := index()
		if err != nil {
			return err
		}
		if len(a) != 0 {
			return fmt.Errorf("%s takes only index or name", op)
		}
		action := "copy"
		if op == "removeFoliage" {
			action = "delete"
		}
		return s.SpeciesAction(i, action)
	case "foliage":
		return s.Edit(func(doc *mt.Document) error {
			i := len(doc.Foliage)
			if _, ok := a["index"]; ok {
				var err error
				i, err = index()
				if err != nil || i >= len(doc.Foliage) {
					return errors.New("invalid foliage index")
				}
			}
			if len(a) != 1 {
				return errors.New("provide only species settings and an optional selector")
			}
			var e struct{ Species mt.Foliage }
			raw, ok := a["species"].(Args)
			if !ok || len(raw) == 0 {
				return errors.New("provide foliage species settings")
			}
			if targets, ok := raw["additionalVirtualTextures"]; ok {
				var ids []string
				if err := materialDecode(targets, &ids); err != nil || len(ids) > 3 {
					return errors.New("provide up to three additional foliage RVT asset IDs")
				}
			} else if raw["runtimeVirtualTexture"] == "" {
				raw["additionalVirtualTextures"] = []string{}
			}
			for k := range raw {
				if strings.EqualFold(k, "pins") || strings.EqualFold(k, "nextPin") || strings.EqualFold(k, "overrides") {
					return errors.New("use editFoliage for plant placement")
				}
			}
			if i < len(doc.Foliage) {
				e.Species = doc.Foliage[i]
			} else {
				e.Species.DensityAdjustmentFactor = 1
			}
			if err := materialDecode(a, &e); err != nil {
				return err
			}
			if i == len(doc.Foliage) {
				doc.Foliage = append(doc.Foliage, e.Species)
			} else {
				doc.Foliage[i] = e.Species
			}
			return nil
		})
	case "settings":
		if len(a) == 0 {
			return errors.New("provide terrain settings to update")
		}
		if raw, ok := a["additionalVirtualTextures"]; ok {
			var ids []string
			if err := materialDecode(raw, &ids); err != nil || len(ids) > 3 {
				return errors.New("provide up to three additional RVT asset IDs")
			}
		} else if a["runtimeVirtualTexture"] == "" {
			a["additionalVirtualTextures"] = []string{}
		}
		if err := materialOptions(op, a, "name", "material", "collision", "sectionTriangleLimit", "gridSize", "outputChannels", "textureChannels", "channelTexelWidth", "collisionSurfaces", "streamDistance", "hlodDistance", "hlodCellSize", "hlodEdgeLength", "hlodLevels", "runtimeVirtualTexture", "additionalVirtualTextures"); err != nil {
			return err
		}
		return s.Edit(func(doc *mt.Document) error {
			// Replace levels atomically. A partial entry must not inherit an
			// earlier value from the backing array during JSON decoding.
			levels, replace := a["hlodLevels"]
			if replace {
				doc.HLODLevels = nil
				if table, ok := levels.(Args); ok && len(table) == 0 {
					a["hlodLevels"] = []mt.HLODLevel{}
				}
			}
			if err := materialDecode(a, doc); err != nil {
				return err
			}
			if doc.HLODDistance == 0 && !replace {
				doc.HLODLevels = nil
			}
			return nil
		})
	default:
		return fmt.Errorf("unknown terrain edit %q", op)
	}
}

func terrainTool(d *Document, a Args) (mt.Operation, error) {
	return decodeTerrainTool(d, a, mt.Operation{})
}

func decodeTerrainTool(d *Document, a Args, prior mt.Operation) (mt.Operation, error) {
	if err := validateTerrainVectors(a); err != nil {
		return mt.Operation{}, err
	}
	var opts struct {
		mt.Operation
		Mesh, Texture, Image string
		R16Width, R16Height  int
	}
	opts.Operation = prior
	if err := materialDecode(a, &opts); err != nil {
		return mt.Operation{}, err
	}
	op := opts.Operation
	controls := mt.ToolControls(op.Tool)
	if (opts.Mesh != "" || op.Source != nil) && !slices.Contains(controls, "source") {
		return op, fmt.Errorf("%s does not accept a source mesh", op.Tool)
	}
	if (opts.Texture != "" || opts.Image != "" || op.Raster != nil) && !slices.Contains(controls, "raster") {
		return op, fmt.Errorf("%s does not accept a raster", op.Tool)
	}
	if d == nil && (opts.Mesh != "" || opts.Texture != "" || opts.Image != "" || opts.R16Width != 0 || opts.R16Height != 0) {
		return op, errors.New("terrain asset inputs require an open project")
	}
	if opts.Mesh != "" {
		if op.Source != nil {
			return op, errors.New("provide mesh or source, not both")
		}
		src, err := publish.Convert(d.Files, d.Cache, opts.Mesh)
		if err != nil {
			return op, err
		}
		op.Source = &src
	}
	if op.Raster != nil && (opts.Texture != "" || opts.Image != "") {
		return op, errors.New("choose one of image, texture or raster")
	}
	if opts.Texture != "" || opts.Image != "" || opts.R16Width != 0 || opts.R16Height != 0 {
		raster, err := publish.ReadRaster(d.Files, d.Cache, opts.Image, opts.Texture, opts.R16Width, opts.R16Height)
		if err != nil {
			return op, err
		}
		op.Raster = raster
	}
	return op, nil
}
