package automation

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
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
	table("terrain.list", session.Read, "kaiju.terrain.list() lists editable terrain source paths saved in this project.", terrainCall),
	table("terrain.select_foliage", session.Read, "kaiju.terrain.select_foliage{index=1,center={0,0,0},radius=2,lasso=true} returns candidate IDs for the given 1-based species index on a draft or saved path. Omit lasso to pick only the nearest. Supply IDs to an editFoliage action in terrain.patch.", terrainCall),
	table("terrain.sample", session.Read, "kaiju.terrain.sample{vertex=1} returns the evaluated local position, normal, color, UV and weights at a 1-based vertex index. Pass path to sample a saved source.", terrainCall),
	table("terrain.tools", session.Read, "kaiju.terrain.tools() lists Mesh Terrain tool IDs by group. Supply the id as tool in a terrain.patch edit.", terrainCall),
	table("terrain.create", session.Draft, "kaiju.terrain.create{name='Ridge',width=64,depth=64,columns=64,rows=64} creates a script-local grid. Use mesh=meshID to convert a project mesh or empty=true to begin with a shape or heightmap.", terrainCall),
	table("terrain.open", session.Draft, "kaiju.terrain.open{path='database/terrain/Ridge.terrain.json'} opens the saved source as a private draft.", terrainCall),
	table("terrain.inspect", session.Read, "kaiju.terrain.inspect{path='database/terrain/Ridge.terrain.json'} reports evaluated counts, channels, ordered layers and operations, omitting embedded mesh and raster data. Omit path for the script draft.", terrainCall),
	table("terrain.patch", session.Draft, "kaiju.terrain.patch{revision=d.revision,edits={{op='add',name='Hills'},{op='tool',tool='noise',radius=32,strength=1}}} edits a draft as one step. Use op=select with index (1-based depth first), add, layer (name/opacity/mask/invertMask/blend/hidden/locked), up/down/nest/unnest/group/ungroup/merge/duplicate/delete/lock/hide, tool (optional mesh or texture ID, image='Imports/map.r16' with r16Width and r16Height, PNG or JPEG), replace/remove (operation index), operation (index and action up/down/duplicate/hide/delete), foliage (species table, optional index to update), editFoliage (index and edit={action='single',center={1,0,2}}), removeFoliage (index), settings (material and collision). For Material Studio use tool='attribute',channel='grass',brush={action='pack',channels='r'}.", terrainCall),
	table("terrain.undo", session.Draft, "kaiju.terrain.undo{revision=d.revision} undoes one private patch.", terrainCall),
	table("terrain.redo", session.Draft, "kaiju.terrain.redo{revision=d.revision} redoes one private patch.", terrainCall),
	table("terrain.save", session.Save, "kaiju.terrain.save{revision=d.revision} saves the editable draft after script success. Optional path under database/terrain/ ending in .terrain.json. Read action.path after commit. Separate from compile and Stage edits.", terrainCall),
	table("terrain.compile", session.Save, "kaiju.terrain.compile{revision=d.revision} writes immutable section meshes through the project import and virtual geometry pipeline. Run separately from terrain.save and terrain.place.", terrainCall),
	table("terrain.place", session.Edit, "kaiju.terrain.place{revision=d.revision} places or updates compiled sections and foliage on the current Stage. Use stage:save() for persistence. Compile first in a separate request.", terrainCall),
}

var liveTerrainMethods = []method{
	table("terrain.current", session.Read, "kaiju.terrain.current() copies the active Mesh Terrain workspace including unsaved edits into this script.", terrainCall),
	table("terrain.apply", session.Command, "kaiju.terrain.apply{revision=d.revision} applies a terrain.current draft to the unchanged workspace as one undoable edit. No disk write.", terrainCall),
}

type terrainDraft struct {
	s        *mt.Session
	liveBase string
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
	return Args{"name": s.Doc.Name, "path": s.Path, "revision": TerrainRevision(s), "active": s.Active + 1,
		"vertices": len(s.Mesh.Positions), "triangles": len(s.Mesh.Indices) / 3,
		"placements": len(s.Placements), "layerCount": len(s.Layers()), "dirty": s.Dirty}
}

func terrainInspect(s *mt.Session) Args {
	out := terrainSummary(s)
	species := append([]mt.Foliage{}, s.Doc.Foliage...)
	for i := range species {
		species[i].Pins = nil
		species[i].NextPin = 0
	}
	out["material"], out["collision"], out["foliage"] = s.Doc.Material, s.Doc.Collision, species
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
	layers := []Args{}
	var walk func([]mt.Layer, int)
	walk = func(ls []mt.Layer, depth int) {
		for _, l := range ls {
			ops := append([]mt.Operation{}, l.Operations...)
			for i := range ops {
				ops[i].Source = nil
				ops[i].Raster = nil
			}
			layers = append(layers, Args{"name": l.Name, "depth": depth, "opacity": l.Opacity, "hidden": l.Hidden, "locked": l.Locked, "mask": l.Mask, "blend": l.Blend, "invertMask": l.InvertMask, "operations": ops})
			walk(l.Children, depth+1)
		}
	}
	walk(s.Doc.Layers, 0)
	out["layers"] = layers
	return out
}

// Reading an explicit source does not replace the script draft.
func (t *terrainDraft) read(d *Document, p string) (*mt.Session, error) {
	if p != "" && d.Files != nil {
		return mt.Open(d.Files.Root, p)
	}
	if t.s == nil || p != "" {
		return nil, errors.New("create or open a Mesh Terrain draft, or provide a saved terrain path")
	}
	return t.s, nil
}

func terrainCall(b *batch, name string, a Args) (any, error) {
	t := &b.terrain
	switch name {
	case "terrain.list":
		if len(a) != 0 || b.doc.Files == nil {
			return nil, errors.New("terrain.list requires an open project and no options")
		}
		dir := path.Dir(mt.DefaultPath("Terrain"))
		files, err := fs.ReadDir(b.doc.Files.Root.FS(), dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		paths := []string{}
		for _, entry := range files {
			if n, ok := strings.CutSuffix(entry.Name(), ".terrain.json"); ok && entry.Type().IsRegular() && mt.DefaultPath(n) == path.Join(dir, entry.Name()) {
				paths = append(paths, mt.DefaultPath(n))
			}
		}
		return paths, nil
	case "terrain.tools":
		if len(a) != 0 {
			return nil, errors.New("terrain.tools takes no options")
		}
		return mt.Tools(), nil
	case "terrain.current":
		if len(a) != 0 {
			return nil, errors.New("terrain.current takes no options")
		}
		v, err := b.a.Invoke(b.ctx, name, nil)
		if err != nil {
			return nil, err
		}
		s, ok := v.(*mt.Session)
		if !ok || s == nil {
			return nil, errors.New("no active Mesh Terrain document")
		}
		*t = terrainDraft{s, TerrainRevision(s)}
		return terrainInspect(s), nil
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
		var base mt.Mesh
		var err error
		if opts.Empty {
			if err := materialOptions(name, a, "name", "empty"); err != nil {
				return nil, err
			}
		} else if opts.Mesh != "" {
			if err := materialOptions(name, a, "name", "mesh"); err != nil {
				return nil, err
			}
			base, err = publish.Convert(b.doc.Files, b.doc.Cache, opts.Mesh)
		} else {
			base, err = mt.Grid(opts.Width, opts.Depth, opts.Columns, opts.Rows)
		}
		if err != nil {
			return nil, err
		}
		s, err := mt.New(opts.Name, base)
		if err != nil {
			return nil, err
		}
		*t = terrainDraft{s: s}
		return terrainSummary(s), nil
	case "terrain.inspect", "terrain.open", "terrain.sample":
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
			m := s.Mesh
			i := opts.Vertex - 1
			if i < 0 || i >= len(m.Positions) {
				return nil, errors.New("provide a 1-based vertex index in range")
			}
			weights := map[string]matrix.Float{}
			for name, values := range m.Weights {
				weights[name] = values[i]
			}
			r := Args{"position": m.Positions[i], "normal": m.Normals[i], "weights": weights, "color": matrix.ColorWhite()}
			if len(m.UVs) > 0 {
				r["uv"] = m.UVs[i]
			}
			if len(m.Colors) > 0 {
				r["color"] = m.Colors[i]
			}
			return r, nil
		}
		if opts.Vertex != 0 {
			return nil, errors.New("vertex requires terrain.sample")
		}
		if name == "terrain.open" {
			*t = terrainDraft{s: s}
		}
		return terrainInspect(s), nil
	case "terrain.select_foliage":
		var opts struct {
			Path   string
			Index  int
			Center matrix.Vec3
			Radius matrix.Float
			Lasso  bool
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		s, err := t.read(b.doc, opts.Path)
		if err != nil {
			return nil, err
		}
		if opts.Index < 1 || opts.Index > len(s.Doc.Foliage) || opts.Radius <= 0 {
			return nil, errors.New("provide a valid species index and positive pick radius")
		}
		ids := s.SelectFoliage(opts.Index-1, opts.Center, opts.Radius, opts.Lasso)
		if ids == nil {
			ids = []uint64{}
		}
		return ids, nil
	}
	s := t.s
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
	case "terrain.undo", "terrain.redo":
		if err := materialOptions(name, a); err != nil {
			return nil, err
		}
		if (name == "terrain.undo" && !s.Undo()) || (name == "terrain.redo" && !s.Redo()) {
			return nil, errors.New("empty terrain history")
		}
		return terrainSummary(s), nil
	case "terrain.place":
		if err := materialOptions(name, a); err != nil {
			return nil, err
		}
		return publish.Place(b.doc, &s.Doc)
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
	var opts struct{ Revision, Path string }
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	if b.doc.Files == nil {
		return nil, errors.New("terrain writes require an open project")
	}
	if name == "terrain.save" {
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
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if !b.live {
			release, err := authoring.AcquireEditorLock(d.Files.Root.Name())
			if err != nil {
				return nil, err
			}
			defer release()
		}
		if err := mcp.BeginCommit(ctx); err != nil {
			return nil, err
		}
		if name == "terrain.save" {
			if live, ok := b.a.(interface{ CheckTerrainWrite(string) error }); ok {
				if err := live.CheckTerrainWrite(opts.Path); err != nil {
					return nil, err
				}
			}
			if err := s.Save(d.Files.Root, opts.Path); err != nil {
				return nil, err
			}
			return terrainSummary(s), nil
		}
		result, err := publish.Compile(d, &s.Doc)
		if err != nil {
			return nil, err
		}
		return Args{"ids": result.Assets, "sections": result.Sections, "revision": rev}, nil
	}
	return true, nil
}

func terrainEdit(d *Document, s *mt.Session, a Args) error {
	op, _ := a["op"].(string)
	a = maps.Clone(a)
	delete(a, "op")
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
	case "tool":
		tool, err := terrainTool(d, a)
		if err != nil {
			return err
		}
		return s.Apply(tool)
	case "layer":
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
			if err := materialOptions(op, a, "name", "opacity", "mask", "hidden", "locked", "blend", "invertMask"); err != nil {
				return err
			}
			return materialDecode(a, l)
		})
	case "replace", "remove", "operation":
		i, err := index()
		if err != nil {
			return err
		}
		if op == "replace" {
			tool, err := terrainTool(d, a)
			if err != nil {
				return err
			}
			return s.OperationAction(i, "update", tool)
		}
		var e struct{ Action string }
		if err := materialDecode(a, &e); err != nil {
			return err
		}
		if op == "remove" {
			e.Action = "delete"
		}
		if e.Action == "update" {
			return errors.New("use replace to update an operation")
		}
		return s.OperationAction(i, e.Action, mt.Operation{})
	case "editFoliage":
		i, err := index()
		if err != nil {
			return err
		}
		var e struct{ Edit mt.FoliageEdit }
		if err := materialDecode(a, &e); err != nil {
			return err
		}
		return s.EditFoliage(i, e.Edit)
	case "foliage", "removeFoliage":
		return s.Edit(func(doc *mt.Document) error {
			i := len(doc.Foliage)
			if _, ok := a["index"]; ok || op == "removeFoliage" {
				var err error
				i, err = index()
				if err != nil || i >= len(doc.Foliage) {
					return errors.New("invalid foliage index")
				}
			}
			if op == "removeFoliage" {
				if len(a) != 0 {
					return errors.New("removeFoliage takes only index")
				}
				doc.Foliage = slices.Delete(doc.Foliage, i, i+1)
				return nil
			}
			var e struct{ Species mt.Foliage }
			raw, ok := a["species"].(Args)
			if !ok || len(raw) == 0 {
				return errors.New("provide foliage species settings")
			}
			for k := range raw {
				if strings.EqualFold(k, "pins") || strings.EqualFold(k, "nextPin") {
					return errors.New("use editFoliage for plant placement")
				}
			}
			if i < len(doc.Foliage) {
				e.Species = doc.Foliage[i]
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
		if err := materialOptions(op, a, "material", "collision"); err != nil {
			return err
		}
		return s.Edit(func(doc *mt.Document) error { return materialDecode(a, doc) })
	default:
		return fmt.Errorf("unknown terrain edit %q", op)
	}
}

func terrainTool(d *Document, a Args) (mt.Operation, error) {
	var opts struct {
		mt.Operation
		Mesh, Texture, Image string
		R16Width, R16Height  int
	}
	if err := materialDecode(a, &opts); err != nil {
		return mt.Operation{}, err
	}
	op := opts.Operation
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
	if opts.Texture != "" && opts.Image != "" || op.Raster != nil && (opts.Texture != "" || opts.Image != "") {
		return op, errors.New("choose one of image, texture or raster")
	}
	if opts.Texture != "" {
		if d.Cache == nil {
			return op, errors.New("select a texture in an open project")
		}
		cc, err := d.Cache.Read(opts.Texture)
		if err != nil || !cc.IsTexture() || cc.Missing || !strings.HasPrefix(cc.Path, "Content/") {
			return op, errors.New("expected a project texture ID")
		}
		opts.Image = cc.Path
	}
	ext := strings.ToLower(path.Ext(opts.Image))
	if ext != ".r16" && (opts.R16Width != 0 || opts.R16Height != 0) {
		return op, errors.New("raw dimensions require an R16 image")
	}
	if opts.Image != "" {
		if d.Files == nil || !(strings.HasPrefix(opts.Image, "Content/") || strings.HasPrefix(opts.Image, "Imports/")) || !slices.Contains([]string{".r16", ".png", ".jpg", ".jpeg"}, ext) {
			return op, errors.New("use a project-relative PNG, JPEG or R16 image under Content/ or Imports/")
		}
		if err := db.ValidateSourcePath(d.Files, opts.Image); err != nil {
			return op, err
		}
		f, err := d.Files.Open(opts.Image)
		if err != nil {
			return op, err
		}
		defer f.Close()
		op.Raster, err = mt.ReadRaster(f, ext, opts.R16Width, opts.R16Height)
		if err != nil {
			return op, err
		}
	}
	return op, nil
}
