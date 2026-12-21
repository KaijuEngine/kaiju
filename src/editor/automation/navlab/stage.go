package navlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/project/navcook"
	pfs "kaijuengine.com/editor/project/project_file_system"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
)

// Stage always snapshots the document in the current transaction. The
// simulation does not keep live entities or references to mutable documents.
func (s *Simulation) Stage(ctx context.Context, draft **Simulation, d *authoring.Document, name string, a args) (any, error) {
	if *draft != nil {
		s = *draft
	}
	if name == "navigation.stage" {
		if len(a) != 0 {
			return nil, fmt.Errorf("navigation.stage accepts no options")
		}
		input, err := navcook.Extract(d.Stage, d.NavigationReader())
		if err != nil {
			return args{"stage": d.Stage.Id, "enabled": true, "valid": false, "error": err.Error()}, nil
		}
		if input == nil {
			return args{"stage": d.Stage.Id, "enabled": false}, nil
		}
		digest := nav.GeometryDigest(nav.Geometry(input.Source), input.Profiles)
		return args{"stage": d.Stage.Id, "enabled": true, "valid": true, "profiles": input.Profiles, "defaultProfile": input.DefaultProfile,
			"faces": len(input.Source.Faces), "cuts": input.Source.Cuts, "links": input.Source.Links, "silhouettes": input.Silhouettes,
			"owners": input.Owners, "sectorSize": input.SectorSize, "cache": cacheStatus(d, digest, input.SectorSize), "sourceDigest": fmt.Sprintf("%x", digest)}, nil
	}
	var previous *nav.Mesh
	if s.bake != nil && s.stageID == d.Stage.Id {
		previous = s.mesh
	}
	in, mesh, err := navcook.Bake(ctx, d.Stage, d.NavigationReader(), previous)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, fmt.Errorf("add NavigationSettings and NavigationSurface components before baking the Stage")
	}
	b := bake{stageID: d.Stage.Id, input: in, size: in.SectorSize}
	var sectors []coord
	if name == "navigation.bake_stage" {
		if x, ok := a["sectors"]; ok {
			raw, err := json.Marshal(x)
			if err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &sectors); err != nil {
				return nil, err
			}
		}
		if len(a) > 1 || len(a) == 1 && a["sectors"] == nil {
			return nil, fmt.Errorf("expected only optional sectors")
		}
	}
	next, err := b.install(mesh, sectors)
	if err != nil {
		return nil, err
	}
	if name == "navigation.probe_stage" {
		// Probe the fresh private snapshot without replacing a session experiment.
		return next.Call(ctx, &next, "navigation.probe", a)
	}
	*draft = next
	return next.summary(), nil
}

func cacheStatus(d *authoring.Document, digest [32]byte, size int) string {
	if d.Files == nil || d.Stage.Id == "" {
		return "unavailable"
	}
	a, err := navasset.Load(func(key string) ([]byte, error) { return d.Files.ReadFile(pfs.EditorCache + "/" + key) }, d.Stage.Id)
	if errors.Is(err, fs.ErrNotExist) {
		return "missing"
	}
	if err != nil {
		return "invalid"
	}
	if a.Mesh.SourceDigest != digest || (a.Graph != nil && a.Graph.Size != size) || (a.Graph == nil && size != 0) {
		return "stale"
	}
	if _, err := a.Detail(nil); err != nil {
		return "invalid"
	}
	return "current"
}

func (s *Simulation) defaultProfile() string {
	if s.input != nil {
		return s.input.DefaultProfile
	}
	return s.mesh.Profiles[0].Name
}

func (s *Simulation) bindStage() error {
	for _, id := range slices.Sorted(maps.Keys(s.input.Owners)) {
		if err := s.world.SetOwner(id, s.input.Owners[id], true); err != nil {
			return err
		}
		s.owners[id] = true
	}
	for _, id := range slices.Sorted(maps.Keys(s.input.Silhouettes)) {
		v := s.input.Silhouettes[id]
		if err := s.world.BindSilhouette(id, v.Owner, v.Box, v.Enabled); err != nil {
			return err
		}
		s.boxes[id] = true
	}
	return s.world.Runtime().ApplyChanges()
}
