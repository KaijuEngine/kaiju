package publish

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

type entity = stages.EntityDescription

// Only the generated ID formats belong to terrain. Artists can attach
// their own children and give them IDs under the same root.
func generatedChild(prefix, id string) bool {
	key, found := strings.CutPrefix(id, prefix)
	if !found {
		return false
	}
	if section, ok := strings.CutPrefix(key, "section/"); ok {
		_, err := strconv.ParseUint(section, 10, 32)
		return err == nil
	}
	if hash, ok := strings.CutPrefix(key, "water/"); ok {
		return len(hash) == 24 && strings.Trim(hash, "0123456789abcdef") == ""
	}
	if plant, ok := strings.CutPrefix(key, "foliage/"); ok {
		hash, rest, _ := strings.Cut(plant, "/")
		ordinal, candidate, _ := strings.Cut(rest, "/")
		_, e1 := strconv.ParseUint(ordinal, 10, 32)
		_, e2 := strconv.ParseUint(candidate, 16, 64)
		return len(hash) == 24 && strings.Trim(hash, "0123456789abcdef") == "" && e1 == nil && e2 == nil
	}
	return false
}

// The terrain root is the artist's placement. Its name, parent, transform,
// components and non-generated children survive every regeneration. The
// generated children keep IDs across mesh revisions and scatter mask edits.
func (s *surface) place(d *authoring.Document) (Result, error) {
	next := d.Clone()
	prefix := s.Root + "/"
	var root *entity
	// One projection per distinct output across sections and visible
	// placements. Hidden or empty species do not create unused volumes.
	targets := make([]string, 0, 4)
	unique := map[string]bool{}
	addTargets := func(ids [4]string) {
		for _, id := range ids {
			if id != "" && !unique[id] {
				targets = append(targets, id)
				unique[id] = true
			}
		}
	}
	addTargets(s.rvt)
	used := make([]bool, len(s.species))
	for _, p := range s.placements {
		if !used[p.Species] {
			addTargets(s.species[p.Species].RVTTargets())
			used[p.Species] = true
		}
	}
	hasVolume, volumeConflict := map[string]bool{}, map[string]bool{}
	count := 0
	var visit func([]entity, string) error
	visit = func(list []entity, parent string) error {
		for i := range list {
			e := &list[i]
			count++
			if id, ok := strings.CutPrefix(e.Id, "rvt-"); ok && unique[id] {
				volumeConflict[id] = true
			}
			for _, b := range e.DataBinding {
				if b.RegistraionKey != response.RVTVolumeKey() || b.Fields["Enabled"] == false {
					continue
				}
				id := fmt.Sprint(b.Fields["Asset"])
				if !unique[id] {
					continue
				}
				if hasVolume[id] {
					return fmt.Errorf("multiple enabled Stage volumes for RVT %q", id)
				}
				hasVolume[id] = true
			}
			if e.Id == s.Root {
				if root != nil || e.Locked || e.Mesh != "" || e.TemplateId != "" {
					return fmt.Errorf("terrain root %q conflicts with an existing object or is locked", e.Name)
				}
				root = e
			}
			if generatedChild(prefix, e.Id) && (parent != s.Root || e.Locked) {
				return fmt.Errorf("terrain child %q is reparented or locked", e.Name)
			}
			if err := visit(e.Children, e.Id); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(next.Stage.Entities, ""); err != nil {
		return s.Result, err
	}
	if root == nil {
		next.Stage.Entities = append(next.Stage.Entities, entity{Id: s.Root, Name: s.name, Scale: matrix.Vec3One()})
		root = &next.Stage.Entities[len(next.Stage.Entities)-1]
		count++
	}
	old := map[string]entity{}
	children := make([]entity, 0, len(root.Children))
	for _, e := range root.Children {
		if generatedChild(prefix, e.Id) {
			if _, duplicate := old[e.Id]; duplicate {
				return s.Result, fmt.Errorf("duplicated terrain child ID %q", e.Id)
			}
			old[e.Id] = e
			count--
		} else {
			children = append(children, e)
		}
	}
	var newVolumes []string
	for _, id := range targets {
		if hasVolume[id] {
			continue
		}
		if volumeConflict[id] {
			return s.Result, fmt.Errorf("enable or retarget existing RVT volume %q", id)
		}
		newVolumes = append(newVolumes, id)
		count++
	}
	if count+s.Sections+s.Foliage+len(s.water) > 100_000 {
		return s.Result, errors.New("terrain exceeds Stage entity limit (100000)")
	}
	// Pivot changes shift local vertex coordinates in the GLB. Apply just
	// that delta to the section placement, preserving artist adjustments.
	components := map[string]map[string]any{}
	for i, id := range s.sectionIDs {
		key := fmt.Sprintf("%ssection/%d", prefix, id)
		e, found := old[key]
		if !found {
			e = entity{Id: key, Name: fmt.Sprintf("Section %d", id+1), Position: s.pivot, Scale: matrix.Vec3One()}
		} else if cc, err := d.Cache.Read(e.Mesh); err == nil && cc.Config.Mesh != nil && len(cc.Config.Mesh.Submeshes) > 0 {
			delta := s.pivot.Subtract(cc.Config.Mesh.Submeshes[0].Position)
			e.Position.AddAssign(matrix.QuaternionFromEuler(e.Rotation).MultiplyVec3(delta.Multiply(e.Scale)))
		}
		delete(old, key)
		changes := map[string]any{}
		if err := terrainWriterChanges(e, s.rvt, changes); err != nil {
			return s.Result, err
		}
		if s.collision {
			if !generatedCollider(e) && slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool {
				return b.RegistraionKey == physics.BindingKey()
			}) {
				return s.Result, fmt.Errorf("section %q already has a custom rigidbody, disable terrain collision or remove the conflicting component", e.Name)
			}
			mesh, source := s.Assets[i], ""
			if len(s.CollisionAssets) > 0 {
				mesh = s.CollisionAssets[i]
				source = key + "@" + mesh
			}
			changes["rigidbody"] = map[string]any{"Shape": int(physics.ShapeMesh), "BodyType": int(physics.BodyStatic),
				"AssetKey": mesh, "MeshSurfaces": s.meshSurfaces, "GeneratedMeshSource": source}
		} else if generatedCollider(e) {
			changes["rigidbody"] = false
		}
		if len(s.spatial) > 0 && (s.spatial[i].Distance > 0 || s.spatial[i].HLODMesh != "") {
			if !generatedSpatial(e) && slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool { return b.RegistraionKey == response.SpatialMeshKey() }) {
				return s.Result, fmt.Errorf("section %q already has custom spatial bounds", e.Name)
			}
			b := s.spatial[i]
			if b.HLODMesh != "" {
				var pages []string
				if i < len(s.WeightMaps) {
					pages = s.WeightMaps[i]
				}
				b.HLODSource = response.HLODSourceKey(s.Assets[i], pages)
			}
			fields := map[string]any{"Center": b.Center, "Radius": b.Radius, "Distance": b.Distance, "Source": e.Id,
				"HLODMesh": string(b.HLODMesh), "HLODDistance": b.HLODDistance, "HLODMembers": b.HLODMembers, "HLODSource": b.HLODSource}
			for j, page := range b.HLODPages() {
				fields[fmt.Sprintf("HLODWeight%d", j+1)] = page
			}
			changes["spatialMesh"] = fields
		} else if generatedSpatial(e) {
			changes["spatialMesh"] = false
		}
		if len(changes) > 0 {
			components[key] = changes
		}
		// An artist-assigned terrain receiver owns its material, including
		// the first two sampler slots, even while disabled for comparison.
		if hasTerrainReceiver(e) {
			e.Mesh = s.Assets[i]
			children = append(children, e)
			continue
		}
		setSurface(&e, s.Assets[i], s.material)
		// Texture overrides are positional. When a profile drops an atlas
		// page, do not let a stale generated ID override the next sampler.
		var pages []string
		if i < len(s.WeightMaps) {
			pages = s.WeightMaps[i]
		}
		for slot := range e.Textures {
			if slot < len(pages) {
				continue
			}
			if isGeneratedWeight(d, e.Textures[slot]) {
				for _, id := range e.Textures[slot+1:] {
					if !isGeneratedWeight(d, id) {
						return s.Result, fmt.Errorf("section %q has a texture override after a removed weight page, reassign the override before republishing", e.Name)
					}
				}
				e.Textures = e.Textures[:slot]
				break
			}
		}
		if len(pages) > 0 {
			e.Textures = append(slices.Clone(pages), e.Textures[min(len(pages), len(e.Textures)):]...)
		}
		children = append(children, e)
	}
	children = s.appendWater(children, old, prefix)
	// Inserting or deleting a different species must not transfer a child's
	// attached components or references to a different kind of plant.
	keys := make([]string, len(s.species))
	ordinals := make(map[string]int)
	for i, f := range s.species {
		hash := sha256.Sum256([]byte(f.Mesh))
		keys[i] = fmt.Sprintf("%sfoliage/%x/%d/", prefix, hash[:12], ordinals[f.Mesh])
		ordinals[f.Mesh]++
	}
	for _, p := range s.placements {
		f := &s.species[p.Species]
		key := fmt.Sprintf("%s%x", keys[p.Species], p.Candidate)
		e, found := old[key]
		if !found {
			e = entity{Id: key, Name: f.Name}
		}
		delete(old, key)
		e.Position, e.Rotation, e.Scale = p.Position, p.Rotation, p.Scale
		changes, err := foliageWriterChanges(e, f)
		if err != nil {
			return s.Result, err
		}
		if writer, ok := changes["terrainVT"]; ok {
			if err := next.SetTerrainWriter(&e, writer); err != nil {
				return s.Result, fmt.Errorf("foliage %q: %w", f.Name, err)
			}
		}
		if hasTerrainReceiver(e) {
			e.Mesh = f.Mesh
		} else {
			setSurface(&e, f.Mesh, f.Material)
		}
		children = append(children, e)
	}
	for _, e := range old {
		owned := 0
		if strings.HasPrefix(e.Id, prefix+"section/") {
			if generatedCollider(e) {
				owned++
			}
			if generatedSpatial(e) {
				owned++
			}
		}
		if (strings.HasPrefix(e.Id, prefix+"section/") || strings.HasPrefix(e.Id, prefix+"foliage/")) && slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool { return generatedWriter(e, b) }) {
			owned++
		}
		if len(e.Children) != 0 || len(e.DataBinding) > owned {
			return s.Result, fmt.Errorf("cannot remove terrain child %q with attached children or components", e.Name)
		}
	}
	root.Children = children
	if len(old) > 0 {
		if err := checkRemoved(next.Stage.Entities, old); err != nil {
			return s.Result, err
		}
	}
	for i, id := range newVolumes {
		next.Stage.Entities = append(next.Stage.Entities, entity{Id: "rvt-" + id, Name: fmt.Sprintf("%s RVT Volume %d", s.name, i+1), Scale: matrix.Vec3One()})
	}
	// Use the existing authoring schema for inspector defaults, typed mesh
	// references, field validation and preservation of tuned physics values.
	for id, change := range components {
		_, err := next.Call("stage.set", map[string]any{"id": id, "components": change})
		if err != nil {
			return s.Result, err
		}
	}
	// Volumes can serve several terrains, meshes and receivers. Create a
	// fitted, editable Stage volume once. Never resize or remove a shared
	// projection when the originating profile changes.
	for _, id := range newVolumes {
		volumeID := "rvt-" + id
		_, err := next.Call("stage.set", map[string]any{"id": volumeID, "components": map[string]any{"rvtVolume": map[string]any{"Asset": id, "Enabled": true}}})
		if err != nil {
			return s.Result, err
		}
		if _, err = next.FitRVT(volumeID, nil, s.Root, 1); err != nil {
			return s.Result, err
		}
	}
	*d = *next
	return s.Result, nil
}

func generatedSpatial(e entity) bool {
	return slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool {
		return b.RegistraionKey == response.SpatialMeshKey() && b.Fields["Source"] == e.Id
	})
}

var writerAssetKeys = [4]string{"Asset", "WriterAsset2", "WriterAsset3", "WriterAsset4"}

func writerTargets(b stages.EntityDataBinding) (ids [4]string) {
	for i, name := range writerAssetKeys {
		if value := b.Fields[name]; value != nil {
			ids[i] = fmt.Sprint(value)
		}
	}
	return
}

func writerSource(e entity, ids [4]string) string {
	return e.Id + "@" + strings.TrimRight(strings.Join(ids[:], ","), ",")
}

func generatedWriter(e entity, b stages.EntityDataBinding) bool {
	return b.RegistraionKey == response.TerrainVTKey() && b.Fields["GeneratedSource"] == writerSource(e, writerTargets(b)) && b.Fields["Receiver"] == false && b.Fields["Writer"] == true
}

// A retargeted component or a receiver becomes artist-owned. Republish
// cannot silently remove it, change its material or redirect other readers.
func terrainWriterChanges(e entity, assets [4]string, changes map[string]any) error {
	for _, b := range e.DataBinding {
		if b.RegistraionKey != response.TerrainVTKey() {
			continue
		}
		ids := writerTargets(b)
		if !generatedWriter(e, b) {
			if assets[0] == "" || (assets == ids && b.Fields["Writer"] == true) {
				return nil
			}
			return fmt.Errorf("terrain child %q already has a custom virtual texture component", e.Name)
		}
		if assets[0] == "" {
			changes["terrainVT"] = false
			return nil
		}
		if assets == ids {
			return nil
		}
	}
	if assets[0] != "" {
		fields := map[string]any{"GeneratedSource": writerSource(e, assets), "Writer": true, "Receiver": false, "Enabled": true}
		for i, key := range writerAssetKeys {
			fields[key] = assets[i]
		}
		changes["terrainVT"] = fields
	}
	return nil
}

func foliageWriterChanges(e entity, f *mt.Foliage) (map[string]any, error) {
	if f.RuntimeVirtualTexture == "" && len(e.DataBinding) == 0 {
		return nil, nil
	}
	changes := map[string]any{}
	if err := terrainWriterChanges(e, f.RVTTargets(), changes); err != nil {
		return nil, err
	}
	if f.RuntimeVirtualTexture == "" {
		return changes, nil
	}
	fields, _ := changes["terrainVT"].(map[string]any)
	if fields == nil {
		// An existing matching custom binding is not owned by this species.
		if !slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool { return generatedWriter(e, b) }) {
			return nil, nil
		}
		fields = map[string]any{}
		changes["terrainVT"] = fields
	}
	mode := f.MainPass
	if mode == "" {
		mode = "always"
	}
	fields["MainPass"], fields["SortPriority"], fields["SkipMips"], fields["MinCoverage"] = mode, f.SortPriority, f.SkipMips, f.MinCoverage
	return changes, nil
}

func isGeneratedWeight(d *authoring.Document, id string) bool {
	cc, err := d.Cache.Read(id)
	if err != nil {
		return false
	}
	suffix, ok := strings.CutPrefix(cc.Path, "Content/MeshTerrain/Weights-")
	hash, ktx := strings.CutSuffix(suffix, ".ktx")
	return ok && ktx && len(hash) == 32 && strings.Trim(hash, "0123456789abcdef") == ""
}

func hasTerrainReceiver(e entity) bool {
	for _, binding := range e.DataBinding {
		if binding.RegistraionKey == response.TerrainVTKey() {
			recv, explicit := binding.Fields["Receiver"].(bool)
			return recv || !explicit
		}
	}
	return false
}

func generatedCollider(e entity) bool {
	return slices.ContainsFunc(e.DataBinding, func(binding stages.EntityDataBinding) bool {
		if binding.RegistraionKey != physics.BindingKey() ||
			fmt.Sprint(binding.Fields["Shape"]) != fmt.Sprint(physics.ShapeMesh) ||
			fmt.Sprint(binding.Fields["BodyType"]) != fmt.Sprint(physics.BodyStatic) {
			return false
		}
		mesh := fmt.Sprint(binding.Fields["AssetKey"])
		if source, _ := binding.Fields["GeneratedMeshSource"].(string); source != "" {
			// Retargeting a generated collider in Stage makes it custom.
			return source == e.Id+"@"+mesh
		}
		return mesh == e.Mesh
	})
}

func setSurface(e *entity, mesh, material string) {
	e.Mesh = mesh
	if e.Material != material {
		e.Material = material
		e.ShaderData = nil
		e.Textures = nil
	}
}

func checkRemoved(list []entity, removed map[string]entity) error {
	for _, e := range list {
		for _, b := range e.DataBinding {
			for _, value := range b.Fields {
				if target, ok := removed[fmt.Sprint(value)]; ok {
					return fmt.Errorf("terrain child %q is still referenced by %q", target.Name, e.Name)
				}
			}
		}
		if err := checkRemoved(e.Children, removed); err != nil {
			return err
		}
	}
	return nil
}
