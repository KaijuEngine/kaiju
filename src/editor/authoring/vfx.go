package authoring

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/vfxdoc"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// VFXDraft is a private copy of a .vfx source. The editor can seed Data
// with unsaved work and Baseline with the last file it read. Both slices
// are immutable. Copying the draft is enough to fork a variation.
type VFXDraft struct {
	Data, Baseline []byte
	Path, ID       string
	owner          *pfs.FileSystem
	save           bool
}

const maxVFXSource = 1 << 20

func checkVFXPath(d *Document, file string) error {
	if d == nil || d.Files == nil || d.Cache == nil {
		return errors.New("VFX assets require a project")
	}
	if !strings.HasPrefix(file, pfs.ContentFolder+"/") || path.Ext(file) != ".vfx" {
		return errors.New("expected a .vfx file under Content/")
	}
	return db.ValidateSourcePath(d.Files, file)
}

func readVFXSource(d *Document, file string) ([]byte, error) {
	if err := checkVFXPath(d, file); err != nil {
		return nil, err
	}
	f, err := d.Files.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxVFXSource+1))
}

func openVFX(d *Document, file, id string) (VFXDraft, error) {
	var v VFXDraft
	if d == nil || d.Files == nil || d.Cache == nil {
		return v, errors.New("opening VFX requires a project")
	}
	if (file == "") == (id == "") {
		return v, errors.New("specify one VFX path or id")
	}
	cc, err := d.asset(cmp.Or(file, id), "Effect")
	if err != nil {
		return v, err
	}
	if cc.Virtual || cc.Product != "" || file != "" && cc.Path != file || id != "" && cc.Id() != id {
		return v, errors.New("expected a VFX source path or asset ID")
	}
	data, err := readVFXSource(d, cc.Path)
	if err != nil {
		return v, err
	}
	return VFXDraft{Data: data, Baseline: data, ID: cc.Id(), Path: cc.Path, owner: d.Files}, nil
}

// Edited sources use the original JSON tree, never the expanded effect.
// Keep exact numbers, including uint64 seeds above Lua's signed range.
func vfxObject(data []byte) (args, error) {
	var obj args
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, errors.New("expected a VFX source object")
	}
	return obj, nil
}

func encodeVFX(obj args) ([]byte, error) {
	// Lua sends empty tables as objects. An empty array explicitly clears
	// the corresponding inherited recipe field.
	clearArrays := func(obj args, keys ...string) {
		for _, key := range keys {
			if m, ok := obj[key].(args); ok && len(m) == 0 {
				obj[key] = []any{}
			}
		}
	}
	normalize := func(raw any) {
		l, _ := raw.(args)
		clearArrays(l, "motion", "events", "bindings")
		emission, _ := l["emission"].(args)
		clearArrays(emission, "bursts", "triangles", "path")
		appearance, _ := l["appearance"].(args)
		clearArrays(appearance, "sizeKeys", "colorKeys", "opacityKeys")
	}
	clearArrays(obj, "parameters")
	layers, _ := obj["layers"].([]any)
	for _, layer := range layers {
		normalize(layer)
	}
	recipes, _ := obj["recipes"].(args)
	for _, recipe := range recipes {
		normalize(recipe)
	}
	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return nil, err
	}
	// A densely sampled surface can fit the source budget when whitespace
	// around the vectors is omitted. The caller still checks the final size.
	if len(data) >= maxVFXSource {
		return json.Marshal(obj)
	}
	return append(data, '\n'), nil
}

func vfxSource(value any) ([]byte, error) {
	switch src := value.(type) {
	case string:
		return []byte(src), nil
	case args:
		return encodeVFX(src)
	default:
		return nil, errors.New("expected source as .vfx JSON text or a table")
	}
}

func createVFX(a args) ([]byte, error) {
	if src, ok := a["source"]; ok {
		if a["recipe"] != nil || a["preset"] != nil || a["name"] != nil || a["layer"] != nil {
			return nil, errors.New("provide a complete source, a preset or a layer recipe")
		}
		return vfxSource(src)
	}
	name, _ := a["name"].(string)
	recipe, _ := a["recipe"].(string)
	layer, _ := a["layer"].(string)
	preset, _ := a["preset"].(string)
	if recipe == "builtin/campfire" && preset == "" {
		preset, recipe = "campfire", ""
	}
	if preset != "" {
		if layer != "" || recipe != "" {
			return nil, errors.New("a VFX preset already defines its layers and recipes")
		}
		data, err := vfx.PresetSource(preset)
		if err != nil || name == "" {
			return data, err
		}
		obj, err := vfxObject(data)
		if err != nil {
			return nil, err
		}
		obj["name"] = name
		return encodeVFX(obj)
	}
	recipe = cmp.Or(recipe, "builtin/sparks")
	name = cmp.Or(name, "New effect")
	if layer == "" {
		base := path.Base(recipe)
		layer = strings.ToUpper(base[:1]) + base[1:]
	}
	return encodeVFX(args{"version": vfx.Version, "name": name,
		"layers": []any{args{"name": layer, "recipe": recipe}}})
}

// Merge nested objects by field. Arrays and flipbook layouts are atomic,
// just like recipe overrides in vfx.Decode.
func mergeVFX(dst, patch args) {
	for k, value := range patch {
		child, _ := dst[k].(args)
		if fields, ok := value.(args); ok && child != nil && k != "flipbook" {
			mergeVFX(child, fields)
		} else {
			dst[k] = value
		}
	}
}

func (v *VFXDraft) edit(name string, a args) ([]byte, error) {
	obj, err := vfxObject(v.Data)
	if err != nil {
		return nil, err
	}
	layers, _ := obj["layers"].([]any)
	if name == "vfx.add" {
		obj["layers"] = append(layers, a)
		return encodeVFX(obj)
	}
	target := obj
	if _, specified := a["layer"]; specified || name == "vfx.remove" {
		layer, _ := a["layer"].(string)
		i := slices.IndexFunc(layers, func(raw any) bool {
			l, _ := raw.(args)
			return l["name"] == layer
		})
		if i < 0 {
			return nil, fmt.Errorf("no VFX layer %q", layer)
		}
		if name == "vfx.remove" {
			obj["layers"] = slices.Delete(layers, i, i+1)
			return encodeVFX(obj)
		}
		target = layers[i].(args)
	}
	set, ok := a["set"].(args)
	if !ok || len(set) == 0 {
		return nil, errors.New("vfx.patch requires a nonempty set table")
	}
	mergeVFX(target, set)
	return encodeVFX(obj)
}

// Snapshot the CPU geometry directly in the draft. The potentially large
// triangle list never needs to round-trip through the Lua VM.
func (v *VFXDraft) bakeSurface(d *Document, a args) ([]byte, int, error) {
	layer, _ := a["layer"].(string)
	mesh, _ := a["mesh"].(string)
	if layer == "" || mesh == "" {
		return nil, 0, errors.New("vfx.bake_surface requires layer and mesh")
	}
	if d == nil {
		d = &Document{} // Built-in primitives require no project assets.
	}
	verts, indices, err := d.Geometry(mesh)
	if err != nil {
		return nil, 0, err
	}
	points, err := effects.BakeSurfaceData(verts, indices)
	if err != nil {
		return nil, 0, err
	}
	// Clear even an inherited path. Leave timing and launch controls intact.
	emission := args{"shape": "surface", "triangles": points, "path": []any{}}
	data, err := v.edit("vfx.patch", args{"layer": layer, "set": args{"emission": emission}})
	return data, len(points) / 3, err
}

// Revision identifies the exact authored bytes, including recipe metadata.
func (v *VFXDraft) Revision() string { return fmt.Sprintf("%x", sha256.Sum256(v.Data)) }

func (v *VFXDraft) info(report vfx.Report) args {
	// The asset omits zero-valued fields. Always expose meaningful zeros
	// to a script that wants to inspect or edit a declaration in place.
	parameters := make([]args, len(report.Parameters))
	for i, p := range report.Parameters {
		def := args{"name": p.Name, "type": p.Type}
		switch p.Type {
		case "float":
			def["min"], def["max"], def["default"] = p.Min, p.Max, p.Default
		case "color":
			def["color"] = p.Color
		case "vector":
			def["vector"] = p.Vector
		}
		parameters[i] = def
	}
	return args{"path": v.Path, "id": v.ID, "new": v.ID == "", "revision": v.Revision(),
		"valid": true, "name": report.Name, "capacity": report.Capacity, "layers": report.Layers, "parameters": parameters,
		"textures": report.Textures, "meshes": report.Meshes, "renderCapacity": report.RenderCapacity}
}

// Reject misspelled selectors rather than accidentally acting on the active
// effect, in particular when a caller meant to save to a different path.
var vfxFields = map[string][]string{
	"vfx.compose":       {"source", "preset", "path", "group", "layer", "revision"},
	"vfx.recipe":        {"layer", "name", "action", "revision"},
	"vfx.open":          {"path", "id"},
	"vfx.create":        {"path", "name", "layer", "recipe", "preset", "source"},
	"vfx.inspect":       {"path", "id", "layer", "source"},
	"vfx.validate":      {"path", "id", "layer", "source"},
	"vfx.source":        {"path", "id"},
	"vfx.patch":         {"layer", "set", "revision"},
	"vfx.bake_surface":  {"layer", "mesh", "revision"},
	"vfx.bake_platform": {"platform", "revision"},
	"vfx.remove":        {"layer", "revision"},
	"vfx.replace":       {"source", "revision"},
	"vfx.save":          {"path", "revision"},
}

func checkVFXArgs(name string, a args) error {
	if name == "vfx.add" {
		return nil // Whole layer checked by the effect compiler.
	}
	fields, ok := vfxFields[name]
	if !ok {
		return fmt.Errorf("unknown VFX operation %q", name)
	}
	for key, value := range a {
		if !slices.Contains(fields, key) {
			return fmt.Errorf("%s: unexpected field %q", name, key)
		}
		if key != "source" && key != "set" {
			if s, ok := value.(string); !ok || strings.TrimSpace(s) == "" {
				return fmt.Errorf("%s: expected nonempty string %q", name, key)
			}
		}
	}
	return nil
}

// Call stages changes on a copy. An invalid edit never replaces the previous
// source, even if the Lua caller catches the error and keeps working.
func (v *VFXDraft) Call(ctx context.Context, d *Document, name string, a args) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if v.save {
		return nil, errors.New("VFX save already requested")
	}
	if err := checkVFXArgs(name, a); err != nil {
		return nil, err
	}
	file, _ := a["path"].(string)
	id, _ := a["id"].(string)
	next := *v
	var err error
	var triangleCount int
	switch name {
	case "vfx.open":
		next, err = openVFX(d, file, id)
	case "vfx.create":
		next = VFXDraft{Path: file}
		if file != "" {
			if err := checkVFXPath(d, file); err != nil {
				return nil, err
			}
			if _, err := d.Files.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
				if err != nil {
					return nil, err
				}
				return nil, errors.New("VFX source exists, use vfx.open")
			}
		}
		if d != nil {
			next.owner = d.Files
		}
		next.Data, err = createVFX(a)
	case "vfx.inspect", "vfx.source", "vfx.validate":
		if file != "" || id != "" {
			if _, ok := a["source"]; ok {
				return nil, errors.New("choose a VFX asset or a source")
			}
			next, err = openVFX(d, file, id)
		} else if raw, ok := a["source"]; ok {
			next = VFXDraft{}
			next.Data, err = vfxSource(raw)
		}
	default:
		if len(v.Data) == 0 {
			return nil, errors.New("open or create a VFX draft first")
		}
		if rev, ok := a["revision"]; ok && name != "vfx.add" && rev != v.Revision() {
			return nil, errors.New("VFX revision changed, refresh the draft")
		}
		switch name {
		case "vfx.add", "vfx.remove", "vfx.patch":
			next.Data, err = v.edit(name, a)
		case "vfx.compose", "vfx.recipe":
			next.Data, err = v.production(d, name, a)
		case "vfx.bake_surface":
			next.Data, triangleCount, err = v.bakeSurface(d, a)
		case "vfx.bake_platform":
			platform, _ := a["platform"].(string)
			next.Data, err = vfx.BakePlatform(v.Data, platform)
		case "vfx.replace":
			next.Data, err = vfxSource(a["source"])
		case "vfx.save":
			if file != "" && file != v.Path {
				next.Path, next.ID, next.Baseline = file, "", nil
			}
			if err := checkVFXPath(d, next.Path); err != nil {
				return nil, err
			}
			if v.owner != nil && v.owner != d.Files {
				return nil, errors.New("VFX draft belongs to another project session")
			}
			next.save, next.owner = true, d.Files
		}
	}
	if err != nil {
		return nil, err
	}
	if len(next.Data) == 0 {
		return nil, errors.New("open or create a VFX draft first")
	}
	if len(next.Data) > maxVFXSource {
		return nil, errors.New("VFX source exceeds 1 MiB")
	}
	switch name {
	case "vfx.remove", "vfx.patch", "vfx.replace", "vfx.bake_surface", "vfx.bake_platform":
		if err := vfxdoc.CheckLocks(v.Data, next.Data); err != nil {
			return nil, err
		}
	}
	report, err := vfx.Validate(next.Data)
	if err != nil {
		return nil, err
	}
	info := next.info(report)
	if triangleCount != 0 {
		info["triangleCount"] = triangleCount
	}
	switch name {
	case "vfx.source":
		return string(next.Data), nil
	case "vfx.inspect", "vfx.validate":
		var header struct {
			Seed    uint64                  `json:"seed"`
			Wind    matrix.Vec3             `json:"wind"`
			Markers map[string]matrix.Float `json:"markers"`
		}
		header.Markers = make(map[string]matrix.Float)
		if err := json.Unmarshal(next.Data, &header); err != nil {
			return nil, err
		}
		info["seed"], info["wind"], info["markers"] = header.Seed, header.Wind, header.Markers
		if key, ok := a["layer"].(string); ok {
			effect, err := vfx.Decode(next.Data)
			if err != nil {
				return nil, err
			}
			l, ok := effect.Layer(key)
			if !ok {
				return nil, fmt.Errorf("no VFX layer %q", key)
			}
			info["layer"] = l
		}
	default:
		*v = next
	}
	return info, nil
}

// Save runs only at script commit, under the project's writer lock. Check
// both file identity and bytes so moving, recreating or editing the source
// while a draft is open never redirects the write.
func (v *VFXDraft) Save(ctx context.Context, d *Document) (args, error) {
	if !v.save || d == nil || v.owner != d.Files {
		return nil, errors.New("no VFX save requested for this project session")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	if err := checkVFXPath(d, v.Path); err != nil {
		return nil, err
	}
	out := args{"path": v.Path}
	if v.ID == "" {
		cc, err := db.CreateDocumentAt(d.Files, d.Cache, v.Path, v.Data)
		if err != nil {
			return nil, err
		}
		v.ID = cc.Id()
		out["ids"] = []string{v.ID}
	} else {
		folder := path.Dir(v.Path)
		key := db.ManifestPath(folder)
		d.Files.Lock(key)
		defer d.Files.Unlock(key)
		cc, err := d.Cache.Read(v.ID)
		if err != nil || cc.Path != v.Path || cc.Config.Type != "Effect" {
			return nil, errors.New("VFX source moved, reopen it")
		}
		manifest, err := db.ReadManifest(d.Files, folder)
		if err != nil {
			return nil, err
		}
		current, err := readVFXSource(d, v.Path)
		if err != nil {
			return nil, err
		}
		if manifest.Files[path.Base(v.Path)].ID != v.ID || !bytes.Equal(current, v.Baseline) {
			return nil, errors.New("VFX source changed on disk, reopen it or save a copy")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := d.Cache.WriteDocument(d.Files, v.ID, v.Data); err != nil {
			return nil, err
		}
		out["updated"] = true
	}
	v.Baseline, v.save = v.Data, false
	out["id"] = v.ID
	return out, nil
}
