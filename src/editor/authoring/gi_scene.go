// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"encoding/json"
	"fmt"

	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/animation"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	skin "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Stage fields may contain typed editor values or untyped JSON from disk.
func giDecode(b stages.EntityDataBinding, dst any) error {
	raw, err := json.Marshal(b.Fields)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

// A player can drive a sibling or a different root, including through a
// binding that follows its target. Resolve the whole scope before walking it.
func (d *Document) giAnimationTargets(ctx context.Context) (map[string]bool, error) {
	moving := map[string]bool{}
	load := project.LoadAnimations(d.Files, d.Cache)
	var err error
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		if err = ctx.Err(); err != nil {
			return false
		}
		root := l.get()
		if !hasBinding(root, anim.PlayerBindingKey()) {
			return true
		}
		links := map[string]string{"": root.Id}
		var clips []string
		animationScope(root, func(e *entity) {
			for _, b := range e.DataBinding {
				switch b.RegistraionKey {
				case anim.TargetBindingKey():
					links[animation.NormalizeTarget(fmt.Sprint(b.Fields["Slot"]))] = fmt.Sprint(b.Fields["Target"])
				case anim.ClipBindingKey():
					clips = append(clips, fmt.Sprint(b.Fields["Clip"]))
				}
			}
		})
		for _, id := range clips {
			if d.Files == nil || d.Cache == nil {
				err = fmt.Errorf("GI animation %s needs a project to resolve clip %q", root.Name, id)
				return false
			}
			plan, readErr := load(id)
			if readErr != nil {
				err = fmt.Errorf("GI animation %s: %w", root.Name, readErr)
				return false
			}
			for _, t := range plan.Clip().Tracks {
				if t.Component == "" {
					if target := links[animation.NormalizeTarget(t.Target)]; target != "" {
						moving[target] = true
					}
				}
			}
		}
		return true
	})
	return moving, err
}

func giClassify(e *entity, animated, parentMoves bool) (gibake.Classification, bool, error) {
	c := gibake.Classification{ID: e.Id, Name: e.Name, Mode: "static", Reason: "fixed geometry"}
	var override light.GIContribution
	motion := ""
	if parentMoves {
		motion = "moving parent"
	} else if animated {
		motion = "transform animation target"
	}
	for _, b := range e.DataBinding {
		switch b.RegistraionKey {
		case light.GIContributionKey():
			if err := giDecode(b, &override); err != nil {
				return c, false, err
			}
			if err := override.ValidateGI(); err != nil {
				return c, false, err
			}
		case physics.BindingKey():
			var body struct{ BodyType physics.BodyType }
			if err := giDecode(b, &body); err != nil {
				return c, false, err
			}
			if body.BodyType == physics.BodyDynamic || body.BodyType == physics.BodyKinematic {
				motion = "moving physics body"
			}
		case tween.BindingKey(), tween.TimelineBindingKey():
			motion = "transform animation"
		case skin.BindingKey():
			motion = "animated mesh"
		}
	}
	if motion != "" {
		c.Mode, c.Reason = "dynamic", motion
	}
	if override.Mode != "" && override.Mode != "automatic" {
		c.Mode, c.Reason = override.Mode, "GI Contribution override"
	}
	// An override applies to this object. It cannot stop a moving ancestor
	// from moving its descendants, even when the ancestor does not receive GI.
	return c, motion != "" || c.Mode == "dynamic", nil
}

func (d *Document) giWalk(ctx context.Context, fn func(*entity, matrix.Mat4, gibake.Classification) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	animated, err := d.giAnimationTargets(ctx)
	if err != nil {
		return err
	}
	var walk func([]entity, *matrix.Transform, bool) error
	walk = func(list []entity, parent *matrix.Transform, parentMoves bool) error {
		for i := range list {
			if err := ctx.Err(); err != nil {
				return err
			}
			e := &list[i]
			c, moving, err := giClassify(e, animated[e.Id], parentMoves)
			if err != nil {
				return fmt.Errorf("GI entity %s (%s): %w", e.Name, e.Id, err)
			}
			// Stage positions are offsets in world axes, not local translations.
			// Use the same parent/position/rotation/scale order as Stage loading.
			t := new(matrix.Transform)
			t.SetupRawTransform()
			t.SetParent(parent)
			t.SetPosition(e.Position)
			t.SetRotation(e.Rotation)
			t.SetScale(e.Scale)
			if err := fn(e, t.WorldMatrix(), c); err != nil {
				return fmt.Errorf("GI entity %s (%s): %w", e.Name, e.Id, err)
			}
			if err := walk(e.Children, t, moving); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(d.Stage.Entities, nil, false)
}

// GIClassifications lets Stage and automation inspect participation even
// before materials and geometry have been resolved for a production bake.
func (d *Document) GIClassifications(ctx context.Context) ([]gibake.Classification, error) {
	var out []gibake.Classification
	err := d.giWalk(ctx, func(e *entity, _ matrix.Mat4, c gibake.Classification) error {
		if e.Mesh != "" || hasBinding(e, light.GIContributionKey()) {
			out = append(out, c)
		}
		return nil
	})
	return out, err
}

func giSurface(s GISurface) gibake.Surface {
	return gibake.Surface{Albedo: s.Color, Emission: s.Emission, Normal: s.Normal, Metallic: s.Metallic, Opacity: s.Opacity}
}

// GIInstanceSample is an inspector diagnostic. A textured material can
// have different values at every hit, so always identify the sample point.
type GIInstanceSample struct {
	Entity   string       `json:"entity"`
	Material string       `json:"material"`
	Sample   string       `json:"sample"`
	Albedo   matrix.Vec3  `json:"albedo"`
	Emission matrix.Vec3  `json:"emission"`
	Normal   matrix.Vec3  `json:"normal"`
	Metallic matrix.Float `json:"metallic"`
	Opacity  matrix.Float `json:"opacity"`
	Cutoff   matrix.Float `json:"cutoff"`
}

func (s GIInstanceSample) Summary() string {
	return fmt.Sprintf("First triangle center · Albedo %.3g · Emission %.3g · Normal %.3g · Metallic %.3g · Opacity %.3g · Cutoff %.3g", [3]matrix.Float(s.Albedo), [3]matrix.Float(s.Emission), [3]matrix.Float(s.Normal), s.Metallic, s.Opacity, s.Cutoff)
}

func (d *Document) InspectGIInstance(ctx context.Context, id string) (GIInstanceSample, error) {
	var result GIInstanceSample
	err := d.giWalk(ctx, func(e *entity, world matrix.Mat4, c gibake.Classification) error {
		if e.Id != id {
			return nil
		}
		if e.Mesh == "" || c.Mode != "static" {
			return fmt.Errorf("only static meshes supply GI material inputs (%s)", c.Reason)
		}
		mat, _, err := d.ResolveGIMaterial(*e, false)
		if err != nil {
			return err
		}
		verts, indices, err := d.Geometry(e.Mesh)
		if err != nil {
			return err
		}
		if mat.displace != nil {
			verts, err = mat.displacedVertices(ctx, world, verts)
			if err != nil {
				return err
			}
		}
		s, err := gibake.InspectSurface(gibake.Instance{ID: e.Id, Model: world, Material: giMaterial(mat, world), Vertices: verts, Indices: indices})
		if err != nil {
			return err
		}
		result = GIInstanceSample{Entity: e.Id, Material: e.Material, Sample: "first triangle center", Albedo: s.Albedo, Emission: s.Emission, Normal: s.Normal, Metallic: s.Metallic, Opacity: s.Opacity, Cutoff: mat.Cutoff}
		return nil
	})
	if err == nil && result.Entity == "" {
		err = fmt.Errorf("GI entity %q not found", id)
	}
	return result, err
}

func giMaterial(m GIMaterial, model matrix.Mat4) gibake.Material {
	result := gibake.Material{Surface: giSurface(m.GISurface), Cutoff: m.Cutoff, Fingerprint: m.DependencyHash}
	if m.Sample != nil {
		inv, transpose := model.Inverted(), model.Transpose()
		result.Sample = func(p gibake.Inputs) gibake.Surface {
			n := matrix.Mat4MultiplyVec4(transpose, matrix.Vec4{p.Normal[0], p.Normal[1], p.Normal[2], 0})
			return giSurface(m.Sample(GISurfacePoint{
				UV: p.UV, Position: p.Position, Normal: p.Normal, Color: matrix.Vec4FromArray(p.Color),
				ObjectPosition: inv.TransformPoint(p.Position),
				ObjectNormal:   matrix.Vec3{n[0], n[1], n[2]}.Normal(),
			}))
		}
	}
	return result
}

func giLight(id string, world matrix.Mat4, b stages.EntityDataBinding) (gibake.Light, error) {
	c := light.LightEntityData{
		Intensity: 5, Diffuse: matrix.Vec3One(), Specular: matrix.Vec3One(), Ambient: matrix.Vec3{.1, .1, .1},
		Constant: 1, Linear: .0014, Quadratic: .000007, Cutoff: .8433914, OuterCutoff: .6360782, CastsShadows: true,
	}
	if err := giDecode(b, &c); err != nil {
		return gibake.Light{}, err
	}
	if err := c.ValidateGI(); err != nil {
		return gibake.Light{}, err
	}
	c = c.WithLegacyColorDefaults()
	types := [...]string{"directional", "point", "spot"}
	if c.Type < 0 || int(c.Type) >= len(types) {
		return gibake.Light{}, fmt.Errorf("invalid light type %d", c.Type)
	}
	up := world.Up()
	if up.LengthSquared() == 0 {
		up = matrix.Vec3Up()
	}
	return gibake.Light{
		ID: id, Type: types[c.Type], Mode: c.BakeMode,
		Position: world.ExtractPosition(), Direction: up.Normal().Negative(), Color: c.Diffuse,
		Intensity:    matrix.Float(c.Intensity),
		Range:        matrix.Float(rendering.EffectiveLightRange(rendering.LightType(c.Type), c.Range)),
		Constant:     matrix.Float(c.Constant),
		Linear:       matrix.Float(c.Linear),
		Quadratic:    matrix.Float(c.Quadratic),
		Cutoff:       matrix.Float(c.Cutoff),
		OuterCutoff:  matrix.Float(c.OuterCutoff),
		CastsShadows: c.CastsShadows,
	}, nil
}

func giEnvironment(s *gibake.Scene, p lighting.Profile, lights []gibake.Light) {
	sun := -1
	for i, l := range lights {
		if l.Type == "directional" {
			if sun == -1 || l.CastsShadows {
				sun = i
			}
			if l.CastsShadows {
				break
			}
		}
	}
	dir := p.Sun()
	if sun >= 0 && !p.OverrideSun {
		dir = lights[sun].Direction
	}
	if p.Atmosphere.Enabled && p.Atmosphere.Clock {
		dir = p.Atmosphere.Sun(p.Azimuth, p.Elevation, 0)
		s.Warnings = append(s.Warnings, "The atmosphere clock is sampled at the authored start hour. Baked illumination remains fixed during play.")
	}
	if sun >= 0 {
		lights[sun].Direction = dir
	}
	if p.Atmosphere.Enabled {
		env := rendering.BakeSkyEnvironment(p.Atmosphere, dir)
		s.Sky = env.Zenith.Scale(2).Add(env.Horizon).Scale(1.0 / 3)
		if sun >= 0 && !p.Atmosphere.StageSun {
			lights[sun].Color, lights[sun].Intensity = env.SunRadiance, 1
		}
	} else if p.Skylight.Active() {
		s.Sky = matrix.Vec3One()
	}
	if p.Skylight.Active() {
		s.Sky = s.Sky.Multiply(p.Skylight.Color).Scale(matrix.Float(p.Skylight.Intensity))
	}
	for _, l := range lights {
		if l.Mode == "mixed" || l.Mode == "baked" {
			s.Lights = append(s.Lights, l)
		}
	}
}

// GIScene collects all static contributors, including off-camera objects
// beyond the bounds of any probe volume. Mesh instances share immutable data.
func (d *Document) GIScene(ctx context.Context, cfg lighting.Config, platform string, preview bool) (*gibake.Scene, error) {
	if !lighting.ValidPlatform(platform) {
		return nil, fmt.Errorf("invalid GI platform %q", platform)
	}
	s := &gibake.Scene{}
	var lights []gibake.Light
	type geometry struct {
		vertices []rendering.Vertex
		indices  []uint32
	}
	cache := map[string]geometry{}
	// Multiple submesh keys can refer to one large source model. Decode
	// each model once per walk, without retaining it across project edits.
	sets := map[string]kaiju_mesh.KaijuMeshSet{}
	materials := map[string]GIMaterial{}
	resolver := giMaterialResolver{Document: d, samplers: make(map[giSamplerKey]giSamplerEntry)}
	err := d.giWalk(ctx, func(e *entity, world matrix.Mat4, c gibake.Classification) error {
		for _, b := range e.DataBinding {
			switch b.RegistraionKey {
			case light.BindingKey():
				l, err := giLight(e.Id, world, b)
				if err != nil {
					return err
				}
				lights = append(lights, l)
			case light.GIVolumeKey():
				v := light.GIVolume{Enabled: true, Mode: "include", Size: matrix.Vec3{8, 4, 8}, Spacing: .5}
				if err := giDecode(b, &v); err != nil {
					return err
				}
				if !v.Enabled {
					continue
				}
				if err := v.ValidateGI(); err != nil {
					return err
				}
				box := v.Bounds(world)
				if box.Extent.IsNaN() || box.Extent.IsInf(0) || box.Extent[0] <= 0 || box.Extent[1] <= 0 || box.Extent[2] <= 0 {
					return fmt.Errorf("GI volume has invalid world bounds")
				}
				s.Volumes = append(s.Volumes, gibake.Volume{ID: e.Id, Mode: v.Mode, Min: box.Min(), Max: box.Max(), Spacing: matrix.Float(v.Spacing)})
			}
		}
		if e.Mesh != "" || hasBinding(e, light.GIContributionKey()) {
			s.Classifications = append(s.Classifications, c)
		}
		if e.Mesh == "" || c.Mode != "static" {
			return nil
		}
		g, ok := cache[e.Mesh]
		if !ok {
			var err error
			g.vertices, g.indices, err = d.geometryCached(e.Mesh, sets)
			if err == errNoTriangleSurface {
				return nil
			}
			if err != nil {
				return err
			}
			cache[e.Mesh] = g
		}
		// Reuse evaluated graphs and decoded textures across instances. The
		// model-dependent coordinate conversion is applied separately below.
		key, err := json.Marshal([]any{e.Material, e.ShaderData, e.Textures})
		if err != nil {
			return err
		}
		mat, ok := materials[string(key)]
		if !ok {
			var warnings []string
			mat, warnings, err = resolver.resolve(*e, preview)
			if err != nil {
				return err
			}
			if len(warnings) == 0 {
				materials[string(key)] = mat
			}
			s.Warnings = append(s.Warnings, warnings...)
		}
		mesh := e.Mesh
		if mat.displace != nil {
			g.vertices, err = mat.displacedVertices(ctx, world, g.vertices)
			if err != nil {
				return fmt.Errorf("entity %q (%s), material %q: %w", e.Name, e.Id, e.Material, err)
			}
			mesh += "@" + e.Id
		}
		s.Instances = append(s.Instances, gibake.Instance{ID: e.Id, Mesh: mesh, Model: world,
			Vertices: g.vertices, Indices: g.indices, Material: giMaterial(mat, world)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	giEnvironment(s, cfg.Resolve(d.Stage.Id, platform), lights)
	return s, nil
}
