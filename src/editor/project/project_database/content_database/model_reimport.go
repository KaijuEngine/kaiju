package content_database

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// ModelOptions applies to a single reviewed export. The resulting stable keys,
// default material IDs and project-relative export path survive a fresh scan.
type ModelOptions struct {
	Source   string
	Remap    map[string]string // incoming normalized key -> existing key
	Material string            // optional shared default, never applied to existing entities
}

type ModelDiff struct {
	Added, Removed, Renamed, Moved, Materials []string
	Parts                                     []MeshSubmeshConfig
	Incoming                                  []string
	SourceChanged                             bool
}

type meshReplacement struct {
	previous [32]byte
	seed     ContentConfig
	keys     []string
}

func (r *meshReplacement) verify(root *pfs.FileSystem, cc CachedContent) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("invalid converted mesh: %v", v)
		}
	}()
	if len(r.keys) == 0 && (r.seed.Mesh == nil || len(r.seed.Mesh.Submeshes) != 0) {
		return errors.New("reimport would remove submeshes, remap renamed keys or restore the missing objects")
	}
	if cc.Id() != r.seed.ID || cc.Config.Mesh == nil || len(cc.Config.Mesh.Submeshes) < len(r.keys) {
		return errors.New("model identity changed during conversion")
	}
	for i, k := range r.keys {
		if s := cc.Config.Mesh.Submeshes[i]; s.Key != k || s.Missing {
			return fmt.Errorf("conversion did not preserve planned part %q", k)
		}
	}
	raw, err := root.ReadFile(cc.Product)
	if err != nil {
		return err
	}
	if len(r.keys) == 0 {
		_, err = modelLayout(context.Background(), raw, "scene.glb", cc.Config.Mesh, false, false)
		return err
	}
	if _, err = kaiju_mesh.DeserializeSet(raw); err != nil {
		return fmt.Errorf("invalid converted mesh: %w", err)
	}
	return nil
}

// PlanModelReimport reads the same rooted snapshots as a create-only import.
// Never allow overwriting companions or unrelated Content files. Removals
// must be reconciled explicitly so stale references cannot silently retarget.
func PlanModelReimport(root *pfs.FileSystem, cc CachedContent, opt ModelOptions) (*ProjectImport, ModelDiff, error) {
	return PlanModelReimportContext(context.Background(), root, cc, opt)
}

func PlanModelReimportContext(ctx context.Context, root *pfs.FileSystem, cc CachedContent, opt ModelOptions) (*ProjectImport, ModelDiff, error) {
	var diff ModelDiff
	ext := strings.ToLower(path.Ext(cc.Path))
	if cc.Config.Mesh == nil || cc.Config.Type != "Mesh" || cc.Virtual || cc.Missing || (ext != ".glb" && ext != ".gltf") {
		return nil, diff, errors.New("select an imported GLB or glTF model")
	}
	source := opt.Source
	if source == "" {
		source = cc.Config.Mesh.ReimportSource
	}
	if source == "" {
		source = cc.Path
	}
	rep := &meshReplacement{}
	p, err := planProjectImport(ctx, root, source, cc.Path, rep)
	if err != nil {
		return nil, diff, err
	}
	var manifest Manifest
	if err := json.Unmarshal(p.manifests[ManifestPath(path.Dir(cc.Path))], &manifest); err != nil {
		return nil, diff, err
	}
	cfg := manifest.Files[path.Base(cc.Path)]
	if cfg.ID != cc.Id() || cfg.Mesh == nil {
		return nil, diff, errors.New("model identity changed, refresh Content")
	}
	if source != cc.Path {
		cfg.Mesh.ReimportSource = source
	} else {
		cfg.Mesh.ReimportSource = ""
	}
	data := p.inputs[p.Path]
	diff.SourceChanged = sha256.Sum256(data) != rep.previous
	var doc map[string]any
	if ext == ".glb" {
		doc, _, err = meshFastGLBChunks(data)
	} else {
		doc, err = meshFastDecodeJSON(data)
	}
	if err != nil {
		return nil, diff, err
	}
	if err := ctx.Err(); err != nil {
		return nil, diff, err
	}
	parts, err := meshFastGLTFSubmeshes(doc, nil)
	if err != nil {
		return nil, diff, err
	}
	if len(parts) == 0 && len(meshFastArrayField(doc, "cameras")) == 0 && gltfExtension(doc, "KHR_lights_punctual") == nil {
		return nil, diff, NoMeshesInFileError{Path: source}
	}
	old := map[string]MeshSubmeshConfig{}
	for _, sub := range cfg.Mesh.Submeshes {
		old[sub.Key] = sub
	}
	used := map[string]bool{}
	request := map[string]string{}
	for from, to := range opt.Remap {
		if _, ok := old[to]; !ok || to == "" || used[to] {
			return nil, diff, fmt.Errorf("invalid or duplicate remap target %q", to)
		}
		used[to] = true
		request[from] = to
	}
	// Seed the converter with the incoming identities before its normal key
	// matching pass so explicit remaps take priority over name-based guesses.
	for _, s := range parts {
		diff.Incoming = append(diff.Incoming, s.Key)
		if to, ok := request[s.Key]; ok {
			for i := range cfg.Mesh.Submeshes {
				sub := &cfg.Mesh.Submeshes[i]
				if sub.Key == to {
					sub.Name = s.Name
					sub.NodeName = s.NodeName
				}
			}
			delete(request, s.Key)
		}
	}
	if len(request) > 0 {
		return nil, diff, errors.New("unknown incoming remap key")
	}
	meshFastGLTFPreserveSubmeshKeys(parts, cfg.Mesh)
	for i, s := range parts {
		if to, ok := opt.Remap[diff.Incoming[i]]; ok && s.Key != to {
			return nil, diff, fmt.Errorf("ambiguous remap for %q, use unique Blender object names", diff.Incoming[i])
		}
		rep.keys = append(rep.keys, s.Key)
	}
	diff.Parts = meshFastGLTFConfigSubmeshes(parts, nil, cfg.Mesh)
	for i := range diff.Parts {
		s := &diff.Parts[i]
		before, ok := old[s.Key]
		// Keep existing variant IDs in the plan so the importer can
		// reconcile the new mappings without replacing artist edits.
		s.MaterialVariants = before.MaterialVariants
		s.StudioFactors = before.StudioFactors
		if s.Missing {
			if !before.Missing {
				diff.Removed = append(diff.Removed, s.Key)
			}
			continue
		}
		if !ok || before.Missing {
			diff.Added = append(diff.Added, s.Key)
		} else {
			if before.Name != s.Name || before.NodeName != s.NodeName {
				diff.Renamed = append(diff.Renamed, s.Key)
			}
			if before.Position != s.Position || before.Scale != s.Scale || before.Rotation != s.Rotation {
				diff.Moved = append(diff.Moved, s.Key)
			}
		}
		if opt.Material != "" && s.Material != opt.Material {
			s.Material = opt.Material
			diff.Materials = append(diff.Materials, s.Key)
		}
	}
	// A bare asset ID always resolves the first part. Refuse to silently
	// redirect references to what used to be a single model.
	if len(parts) > 0 && len(cfg.Mesh.Submeshes) == 1 && cfg.Mesh.Submeshes[0].Key != parts[0].Key && len(diff.Removed) == 0 {
		return nil, diff, errors.New("keep the original model first for unqualified mesh references")
	}
	cfg.Mesh.Submeshes = slices.Clone(diff.Parts)
	rep.seed = cfg
	opts, err := json.Marshal(opt)
	if err != nil {
		return nil, diff, err
	}
	p.Revision = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s %q %x %s", p.Revision, source, rep.previous, opts)))
	if len(diff.Removed) > 0 {
		p.replacement.keys = nil
	}
	return p, diff, nil
}
