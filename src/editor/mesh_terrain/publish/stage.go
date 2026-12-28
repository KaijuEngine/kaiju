package publish

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

type entity = stages.EntityDescription

const instancePrefix = "-instance-"

// IsRootID reports whether id is a placement of the terrain identified by
// canonical (the result of RootID). Child IDs and artist suffixes do not match.
func IsRootID(canonical, id string) bool {
	if id == canonical {
		return true
	}
	suffix, found := strings.CutPrefix(id, canonical)
	if !found {
		return false
	}
	key, found := strings.CutPrefix(suffix, instancePrefix)
	if !found || len(key) != 36 {
		return false
	}
	_, err := uuid.Parse(key)
	return err == nil
}

// LinkedRoots lists all current placements, including reparented ones.
func LinkedRoots(d *authoring.Document, documentID string) []string {
	canonical := RootID(documentID)
	var ids []string
	var visit func([]entity)
	visit = func(list []entity) {
		for i := range list {
			e := &list[i]
			if IsRootID(canonical, e.Id) {
				ids = append(ids, e.Id)
			}
			visit(e.Children)
		}
	}
	visit(d.Stage.Entities)
	return ids
}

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
func (s *surface) place(d *authoring.Document, point *matrix.Vec3) (Result, error) {
	next := d.Clone()
	var roots []*entity
	seen := map[string]bool{}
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
			if err := visit(e.Children, e.Id); err != nil {
				return err
			}
			// Visit nested placements first, before rebuilding a parent's
			// children can invalidate pointers into its old child slice.
			owner, _, child := strings.Cut(e.Id, "/")
			if !IsRootID(s.Root, owner) {
				continue
			}
			if !child {
				if point == nil {
					if seen[e.Id] || e.Locked || e.Mesh != "" || e.TemplateId != "" {
						return fmt.Errorf("terrain root %q conflicts with an existing object or is locked", e.Name)
					}
					roots = append(roots, e)
				}
				seen[e.Id] = true
				continue
			}
			if !generatedChild(owner+"/", e.Id) {
				continue
			}
			if point != nil {
				// Don't reuse IDs belonging to a detached child.
				seen[owner] = true
				continue
			}
			if parent != owner || e.Locked {
				return fmt.Errorf("terrain child %q is reparented or locked", e.Name)
			}
			count--
		}
		return nil
	}
	if err := visit(next.Stage.Entities, ""); err != nil {
		return s.Result, err
	}
	if len(roots) == 0 {
		var position matrix.Vec3
		if point != nil {
			// All children use authored terrain space, including scatter and
			// water. Offset only the parent to align the pivot with the hit.
			position = point.Subtract(s.pivot)
			if position.IsNaN() || position.IsInf(0) {
				return s.Result, errors.New("terrain placement exceeds world coordinates")
			}
			if seen[s.Root] {
				s.Root += instancePrefix + uuid.NewV4().String()
			}
		}
		next.Stage.Entities = append(next.Stage.Entities, entity{Id: s.Root, Name: s.name, Position: position, Scale: matrix.Vec3One()})
		roots = append(roots, &next.Stage.Entities[len(next.Stage.Entities)-1])
		count++
	} else if !seen[s.Root] {
		// Publishing a surviving copy must not restore a deleted original.
		s.Root = roots[0].Id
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
	if s.Sections+s.Foliage+len(s.water) > (100_000-count)/len(roots) {
		return s.Result, errors.New("terrain exceeds Stage entity limit (100000)")
	}
	components := map[string]map[string]any{}
	removed := map[string]entity{}
	for _, root := range roots {
		if err := s.updateRoot(next, root, components, removed); err != nil {
			return s.Result, err
		}
	}
	if len(removed) > 0 {
		if err := checkRemoved(next.Stage.Entities, removed); err != nil {
			return s.Result, err
		}
	}
	var fit []string
	if len(newVolumes) > 0 {
		for _, root := range roots {
			fit = append(fit, root.Id)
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
		if _, err = next.FitRVT(volumeID, fit, "", 1); err != nil {
			return s.Result, err
		}
	}
	*d = *next
	return s.Result, nil
}

func (s *surface) updateRoot(d *authoring.Document, root *entity, components map[string]map[string]any, removed map[string]entity) error {
	prefix := root.Id + "/"
	old := map[string]entity{}
	children := make([]entity, 0, len(root.Children))
	for _, e := range root.Children {
		if generatedChild(prefix, e.Id) {
			if _, duplicate := old[e.Id]; duplicate {
				return fmt.Errorf("duplicated terrain child ID %q", e.Id)
			}
			old[e.Id] = e
		} else {
			children = append(children, e)
		}
	}
	// Pivot changes shift local vertex coordinates in the GLB. Apply just
	// that delta to the section placement, preserving artist adjustments.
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
			return err
		}
		if s.collision {
			if !generatedCollider(e) && slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool {
				return b.RegistraionKey == physics.BindingKey()
			}) {
				return fmt.Errorf("section %q already has a custom rigidbody, disable terrain collision or remove the conflicting component", e.Name)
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
		if len(s.spatial) > 0 && (s.spatial[i].Distance > 0 || s.spatial[i].HasHLOD()) {
			if !generatedSpatial(e) && slices.ContainsFunc(e.DataBinding, func(b stages.EntityDataBinding) bool { return b.RegistraionKey == response.SpatialMeshKey() }) {
				return fmt.Errorf("section %q already has custom spatial bounds", e.Name)
			}
			b := s.spatial[i]
			b.Source = e.Id
			if b.HasHLOD() {
				var pages []string
				if i < len(s.WeightMaps) {
					pages = s.WeightMaps[i]
				}
				b.HLODSource = response.HLODSourceKey(s.Assets[i], pages)
			}
			changes["spatialMesh"] = b.HLODFields()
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
						return fmt.Errorf("section %q has a texture override after a removed weight page, reassign the override before republishing", e.Name)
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
			return err
		}
		if writer, ok := changes["terrainVT"]; ok {
			if err := d.SetTerrainWriter(&e, writer); err != nil {
				return fmt.Errorf("foliage %q: %w", f.Name, err)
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
			return fmt.Errorf("cannot remove terrain child %q with attached children or components", e.Name)
		}
		removed[e.Id] = e
	}
	root.Children = children
	return nil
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
