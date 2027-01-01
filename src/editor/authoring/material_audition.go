// Copyright (c) 2026 Brent Farris. MIT License.
package authoring

import (
	"errors"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// StudioPose is independent of the shader clock. Stage is available only in
// the editor. Workers receive a frozen palette, never a live entity.
type StudioPose struct {
	Clip       string  `json:"clip,omitempty"`
	Time       float64 `json:"time"`
	Loop       bool    `json:"loop,omitempty"`
	RootMotion bool    `json:"rootMotion,omitempty"`
	Stage      bool    `json:"stage,omitempty"`
}

func (p StudioPose) Validate() error {
	if !(p.Time >= 0 && p.Time <= 86400) || len(p.Clip) > 512 {
		return errors.New("expected a clip name and pose time in [0,86400]")
	}
	if p.Stage && (p.Clip != "" || p.Time != 0 || p.Loop || p.RootMotion) {
		return errors.New("choose a Stage pose or a clip, not both")
	}
	if p.Clip == "" && (p.Time != 0 || p.Loop || p.RootMotion) {
		return errors.New("choose a clip for playback options")
	}
	return nil
}

type StudioPalette struct {
	Pose   StudioPose
	Joints []matrix.Mat4
}

func (p StudioPose) Freeze(r *StudioRig, skin *rendering.SkinnedShaderDataHeader, model matrix.Mat4) (*StudioPalette, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errors.New("choose a rigged project mesh")
	}
	var joints []matrix.Mat4
	var err error
	if p.Stage {
		joints, err = r.Stage(skin, model)
	} else {
		joints, err = r.Sample(p.Clip, p.Time, p.Loop, p.RootMotion)
	}
	if err != nil {
		return nil, err
	}
	return &StudioPalette{p, joints}, nil
}

// A single tightly fitted cascade covers the normalized turntable.
func StudioRigLighting(shadows bool) lighting.Profile {
	profile := StudioLighting()
	if shadows {
		profile.Enabled = true
		profile.Cache = false
		profile.Near = 4
		profile.Distance = 24
		profile.MemoryMiB = 32
		profile.MinRadius = 0
	}
	return profile
}

// StudioMesh keeps the preview, probe and timing workers on identical geometry.
// Return the source alongside imported meshes so live clip discovery requires
// no extra asset read. Stage selections already have GPU geometry.
func StudioMesh(h *engine.Host, key string) (*rendering.Mesh, *kaiju_mesh.KaijuMesh, error) {
	cache := h.MeshCache()
	if mesh := studioShape(cache, key); mesh != nil {
		return mesh, nil, nil
	}
	src, err := kaiju_mesh.ReadMesh(key, h)
	if err != nil {
		return nil, nil, err
	}
	// Match Stage's palette remap for additional influences. Instantiate a
	// private morph buffer at asset defaults, independent of Stage overrides.
	return cache.Instantiate(src.CachedMesh(cache, key), nil, nil, nil), &src, nil
}

func studioShape(cache *rendering.MeshCache, key string) *rendering.Mesh {
	switch key {
	case "sphere":
		return rendering.NewMeshSphere(cache, 1, 64, 96)
	case "cube":
		return rendering.NewMeshTexturableCube(cache)
	case "plane":
		return rendering.NewMeshQuad(cache)
	case "capsule":
		return rendering.NewMeshCapsule(cache, .55, 1, 48, 24)
	case "bottle":
		return StudioBottle(cache)
	}
	if verts, idx, ok := rendering.BuiltInMeshData(key); ok {
		return cache.Mesh(key, verts, idx)
	}
	return nil
}

// StudioBakeMesh uses the same tessellation, object axes and UVs as the
// audition room. Only imported geometry adds an asset dependency.
func (d *Document) StudioBakeMesh(key string, deps map[string]string) ([]rendering.Vertex, []uint32, error) {
	if v, i, ok := rendering.GeneratedMeshData(func(c *rendering.MeshCache) *rendering.Mesh {
		return studioShape(c, key)
	}); ok {
		return v, i, nil
	}
	mesh, err := d.bakeProjectMesh(key, deps)
	return mesh.Verts, mesh.Indexes, err
}

// Keep rig, geometry and the recorded dependency tied to one mesh load.
func (d *Document) bakeProjectMesh(key string, deps map[string]string) (kaiju_mesh.KaijuMesh, error) {
	if d == nil || d.Cache == nil || d.Files == nil {
		return kaiju_mesh.KaijuMesh{}, errors.New("choose a Studio shape or a project mesh ID")
	}
	id := kaiju_mesh.ParseMeshRef(key).Asset
	cc, err := d.Cache.Read(id)
	if err != nil || cc.Missing || cc.Config.Type != "Mesh" {
		return kaiju_mesh.KaijuMesh{}, errors.New("expected a project mesh ID with an optional submesh key")
	}
	digest, err := db.BakeDependencyDigest(d.Files, d.Cache, id)
	if err != nil {
		return kaiju_mesh.KaijuMesh{}, err
	}
	mesh, err := d.projectMesh(key)
	if err != nil {
		return kaiju_mesh.KaijuMesh{}, err
	}
	if mesh.Topology != "" {
		return kaiju_mesh.KaijuMesh{}, errors.New("baking requires triangle geometry")
	}
	if deps != nil {
		deps[id] = digest
	}
	return mesh, nil
}

// The basic checker shader uses fixed illumination and cannot receive shadows.
// Use a matte PBR surface for the shadow study, with the same geometry and UVs.
func StudioGround(h *engine.Host, layer rendering.RenderLayerMask, shadows bool) (rendering.DrawInstance, error) {
	key := assets.MaterialDefinitionBasic
	if shadows {
		key = assets.MaterialDefinitionPBR
	}
	mat, err := h.MaterialCache().Material(key)
	if err != nil {
		return nil, err
	}
	var data rendering.DrawInstance
	if shadows {
		pbr := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
		pbr.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
		pbr.LightIds[0] = 0
		data = pbr
	} else {
		data = shader_data_registry.Create("basic")
	}
	data.SetModel(matrix.Mat4Identity())
	h.Drawings.AddDrawing(rendering.Drawing{Mesh: StudioBoard(h.MeshCache()), Material: mat, ShaderData: data, Layer: layer, SkipShadows: true})
	return data, nil
}
