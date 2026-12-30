// Copyright (c) 2015-present Brent Farris. MIT License.
package engine_entity_data_light

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	shaders "kaijuengine.com/registry/shader_data_registry"
)

func init() {
	engine.RegisterEntityData(GIContribution{})
	engine.RegisterEntityData(GIVolume{})
}

func GIContributionKey() string { return pod.QualifiedNameForLayout(GIContribution{}) }
func GIVolumeKey() string       { return pod.QualifiedNameForLayout(GIVolume{}) }

// An empty BakeMode comes from older Stages and means realtime.
func (c LightEntityData) ValidateGI() error {
	switch c.BakeMode {
	case "", "realtime", "mixed", "baked":
		return nil
	}
	return fmt.Errorf("invalid light BakeMode %q, choose realtime, mixed or baked", c.BakeMode)
}

// GIContribution controls the object's participation in the offline scene.
// Dynamic objects receive the baked field without casting a fixed shadow.
type GIContribution struct {
	Mode string `default:"automatic" options:"automatic,static,dynamic,disabled" tip:"Automatic detects physics, animation and moving parents. Static blocks and bounces light. Dynamic only receives probes. Disabled does neither."`
}

func (c GIContribution) ValidateGI() error {
	switch c.Mode {
	case "", "automatic", "static", "dynamic", "disabled":
		return nil
	}
	return fmt.Errorf("invalid GI contribution %q, choose automatic, static, dynamic or disabled", c.Mode)
}

func (c GIContribution) Init(e *engine.Entity, _ *engine.Host) {
	if c.Mode == "disabled" {
		shaders.StandardShaderDataFlagsSet(e.ShaderData(), shaders.ShaderDataStandardFlagNoBakedGI)
	}
}

// GIVolume is an editor-authored hint consumed by the probe layout pass.
type GIVolume struct {
	Mode    string      `default:"include" options:"include,exclude,density" tip:"Include adds coverage. Exclude removes probes. Density adjusts probe spacing in this region."`
	Size    matrix.Vec3 `default:"8,4,8" tip:"Local width, height and depth centered on this entity. The baker uses the enclosing world-aligned box."`
	Spacing float32     `default:"0.5" tip:"Preferred distance in metres between probes in a density volume."`
	Enabled bool        `default:"true" tip:"Apply this volume during probe placement and baking."`
}

func (c GIVolume) ValidateGI() error {
	switch c.Mode {
	case "include", "exclude", "density":
	default:
		return fmt.Errorf("invalid GI volume mode %q, choose include, exclude or density", c.Mode)
	}
	if c.Size.IsNaN() || c.Size.IsInf(0) || c.Size[0] <= 0 || c.Size[1] <= 0 || c.Size[2] <= 0 {
		return fmt.Errorf("GI volume Size must be finite and positive")
	}
	if matrix.IsInf(c.Spacing, 0) || matrix.IsNaN(c.Spacing) || c.Spacing < 0 || (c.Mode == "density" && c.Spacing == 0) {
		return fmt.Errorf("GI volume Spacing must be finite and positive for density overrides")
	}
	return nil
}

func (c GIVolume) Bounds(world matrix.Mat4) geometry.AABB {
	return geometry.NewAABB(matrix.Vec3Zero(), c.Size.Scale(.5)).Transform(world)
}

// Probe placement is resolved before export. No per-volume runtime updates.
func (GIVolume) Init(*engine.Entity, *engine.Host) {}
