package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

var materialMethods = []method{
	table("material.clips", session.Read, "kaiju.material.clips{mesh='meshID'} lists skeletal clip names and durations in seconds. Use pose={clip='Walk',time=0.5,loop=true,rootMotion=false} in preview, studio capture, probe or gpu_profile.", materialClips),
	table("material.library", session.Read, "kaiju.material.library{query='glass'} searches presets, layer effects and project materials. After terrain.current, terrain.open or terrain.create, terrainChannels lists ordered weight names and atlas slots. Add a terrain.sample with material.patch.", materialLibrary),
	table("material.style", session.Read, "kaiju.material.style{id='Content/Ice.material'} lists reusable functions, layers, palette and controls. Also accepts preset, variation or draft.", materialCall),
	table("material.operations", session.Read, "kaiju.material.operations{query='noise'} searches graph operations, pins, overloads and stage requirements. Use domain='camera' to list compatible Camera Effect nodes.", materialLibrary),
	table("material.create", session.Draft, "Use Material Studio for editable surface shaders. For full-screen graphs use preset='camera-effect' or 'camera-echo'. Save and bind with render.configure post.passes. Inspect render.camera_passes. kaiju.material.create{preset='vertex-toon',name='Painted'} creates a private draft for a vertex-colored mesh. Inspect material.library and material.operations, then patch, validate, profile and preview on a mesh. Capture studio. Save and apply the returned ID separately. Omit preset for a new solid color, or pass source from inspect.", materialCall),
	table("material.open", session.Draft, "kaiju.material.open{path='Content/Glass.material',compact=true} loads a draft by path, id, variation or preset. Use compact=true on open, current or inspect to omit the full source and large paint textures from the reply.", materialCall),
	table("material.current", session.Read, "kaiju.material.current() loads the unsaved Studio state or headless preview into this script, including revision, session locks, artist protections and source.", materialCall),
	table("material.inspect", session.Read, "kaiju.material.inspect{preset='toon-glass'} or {id='Content/Glass.material'} returns source, layers, locks, protections and revision. Artist protections persist in the material. Also accepts variation, path or open draft.", materialCall),
	table("material.graph", session.Read, "kaiju.material.graph{scope='functionID'} inspects semantic nodes, pins and connections. Omit scope for root. Accepts inspect selectors.", materialCall),
	table("material.patch", session.Draft, "kaiju.material.patch{revision=d.revision,edits={{op='set',id='tint',value={0.1,0.6,1}},{op='layer.add',effect='rim'}}} edits a draft atomically. See material.edits for the operation list. Returns changes and revision.", materialCall),
	table("material.edits", session.Read, "kaiju.material.edits() lists graph, function, parameter, layer, layout and renderer commands for material.patch.", materialCall),
	table("material.expose", session.Draft, "kaiju.material.expose{id='base'} turns a constant into a control. Optional function scope and revision.", materialCall),
	table("material.arrange", session.Draft, "kaiju.material.arrange{nodes={'a','b'}} lays out only those cards. Omit nodes to arrange the entire graph or function scope. Optional revision.", materialCall),
	table("material.validate", session.Read, "kaiju.material.validate{preset='toon-glass'} checks graph, textures and renderer variants. Check valid and diagnostics. Also accepts path, id, variation, open draft or source (including incomplete proposals).", materialBuild),
	table("material.compile", session.Read, "kaiju.material.compile{backend='mesh',stage='fragment'} returns generated source with line mappings. Camera Effect graphs use backend camera and stage compute. Surface backends mesh (default), glsl or wgsl. Omit stage for all. Choose a mesh pass from material.profile().variants including surface (default), picking, shadow or motion.", materialBuild),
	table("material.profile", session.Read, "kaiju.material.profile{} reports optimized operations, texture samples, parameter bytes and renderer variants (static analysis).", materialBuild),
	table("material.preview", session.Command, "kaiju.material.preview{mesh='sphere'} publishes the draft or named variation. Capture target studio. Options shadows, ground, pose={clip=...,time=...}. Live pose={stage=true} on selected mesh or playing=true and speed=1 for a clip. Live options rig='daylight', exposure, node, scope, compare=true and mesh='selected'.", materialCommand),
	table("material.lock", session.Command, "kaiju.material.lock{locks={{kind='parameter',id='tint'}}} adds session protections for the opened material. Kinds node, group, layer, function or parameter. Optional scope per node and revision.", materialCommand),
	table("material.unlock", session.Command, "kaiju.material.unlock{locks={{kind='parameter',id='tint'}}} removes session locks in a separate script. Use all=true to clear session locks. Only the artist can release protections in Studio.", materialCommand),
	table("material.variation", session.Command, "kaiju.material.variation{name='Frost'} stores a private named proposal with its baseline. Use material.open to branch, compare or accept to review.", materialCommand),
	table("material.variations", session.Read, "kaiju.material.variations() lists private named snapshots and revisions.", materialCall),
	table("material.discard", session.Command, "kaiju.material.discard{name='Frost'} removes a private proposal. Optional revision.", materialCommand),
	table("material.compare", session.Read, "kaiju.material.compare{variation='Frost'} compares a draft (or the original baseline) with the proposal. Optional against='Other' for two named variations.", materialReview),
	table("material.accept", session.Draft, "kaiju.material.accept{variation='Frost',paths={'parameter/tint'}} merges selected changes into an open draft. Omit paths to accept everything if conflict-free. Optional revision and proposalRevision. Then preview or save.", materialReview),
	table("material.save", session.Save, "kaiju.material.save{path='Content/Glass.material'} compiles a new asset. Omit path to update opened asset. Optional revision. Read action.id after commit.", materialSave),
	table("material.apply", session.Edit, "kaiju.material.apply{entity=e.id,path='Content/Glass.material'} applies a saved Studio material to a stage mesh as an undoable edit. Or pass id, optional revision.", materialApply),
}

// Snapshots in a session are immutable. Edits return new values and only
// commands publish them, after the entire Lua script and its result succeed.
// A sampled response belongs to the displayed frame only. Edits invalidate it
// automatically, and all save, review and variation paths use State.
func (d materialDraft) previewState() ms.State {
	if d.audition != nil && d.auditionBase == ms.Revision(d.State) {
		return *d.audition
	}
	return d.State
}

type materialDraft struct {
	displayRevision                        string
	input                                  string
	fraction                               matrix.Float
	audition                               *ms.State
	auditionBase                           string
	recipe                                 *ms.Generation
	State                                  ms.State
	ID, Path, BaseRevision, EditorRevision string
	origin                                 ms.State
	fromCurrent                            bool
}
type materialSession struct {
	painter  ms.MaskPainter // disposable replay cache, never part of a draft or variation
	study    studioSettings
	preview  materialDraft
	mesh     string
	variants map[string]materialDraft
	locks    map[string][]ms.Lock
}

func materialDecode(x, dst any) error {
	raw, err := json.Marshal(x)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// JSON decoding into [2]int silently pads or truncates arrays. Reject
// malformed UV rectangles before they can move a brush or a bake.
func materialGridDecode(x, dst any) error {
	obj, ok := x.(Args)
	if !ok {
		return errors.New("expected a mask or recipe table")
	}
	for key, value := range obj {
		tiles := strings.EqualFold(key, "tiles")
		if !tiles && !strings.EqualFold(key, "origin") {
			continue
		}
		var pair []int
		if err := materialDecode(value, &pair); err != nil || len(pair) != 2 {
			return fmt.Errorf("%s needs two integers for U and V", key)
		}
		if tiles && (pair[0] < 1 || pair[1] < 1) {
			return errors.New("tile counts must both be positive")
		}
	}
	return materialDecode(x, dst)
}

// Reject misspelled selectors and review options instead of silently editing
// the wrong draft or accepting more changes than the artist requested.
func materialOptions(name string, a Args, allowed ...string) error {
	for k := range a {
		if k != "revision" && !slices.Contains(allowed, k) {
			return fmt.Errorf("unexpected %s option %q", name, k)
		}
	}
	return nil
}

func (b *batch) resolveMaterial(a Args) (materialDraft, error) {
	var d materialDraft
	var selector, key string
	for _, k := range []string{"preset", "id", "path", "variation"} {
		if v, ok := a[k]; ok {
			if selector != "" {
				return d, errors.New("choose one material selector")
			}
			selector = k
			key, _ = v.(string)
			if key == "" {
				return d, fmt.Errorf("material %s must be nonempty", k)
			}
		}
	}
	var err error
	switch selector {
	case "preset":
		d.State, err = ms.FromPreset(key)
	case "id", "path":
		d.State, d.ID, d.Path, err = b.doc.OpenStudio(key)
		if err == nil {
			d.BaseRevision = ms.Revision(d.State)
		}
	case "variation":
		v, ok := b.studio.variants[key]
		if !ok {
			return d, fmt.Errorf("unknown material variation %q", key)
		}
		v.fromCurrent = false
		return v, nil
	default:
		if b.material.State.Doc.Version == 0 {
			return d, errors.New("load a draft with material.create, open or current in this script")
		}
		return b.material, nil
	}
	d.origin = d.State
	return d, err
}

func materialInfo(d materialDraft, locks []ms.Lock) Args {
	layers := []Args{}
	for _, l := range ms.Layers(d.State.Doc) {
		layers = append(layers, Args{"id": l.ID, "name": l.Name, "function": l.Function, "enabled": l.Enabled, "solo": l.Solo, "blend": l.Blend, "amount": l.Amount, "mask": l.Mask, "local": l.Local})
	}
	return Args{"source": d.State, "layers": layers, "revision": ms.Revision(d.State), "id": d.ID, "path": d.Path,
		"locks": append([]ms.Lock{}, locks...), "protections": append([]ms.Lock{}, d.State.Protections...)}
}

func (b *batch) currentMaterial() (materialDraft, Args, error) {
	if !b.live {
		d := b.studio.preview
		if d.State.Doc.Version == 0 {
			return d, nil, errors.New("no material preview in this session")
		}
		d.origin = d.State
		d.fromCurrent = true
		study := b.studio.study
		ground := study.Shadows
		if study.Ground != nil {
			ground = *study.Ground
		}
		meta := Args{"mesh": b.studio.mesh, "shadows": study.Shadows, "ground": ground}
		if study.Pose != nil {
			meta["pose"] = *study.Pose
		}
		return d, meta, nil
	}
	raw, err := b.a.Invoke(b.ctx, "material.current", nil)
	if err != nil {
		return materialDraft{}, nil, err
	}
	info, _ := raw.(Args)
	state, ok := info["state"].(ms.State)
	if !ok {
		return materialDraft{}, nil, errors.New("missing Studio source")
	}
	d := materialDraft{State: state, origin: state, EditorRevision: ms.Revision(state), fromCurrent: true}
	d.displayRevision, _ = info["displayRevision"].(string)
	if d.displayRevision == "" {
		d.displayRevision = d.EditorRevision
	}
	if sample, ok := info["sample"].(ms.State); ok {
		d.audition = &sample
		d.auditionBase = d.EditorRevision
		d.input, _ = info["input"].(string)
		d.fraction, _ = info["fraction"].(matrix.Float)
	}
	d.ID, _ = info["id"].(string)
	d.Path, _ = info["path"].(string)
	d.BaseRevision, _ = info["baseRevision"].(string)
	meta := Args{}
	for _, key := range []string{"dirty", "build", "active", "mesh", "rig", "exposure", "compare", "node", "scope", "pose", "playing", "speed", "ground", "shadows", "clips"} {
		meta[key] = info[key]
	}
	return d, meta, nil
}

func newMaterial(a Args) (materialDraft, error) {
	var s ms.State
	var err error
	switch {
	case a["preset"] != nil:
		if a["source"] != nil {
			return materialDraft{}, errors.New("choose preset or source")
		}
		preset, _ := a["preset"].(string)
		s, err = ms.FromPreset(preset)
	case a["source"] != nil:
		err = materialDecode(a["source"], &s)
		if err == nil {
			err = ms.ValidateSource(s)
		}
	default:
		s = ms.State{Doc: materials.New("New Material", materials.DomainUnlit), Blend: "opaque", Cutoff: .5}
		s.Doc.Nodes = []materials.Node{materials.Constant("base", materials.Color, 1, 1, 1)}
		s.Doc.Outputs["color"] = "base"
	}
	if err != nil {
		return materialDraft{}, err
	}
	if a["name"] != nil {
		s.Doc.Name, _ = a["name"].(string)
	}
	if err = ms.ValidateName(s.Doc.Name); err != nil {
		return materialDraft{}, err
	}
	return materialDraft{State: s, origin: s}, nil
}

func materialCall(b *batch, name string, a Args) (any, error) {
	var d materialDraft
	var err error
	var meta Args
	var keys []string
	switch name {
	case "material.create":
		keys = []string{"preset", "name", "source"}
	case "material.open", "material.inspect", "material.style", "material.graph":
		keys = []string{"id", "path", "preset", "variation"}
		if name == "material.graph" {
			keys = append(keys, "scope")
		}
	case "material.patch":
		keys = []string{"edits"}
	case "material.expose":
		keys = []string{"scope", "id"}
	case "material.arrange":
		keys = []string{"scope", "nodes"}
	}
	if name == "material.open" || name == "material.current" || name == "material.inspect" {
		keys = append(keys, "compact")
		if _, ok := a["compact"].(bool); !ok && a["compact"] != nil {
			return nil, errors.New("compact must be a boolean")
		}
	}
	if err = materialOptions(name, a, keys...); err != nil {
		return nil, err
	}
	switch name {
	case "material.edits":
		return materialEditGuide, nil
	case "material.variations":
		out := []Args{}
		for _, k := range slices.Sorted(maps.Keys(b.studio.variants)) {
			v := b.studio.variants[k]
			out = append(out, Args{"name": k, "id": v.ID, "path": v.Path, "revision": ms.Revision(v.State), "baseline": ms.Revision(v.origin)})
		}
		return out, nil
	case "material.current":
		d, meta, err = b.currentMaterial()
	case "material.create":
		d, err = newMaterial(a)
	case "material.open", "material.inspect", "material.graph", "material.style":
		d, err = b.resolveMaterial(a)
	default:
		return materialPatch(b, name, a)
	}
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	info := materialInfo(d, b.studio.locks[d.ID])
	if materials.SupportsBakeOutput(d.State.Doc.Domain) {
		_, _, err := d.State.CompileBakeInputs()
		bake := Args{"valid": err == nil}
		if err != nil {
			bake["diagnostic"] = err.Error()
		}
		info["bakeOutput"] = bake
	}
	if a["compact"] == true {
		delete(info, "source")
		masks := []Args{}
		for _, mask := range d.State.Masks {
			masks = append(masks, maskSummary(mask))
		}
		info["masks"] = masks
	}
	switch name {
	case "material.graph":
		scope, _ := a["scope"].(string)
		nodes, err := ms.InspectGraph(d.State, scope)
		if err != nil {
			return nil, err
		}
		delete(info, "source")
		info["scope"], info["nodes"] = scope, nodes
	case "material.style":
		delete(info, "source")
		info["domain"], info["blend"], info["controls"] = d.State.Doc.Domain, d.State.Blend, d.State.Doc.Parameters
		info["twoSided"] = d.State.TwoSided
		palette := Args{}
		for _, p := range d.State.Doc.Parameters {
			if p.Type == materials.Color {
				palette[p.ID] = p.Default
			}
		}
		info["palette"] = palette
		functions := []Args{}
		for _, f := range d.State.Doc.Functions {
			functions = append(functions, Args{"id": f.ID, "label": f.Label, "inputs": f.Inputs, "output": f.Output})
		}
		info["functions"] = functions
	case "material.current", "material.open", "material.create":
		b.material = d
		maps.Copy(info, meta)
	}
	return info, nil
}

func materialRevision(a Args, d materialDraft) error {
	if a["revision"] != nil && a["revision"] != ms.Revision(d.State) {
		return errors.New("material revision changed, inspect again")
	}
	return nil
}

func materialPatch(b *batch, name string, a Args) (any, error) {
	d, err := b.resolveMaterial(nil)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	var edits []ms.Edit
	if name == "material.patch" {
		raw, ok := a["edits"].([]any)
		if !ok || len(raw) == 0 || len(raw) > 256 {
			return nil, errors.New("provide 1..256 material edits")
		}
		for _, e := range raw {
			if item, ok := e.(Args); ok && item["op"] == "set" {
				switch item["value"].(type) {
				case float64, int64, int, json.Number:
					item["value"] = []any{item["value"]}
				}
			}
		}
		if err = materialDecode(raw, &edits); err != nil {
			return nil, err
		}
	} else {
		opts := maps.Clone(a)
		if opts == nil {
			opts = Args{}
		}
		delete(opts, "revision")
		opts["op"] = strings.TrimPrefix(name, "material.")
		if err = materialDecode([]Args{opts}, &edits); err != nil {
			return nil, err
		}
	}
	for i := range edits {
		if edits[i].Op == "terrain.sample" {
			if b.terrain.s == nil {
				return nil, errors.New("call terrain.current, terrain.open or terrain.create before sampling terrain channels")
			}
			edits[i].TerrainChannels = b.terrain.s.Doc.BuildProfile().ChannelNames()
		}
	}
	next, err := ms.Patch(d.State, edits, b.studio.locks[d.ID], func(key string) (ms.State, error) {
		s, _, _, err := b.doc.OpenStudio(key)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	b.material.State = next
	return Args{"revision": ms.Revision(next), "changes": materialChanges(ms.Compare(d.State, next))}, nil
}

var materialEditGuide = Args{
	"terrain.sample":                    "id, source=channel name from material.library().terrainChannels, optional position={x,y}. Inserts a scalar in the main graph. Wire at least one channel on each atlas page into the material before publishing.",
	"rvt.sample":                        "id and optional position={x,y}. Inserts editable runtime virtual texture nodes. Connect id..'Color', 'Normal', 'Roughness', 'Specular', 'Height', 'Mask', 'Displacement' and 'Valid' to your graph.",
	"bake.output":                       "Wire available material channels to empty Bake Output pins. Connect target=@output pins bake_albedo, bake_emission, bake_metallic, bake_opacity, bake_normal or bake_position to override individual GI inputs. Connect bake_time to a constant snapshot time in seconds.",
	"rvt.output":                        "Wire available surface color, normal and roughness to empty RVT Output pins. Use connect with target=@output for individual rvt_color, rvt_normal, rvt_roughness, rvt_specular, rvt_height, rvt_mask and rvt_displacement pins.",
	"lighting.set":                      "lighting={layer,axis,stops}",
	"mask.set":                          "mask={layer,resolution=512,origin={0,0},tiles={2,1},strokes={{points={{0.9,0.5},{1.1,0.5}},pressure={0.5,1},radius=0.05,hardness=0.7,strength=1,spacing=0.2}}}",
	"response.set":                      "response={id,tracks}",
	"settings":                          "settings={name,domain,blend,twoSided,pbr,shadows,skinned,cutoff} (partial). Choose opaque, masked, transparent or additive. Set twoSided=true to draw back faces.",
	"set":                               "id, value=number or array, or asset for a texture",
	"parameter.add / parameter.replace": "parameter={id,type,default,asset,label,group,description,range}",
	"parameter.remove / layer.remove / layer.local / function.remove / node.remove / expose": "id",
	"parameter.move / layer.move":            "id, index (1-based)",
	"layer.add":                              "effect from material.library",
	"layer.set":                              "id, layer={name,enabled,solo,blend,amount,mask} (partial)",
	"ramp.add":                               "effect=curve or gradient",
	"stack.import / function.import":         "asset=project id or path, id for function",
	"function.add / function.replace":        "function={id,inputs,nodes,result,output,label} (use ['function'] in Lua)",
	"node.add / node.replace":                "node={id,op,args,ref,type,value,label,role,position}. Optional scope=functionID for graph edits.",
	"node.move":                              "id, position={x,y}",
	"connect / disconnect / route / unroute": "target=nodeID or @output, pin=name, source=nodeID for connect, position={x,y} for route",
	"function.collapse / group.add":          "nodes={nodeID,...}, label for group",
	"group.remove":                           "label",
	"arrange":                                "optional scope and nodes (IDs to arrange without moving other cards)",
}

func materialLibrary(b *batch, name string, a Args) (any, error) {
	query, _ := a["query"].(string)
	match := func(parts ...string) bool {
		return strings.Contains(strings.ToLower(strings.Join(parts, " ")), strings.ToLower(query))
	}
	if name == "material.operations" {
		ops := []materials.Operation{}
		domain, _ := a["domain"].(string)
		if domain != "" && domain != string(materials.DomainCamera) {
			return nil, errors.New("use domain='camera' or omit domain to list all operations")
		}
		for _, op := range materials.Operations() {
			if domain != "" && !materials.AllowedInDomain(materials.Domain(domain), op.Name) {
				continue
			}
			if match(op.Name, op.Category, op.Description, strings.Join(op.Aliases, " ")) {
				ops = append(ops, op)
			}
		}
		return ops, nil
	}
	presets, effects, project := []Args{}, []Args{}, []Args{}
	for _, p := range ms.Presets() {
		if match(p.ID, p.Name, p.Category, p.Description) {
			presets = append(presets, Args{"id": p.ID, "name": p.Name, "category": p.Category, "description": p.Description, "blend": p.Blend, "pbr": p.PBR})
		}
	}
	for _, e := range ms.Effects() {
		if match(e.ID, e.Name, e.Category, e.Description) {
			effects = append(effects, Args{"id": e.ID, "name": e.Name, "category": e.Category, "description": e.Description})
		}
	}
	if b.doc.Cache != nil {
		for _, cc := range b.doc.Cache.List() {
			if cc.Config.Type == "Material" && !cc.Missing && !cc.Virtual && match(cc.Path, cc.Config.Name, cc.Id()) {
				project = append(project, Args{"id": cc.Id(), "path": cc.Path, "name": cc.Config.Name})
			}
		}
		slices.SortFunc(project, func(x, y Args) int { return strings.Compare(x["path"].(string), y["path"].(string)) })
	}
	channels := []ms.TerrainChannel{}
	if b.terrain.s != nil {
		for _, slot := range ms.TerrainChannels(b.terrain.s.Doc.BuildProfile().ChannelNames()) {
			if match("Mesh Terrain weights", slot.Name, slot.Texture, slot.Component) {
				channels = append(channels, slot)
			}
		}
	}
	return Args{"presets": presets, "effects": effects, "project": project, "terrainChannels": channels}, nil
}
