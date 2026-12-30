/******************************************************************************/
/* light_data_binding.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_light

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/lighting"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

var bindingKey = ""

type LightType int

const (
	LightTypeDirectional = LightType(iota)
	LightTypePoint
	LightTypeSpot
)

func init() {
	engine.RegisterEntityData(LightEntityData{})
}

func BindingKey() string {
	if bindingKey == "" {
		bindingKey = pod.QualifiedNameForLayout(LightEntityData{})
	}
	return bindingKey
}

type LightEntityData struct {
	Ambient        matrix.Vec3 `default:"0.1,0.1,0.1" tip:"Set the red, green and blue contribution of ambient light on surfaces that use it."`
	Diffuse        matrix.Vec3 `default:"1,1,1" tip:"Set the RGB color of direct light scattered by the surface."`
	Specular       matrix.Vec3 `default:"1,1,1" tip:"Set the RGB color of reflected highlights on materials that use specular lighting."`
	Intensity      float32     `default:"5" tip:"Scale the brightness of this light. Higher values deliver more light to the same surface."`
	Constant       float32     `default:"1" tip:"Set the constant term in distance attenuation for point and spot lights. Increasing it dims the light at all distances."`
	Linear         float32     `default:"0.0014" tip:"Add this coefficient times distance to the attenuation denominator. Higher values make light fade faster with distance."`
	Quadratic      float32     `default:"0.000007" tip:"Add this coefficient times distance squared to the attenuation denominator. Higher values dim distant surfaces more strongly."`
	Cutoff         float32     `default:"0.8433914458128857" tip:"Set the cosine of the inner spotlight half-angle. Higher values narrow the fully lit cone."`                          // matrix.Cos(matrix.Deg2Rad(32.5))
	OuterCutoff    float32     `default:"0.636078220277764" tip:"Set the cosine of the outer spotlight half-angle where light reaches zero. Use a value below Cutoff for a soft edge."` // matrix.Cos(matrix.Deg2Rad(50.5))
	Type           LightType   `tip:"Choose parallel directional light, a point source radiating in all directions or a spotlight with a cone."`
	CastsShadows   bool        `default:"true" tip:"Allow geometry to cast shadows from this light when shadow rendering is enabled."`
	Range          float32     `default:"0" tip:"Set how far this point or spot light reaches in world units. Enter 0 for Automatic. The light fades out near the edge."`
	ShadowPriority float32     `default:"0" tip:"Enter 0 for Automatic. Positive values favor this light when shadows compete for updates. Negative values lower its priority. Requires Casts Shadows."`
	BakeMode       string      `default:"realtime" options:"realtime,mixed,baked" tip:"Real-time keeps the light live. Mixed bakes bounce and keeps direct light, shadows and highlights live. Baked stores diffuse light in probes and skips all live work for this light."`
}

// WithLegacyColorDefaults repairs light bindings written by editor versions
// that failed to apply matrix vector default tags. That defect serialized all
// three color fields as zero, making the light permanently black after reload.
// A partial zero value is left alone so authored color choices are preserved.
func (c LightEntityData) WithLegacyColorDefaults() LightEntityData {
	zero := matrix.Vec3Zero()
	if c.Ambient == zero && c.Diffuse == zero && c.Specular == zero {
		c.Ambient = matrix.NewVec3(0.1, 0.1, 0.1)
		c.Diffuse = matrix.Vec3One()
		c.Specular = matrix.Vec3One()
	}
	return c
}

type LightModule struct {
	lightEntry *lighting.LightEntry
	entity     *engine.Entity
	host       *engine.Host
	applied    LightEntityData
	Data       LightEntityData
}

func (c LightEntityData) Init(e *engine.Entity, host *engine.Host) {
	lm := &LightModule{entity: e, host: host, Data: c.WithLegacyColorDefaults()}
	e.AddNamedData("LightModule", lm)
	if c.BakeMode == "baked" {
		// Fixed fixtures are only needed by views with no valid field. No
		// pose follower or live light registration for normal baked play.
		l := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightType(c.Type))
		lm.Data.Apply(&l)
		ApplyPose(&l, &e.Transform)
		remove := host.Lighting().Lights.AddBaked(l)
		e.OnDestroy.Add(remove)
		return
	}
	lm.update(0)
	// Sample the final pose after physics and gameplay. The light pool belongs
	// to the host thread, including registration changes on activation.
	cancel := host.AddPoseFollower(lm.update)
	e.OnDestroy.Add(func() {
		cancel()
		lm.remove()
	})
}

// Apply sets the authored controls shared by Stage previews and Play.
func (c LightEntityData) Apply(light *rendering.Light) {
	light.SetBakeMode(c.BakeMode)
	light.SetAmbient(c.Ambient)
	light.SetDiffuse(c.Diffuse)
	light.SetSpecular(c.Specular)
	light.SetIntensity(c.Intensity)
	light.SetConstant(c.Constant)
	light.SetLinear(c.Linear)
	light.SetQuadratic(c.Quadratic)
	light.SetCutoff(c.Cutoff)
	light.SetOuterCutoff(c.OuterCutoff)
	light.SetCastsShadows(c.CastsShadows)
	light.SetRange(c.Range)
	light.SetShadowPriority(c.ShadowPriority)
}

// ApplyPose follows the world transform, including a rotating parent rig.
func ApplyPose(light *rendering.Light, transform *matrix.Transform) {
	if light.Type() == rendering.LightTypePoint {
		light.SetPosition(transform.WorldPosition())
		return
	}
	world := transform.WorldMatrix()
	light.SetPosition(world.ExtractPosition())
	up := world.Up()
	// A scale animation can collapse the local Y axis for a frame.
	if up.LengthSquared() == 0 {
		up = matrix.Vec3Up()
	}
	light.SetDirection(up.Normal().Negative())
}

func (c *LightModule) remove() {
	if c.lightEntry != nil {
		c.host.Lighting().Lights.Remove(c.lightEntry)
		c.lightEntry = nil
	}
}

func (c *LightModule) update(_ float64) {
	if !c.entity.IsActive() {
		c.remove()
		return
	}
	if c.lightEntry == nil || c.applied.Type != c.Data.Type {
		c.remove()
		l := rendering.NewLight(c.host.Window.GpuInstance.PrimaryDevice(),
			c.host.AssetDatabase(), c.host.MaterialCache(), rendering.LightType(c.Data.Type))
		c.Data.Apply(&l)
		c.lightEntry = c.host.Lighting().Lights.Add(&c.entity.Transform, l)
		c.applied = c.Data
	} else if c.applied != c.Data {
		c.Data.Apply(&c.lightEntry.Light)
		c.applied = c.Data
	}
	ApplyPose(&c.lightEntry.Light, &c.entity.Transform)
}
