package authoring

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// PlaceModel builds a detached tree so a bad key, material, parent or depth
// cannot leave partially created entities in the script's private document.
func (d *Document) PlaceModel(a args) (args, error) {
	return d.PlaceModelContext(context.Background(), a)
}

func (d *Document) PlaceModelContext(ctx context.Context, a args) (args, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d.Files == nil {
		return nil, errors.New("project assets unavailable")
	}
	id, _ := a["id"].(string)
	cc, err := d.asset(id, "Mesh")
	if err != nil {
		return nil, err
	}
	linked, ok := a["linked"].(bool)
	if _, present := a["linked"]; present && !ok {
		return nil, errors.New("linked must be boolean")
	}
	material := ""
	if value, present := a["variant"]; present {
		name, ok := value.(string)
		if !ok || name == "" {
			return nil, errors.New("variant must be a non-empty material variant name")
		}
		if _, override := a["material"]; override {
			return nil, errors.New("choose either a material or a variant")
		}
		// Placement writes regular, editable Stage bindings. Never change
		// the imported defaults shared with other instances.
		found := false
		if cc.Config.Mesh != nil {
			config := *cc.Config.Mesh
			config.Submeshes = slices.Clone(config.Submeshes)
			for i := range config.Submeshes {
				part := &config.Submeshes[i]
				if id := part.MaterialVariants[name]; !part.Missing && id != "" {
					if _, err := d.asset(id, "Material"); err != nil {
						return nil, err
					}
					part.Material, found = id, true
				}
			}
			cc.Config.Mesh = &config
		}
		if !found {
			return nil, fmt.Errorf("unknown material variant %q", name)
		}
	}
	if v, present := a["material"]; present {
		key, _ := v.(string)
		mat, err := d.asset(key, "Material")
		if err != nil {
			return nil, err
		}
		material = mat.Id()
	}
	metadata, ok := a["metadata"].(bool)
	if _, present := a["metadata"]; present && !ok {
		return nil, errors.New("metadata must be boolean")
	}
	var scene *int
	if value, ok := a["scene"]; ok {
		n, err := number(value)
		if err != nil || n < 0 || n != matrix.Float(int(n)) {
			return nil, errors.New("scene must be a zero-based integer")
		}
		index := int(n)
		scene = &index
	}
	nodes, err := db.ReadModelScene(ctx, d.Files, cc, linked, metadata, scene)
	if err != nil {
		return nil, err
	}
	instances := []args{}
	var build func([]db.ModelNode) []entity
	build = func(nodes []db.ModelNode) []entity {
		children := make([]entity, len(nodes))
		for i, n := range nodes {
			if ctx.Err() != nil {
				return nil
			}
			e, _ := newEntity("entity")
			e.Name, e.Position, e.Rotation, e.Scale = n.Name, n.Position, n.Rotation, n.Scale
			if err = attachSceneComponents(&e, n); err != nil {
				return nil
			}
			if n.Key != "" {
				e.Mesh = kaiju_mesh.MeshRefString(cc.Id(), n.Key)
				e.Material = cmp.Or(material, n.Material, assets.MaterialDefinitionBasic)
				instances = append(instances, args{"id": e.Id, "name": e.Name, "key": n.Key})
			}
			e.Children = build(n.Children)
			if err != nil {
				return nil
			}
			children[i] = e
		}
		return children
	}
	root, _ := newEntity("entity")
	root.Name = cc.Config.Name
	root.Children = build(nodes)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	options := args{}
	for k, v := range a {
		switch k {
		case "id", "linked", "material", "variant", "metadata", "scene":
		case "name", "position", "scale", "rotation", "parent":
			options[k] = v
		default:
			return nil, fmt.Errorf("unknown placement option %q", k)
		}
	}
	result := args{"id": root.Id, "instances": instances}
	if metadata {
		result["metadata"], err = d.modelMetadata(ctx, nodes, &root)
		if err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := d.put(root, nil, options); err != nil {
		return nil, err
	}
	// Stage stores child positions as offsets along world axes. Convert
	// the source local translations after the root pose and parent are known.
	placed, err := d.find(root.Id)
	if err != nil {
		return nil, err
	}
	placeLocalChildren(placed.get().Children, placed.transform().WorldMatrix())
	return result, nil
}

func placeLocalChildren(children []entity, parent matrix.Mat4) {
	parent.SetTranslation(matrix.Vec3Zero())
	for i := range children {
		e := &children[i]
		e.Position = parent.TransformPoint(e.Position)
		if len(e.Children) > 0 {
			local := transform(e, nil).Matrix()
			local.MultiplyAssign(parent)
			placeLocalChildren(e.Children, local)
		}
	}
}

func (d *Document) ModelReimport(ctx context.Context, a args, save bool) (args, error) {
	if d.Files == nil || d.Cache == nil {
		return nil, errors.New("project assets unavailable")
	}
	var options db.ModelOptions
	for k, v := range a {
		if k == "metadata" {
			if _, ok := v.(bool); !ok {
				return nil, errors.New("metadata must be boolean")
			}
			continue
		}
		s, ok := v.(string)
		if k != "remap" && (!ok || s == "") {
			return nil, fmt.Errorf("%s must be a non-empty string", k)
		}
		switch k {
		case "id", "revision":
		case "source":
			options.Source = s
		case "material":
			mat, err := d.asset(s, "Material")
			if err != nil {
				return nil, err
			}
			options.Material = mat.Id()
		case "remap":
			keys, ok := v.(args)
			if !ok {
				return nil, errors.New("expected remap={incomingKey=oldKey}")
			}
			options.Remap = make(map[string]string, len(keys))
			for name, key := range keys {
				target, ok := key.(string)
				if !ok {
					return nil, errors.New("remap values must be old keys")
				}
				options.Remap[name] = target
			}
		default:
			return nil, fmt.Errorf("unknown reimport option %q", k)
		}
	}
	id, _ := a["id"].(string)
	cc, err := d.asset(id, "Mesh")
	if err != nil {
		return nil, err
	}
	if save && d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	p, diff, err := db.PlanModelReimportContext(ctx, d.Files, cc, options)
	if err != nil {
		return nil, err
	}
	affected := []args{}
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		e := l.get()
		ref := kaiju_mesh.ParseMeshRef(e.Mesh)
		if ref.Asset == cc.Id() {
			affected = append(affected, args{"id": e.Id, "name": e.Name, "key": ref.Key, "material": e.Material})
		}
		return true
	})
	result := assetInfo(cc)
	result["source"] = p.Source
	result["revision"] = p.Revision
	result["sourceChanged"] = diff.SourceChanged
	result["instances"] = affected
	result["parts"] = diff.Parts
	result["incoming"] = diff.Incoming
	result["added"] = diff.Added
	result["removed"] = diff.Removed
	result["renamed"] = diff.Renamed
	result["moved"] = diff.Moved
	result["materials"] = diff.Materials
	result["canApply"] = len(diff.Removed) == 0
	if a["metadata"] == true {
		result["metadata"], err = d.previewModelMetadata(ctx, p)
		if err != nil {
			return nil, err
		}
	}
	if !save {
		return result, nil
	}
	if a["revision"] != p.Revision {
		return nil, errors.New("reimport requires current assets.plan_reimport revision")
	}
	if len(diff.Removed) != 0 {
		return nil, fmt.Errorf("remap or restore missing parts %v", diff.Removed)
	}
	entries, err := p.Commit(ctx, d.Cache)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.Id()
	}
	result["ids"] = ids
	result["updated"] = true
	result["parts"] = entries[0].Config.Mesh.Submeshes
	return result, nil
}
