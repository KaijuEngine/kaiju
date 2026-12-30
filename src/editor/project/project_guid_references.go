package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/vfx"
)

// Prepare one edit per owning file. Reference viewer children describe locations
// inside an owner (including entity IDs), not additional files to open.
func (p *Project) guidReferenceEdit(cc db.CachedContent, change ContentGuidChange) (guidFile, bool, error) {
	var edit guidFile
	from := change.From
	if cc.Config.Mesh != nil {
		for _, sub := range cc.Config.Mesh.Submeshes {
			if sub.Material == from {
				return edit, true, nil
			}
		}
	}
	switch cc.Config.Type {
	case "Texture", "SVG", "Music", "Sound", "Font", "Spv":
		return edit, false, nil
	}
	data, err := p.fileSystem.ReadFile(cc.ContentPath())
	if err != nil {
		return edit, false, err
	}
	if !bytes.Contains(data, []byte(from)) && !bytes.Contains(data, []byte(`\u`)) {
		return edit, false, nil
	}
	var out []byte
	switch cc.Config.Type {
	case "Html", "Kui", "Css":
		out = change.rewriteMarkup(data, cc.Config.Type != "Css")
	case "Stage", "Template", "Shader", "Material", "TableOfContents", "ShaderPipeline", "RenderPass", "Motion":
		var root map[string]any
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if !json.Valid(data) {
			return edit, false, fmt.Errorf("invalid %s JSON", cc.Config.Type)
		}
		if err := dec.Decode(&root); err != nil {
			return edit, false, err
		}
		walker := guidFields{project: p, change: change}
		walker.visit(root, cc.Config.Type, cc.Id() == from)
		if walker.unknown {
			return edit, true, nil
		}
		if !walker.changed {
			return edit, false, nil
		}
		out, err = json.Marshal(root)
		if err != nil {
			return edit, false, err
		}
		if cc.Config.Type == "Motion" {
			if _, _, err := motiondoc.References(out); err != nil {
				return edit, false, err
			}
		}
	default:
		blocked, err := unsupportedGuidReference(cc.Config.Type, data, from)
		return edit, blocked, err
	}
	if !bytes.Equal(data, out) {
		edit.original = data
		edit.data = out
	}
	return edit, false, nil
}

// Keep unrecognized fields and JSON numbers intact. Only visit ID-bearing
// fields; a name, entity ID or arbitrary string can equal the old asset ID.
type guidFields struct {
	project          *Project
	change           ContentGuidChange
	changed, unknown bool
}

func (w *guidFields) value(v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	if s == w.change.From || kaiju_mesh.ParseMeshRef(s).Asset == w.change.From {
		w.changed = true
		return w.change.To + s[len(w.change.From):]
	}
	return s
}

func (w *guidFields) fields(obj map[string]any, keys ...string) {
	for _, key := range keys {
		if v, ok := obj[key]; ok {
			obj[key] = w.value(v)
		}
	}
}

func objects(v any, visit func(map[string]any)) {
	list, _ := v.([]any)
	for _, entry := range list {
		if obj, ok := entry.(map[string]any); ok {
			visit(obj)
		}
	}
}

func (w *guidFields) visit(root map[string]any, kind string, own bool) {
	if own {
		w.fields(root, "ContentID")
	}
	switch kind {
	case "Motion":
		if script, _ := root["script"].(string); strings.Contains(script, w.change.From) {
			// Lua is source code. Do not silently rename literals inside it.
			w.unknown = true
		}
		objects(root["shapes"], w.motionShape)
	case "Stage":
		if own {
			w.fields(root, "Id")
		}
		for _, key := range []string{"Meshes", "Materials", "Textures"} {
			arr, _ := root[key].([]any)
			for i := range arr {
				arr[i] = w.value(arr[i])
			}
		}
		objects(root["Entities"], w.entity)
	case "Template":
		w.entity(root)
	case "Material":
		studio, _ := root["Studio"].(map[string]any)
		doc, _ := studio["document"].(map[string]any)
		objects(doc["parameters"], func(p map[string]any) { w.fields(p, "asset") })
		w.fields(root, "Shader", "MotionShader", "ShaderPipeline", "RenderPass", "PrepassMaterial")
		overrides, _ := root["ViewModeOverrides"].(map[string]any)
		for k, v := range overrides {
			overrides[k] = w.value(v)
		}
		objects(root["Textures"], func(obj map[string]any) { w.fields(obj, "Texture") })
	case "Shader":
		for _, key := range []string{"Vertex", "Fragment", "TessellationControl", "TessellationEvaluation", "Compute", "Geometry"} {
			w.fields(root, key, key+"Spv")
		}
	case "TableOfContents":
		entries, _ := root["Entries"].(map[string]any)
		for _, entry := range entries {
			obj, _ := entry.(map[string]any)
			w.fields(obj, "Id")
		}
	}
}

func (w *guidFields) motionShape(obj map[string]any) {
	switch obj["type"] {
	case "image":
		if key, _ := obj["key"].(string); key == w.change.From && !motiondoc.StockImage(key) {
			// Stock media would take precedence over the renamed project ID.
			if motiondoc.StockImage(w.change.To) {
				w.unknown = true
				return
			}
			w.fields(obj, "key")
		}
	case "instance":
		w.fields(obj, "asset")
	case "group":
		objects(obj["children"], w.motionShape)
	}
}

func (w *guidFields) entity(obj map[string]any) {
	w.fields(obj, "Mesh", "Material", "TemplateId")
	textures, _ := obj["Textures"].([]any)
	for i := range textures {
		textures[i] = w.value(textures[i])
	}
	for _, key := range []string{"Data", "DataBinding"} {
		objects(obj[key], func(binding map[string]any) {
			name, _ := binding["RegistraionKey"].(string)
			version := 0
			if raw, exists := binding["Version"]; exists {
				if n, err := strconv.Atoi(fmt.Sprint(raw)); err == nil {
					version = n
				} else {
					version = -1
				}
			}
			fields, _ := binding["Fields"].(map[string]any)
			schema := w.project.referenceSchema(name)
			for field, v := range fields {
				f, known := schema.SavedField(version, field)
				if known && f.Composite() {
					if !f.Contains(component_schema.Content) {
						continue
					}
					fields[field] = f.MapLeaves(field, v, func(_ string, c component_schema.Field, x any) any {
						if c.Kind == component_schema.Content {
							return w.value(x)
						}
						return x
					})
					continue
				}
				s, ok := v.(string)
				if !ok || kaiju_mesh.ParseMeshRef(s).Asset != w.change.From {
					continue
				}
				if !known {
					w.unknown = true
				} else if f.Kind == component_schema.Content {
					fields[field] = w.value(v)
				}
			}
		})
	}
	objects(obj["Kids"], w.entity)
	objects(obj["Children"], w.entity)
}

func unsupportedGuidReference(kind string, data []byte, id string) (bool, error) {
	switch kind {
	case "Mesh":
		if kaiju_mesh.IsGLB(data) {
			return kaiju_mesh.GLBReferencesAsset(data, id)
		}
		set, err := kaiju_mesh.DeserializeSet(data)
		if err != nil {
			return false, err
		}
		for _, m := range set.Meshes {
			if m.Material == id {
				return true, nil
			}
			for _, tex := range m.Textures {
				if filepath.Base(tex) == id {
					return true, nil
				}
			}
		}
	case "Animation":
		// Animation slots and cue arguments are not Content IDs.
		return false, nil
	case "Effect":
		report, err := vfx.Validate(data)
		if err != nil {
			return false, err
		}
		return slices.Contains(report.Textures, id) || slices.ContainsFunc(report.Meshes, func(ref string) bool {
			return kaiju_mesh.ParseMeshRef(ref).Asset == id
		}), nil
	case "RenderPass":
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			return false, err
		}
		return containsGuid(doc, id), nil
	default:
		return strings.Contains(string(data), id), nil
	}
	return false, nil
}

func containsGuid(v any, id string) bool {
	switch value := v.(type) {
	case string:
		return kaiju_mesh.ParseMeshRef(value).Asset == id
	case []any:
		for _, e := range value {
			if containsGuid(e, id) {
				return true
			}
		}
	case map[string]any:
		for _, e := range value {
			if containsGuid(e, id) {
				return true
			}
		}
	}
	return false
}
