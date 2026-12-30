/******************************************************************************/
/* light.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"unsafe"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/vulkan_const"
)

const (
	// MaxLocalLights is the capacity of the compatibility uniform block.
	// Per-view local lighting uses variable length LocalLightGrid records.
	MaxLocalLights           = 20
	cubeMapSides             = 6
	lightWidth               = 50
	lightHeight              = 50
	lightDirectionalScaleOut = 50.0
	lightShadowmapFilter     = vulkan_const.FilterLinear
	lightDepthFormat         = vulkan_const.FormatD16Unorm
	MaxCascades              = 3
	//lightDepthFormat       = vk.FormatD32Sfloat
)

var (
	lightDepthMaterial        [MaxCascades]weak.Pointer[Material]
	lightMaskedDepthMaterial  [MaxCascades]weak.Pointer[Material]
	lightSkinnedDepthMaterial [MaxCascades]weak.Pointer[Material]
	lightCubeDepthMaterial    weak.Pointer[Material]
)

type LightType int

const (
	LightTypeDirectional = LightType(iota)
	LightTypePoint
	LightTypeSpot
)

type GPULight struct {
	Matrix    [cubeMapSides]matrix.Mat4
	Position  matrix.Vec3
	_         float32
	Direction matrix.Vec3
	_         float32
}

type GPULightInfo struct {
	Position     matrix.Vec3
	Intensity    float32
	Direction    matrix.Vec3
	Cutoff       float32
	Ambient      matrix.Vec3
	OuterCutoff  float32
	Diffuse      matrix.Vec3
	Constant     float32
	Specular     matrix.Vec3
	Linear       float32
	Quadratic    float32
	NearPlane    float32
	FarPlane     float32
	Type         int32
	ShadowIndex  int32
	ClusterRange float32
	_            [2]int32
}

type LightsForRender struct {
	Lights     []Light
	HasChanges bool
	// Live excludes fixtures represented by a valid probe field. Both
	// slices are immutable for the lifetime of the frame.
	Live       []Light
	HasBaked   bool
	BakedCount int
	BakedSun   SkyEnvironment
}

type Light struct {
	baked            bool
	stableID         uint64
	rangeOverride    float32
	shadowPriority   float32
	device           *GPUDevice
	camera           cameras.Camera
	lightSpaceMatrix [cubeMapSides]matrix.Mat4
	ambient          matrix.Vec3
	diffuse          matrix.Vec3
	specular         matrix.Vec3
	direction        matrix.Vec3
	position         matrix.Vec3
	lastFollowPos    matrix.Vec3
	intensity        float32
	constant         float32
	linear           float32
	quadratic        float32
	clusterRange     float32
	cutoff           float32
	outerCutoff      float32
	lightType        LightType
	castsShadows     bool
	reset            bool
	frameDirty       bool
}

type LightShadowShaderData struct {
	ShaderDataBase
	LightIndex int32
	// CPU-only source after the GPU payload for transform-less drawings.
	modelSource *matrix.Mat4
}

func (t LightShadowShaderData) Size() int {
	return int(ShaderBaseDataSize +
		unsafe.Sizeof(LightShadowShaderData{}.LightIndex))
}

type maskedShadowShaderData struct {
	ShaderDataBase
	LightIndex  int32
	Opacity     float32
	modelSource *matrix.Mat4
	source      interface{ ShadowOpacity() float32 }
}

func (s *maskedShadowShaderData) Size() int {
	return int(ShaderBaseDataSize + unsafe.Sizeof(s.LightIndex) + unsafe.Sizeof(s.Opacity))
}

func (s *maskedShadowShaderData) SelectLights(lights LightsForRender) {
	s.LightIndex = lights.directionalShadowLightIndex()
	if s.modelSource != nil {
		s.model = *s.modelSource
	}
	if s.source != nil {
		s.Opacity = s.source.ShadowOpacity()
	}
}

func SetupLightMaterials(materialCache *MaterialCache) error {
	return SetupShadowCapacity(materialCache, MaxCascades)
}
func SetupShadowCapacity(materialCache *MaterialCache, capacity int) error {
	capacity = min(MaxCascades, max(0, capacity))
	materialCache.device.shadowCapacity = capacity
	clear(lightDepthMaterial[:])
	clear(lightMaskedDepthMaterial[:])
	clear(lightSkinnedDepthMaterial[:])
	setupMat := func(matKey string, materialCache *MaterialCache) (*Material, error) {
		mat, err := materialCache.Material(matKey)
		if err != nil {
			slog.Error("failed to load the material", "material", matKey, "error", err)
			return nil, err
		}
		return mat, nil
	}
	mats := []string{
		assets.MaterialDefinitionLightDepth,
		assets.MaterialDefinitionLightDepthCSM1,
		assets.MaterialDefinitionLightDepthCSM2,
	}
	masked := [...]string{
		assets.MaterialDefinitionMaskedDepth,
		assets.MaterialDefinitionMaskedDepthCSM1,
		assets.MaterialDefinitionMaskedDepthCSM2,
	}
	skinned := [...]string{
		assets.MaterialDefinitionSkinnedDepth,
		assets.MaterialDefinitionSkinnedDepthCSM1,
		assets.MaterialDefinitionSkinnedDepthCSM2,
	}
	// Older asset packs may lack specialized depth variants.
	hasMasked := materialCache.assetDatabase.Exists(masked[0])
	hasSkinned := materialCache.assetDatabase.Exists(skinned[0])
	// Local projections reuse the first depth pass even in a sunless scene.
	for i := range max(capacity, 1) {
		if mat, err := setupMat(mats[i], materialCache); err != nil {
			return err
		} else {
			lightDepthMaterial[i] = weak.Make(mat)
		}
		lightMaskedDepthMaterial[i] = weak.Pointer[Material]{}
		if hasMasked {
			mat, err := setupMat(masked[i], materialCache)
			if err != nil {
				return err
			}
			lightMaskedDepthMaterial[i] = weak.Make(mat)
		}
		if hasSkinned {
			mat, err := setupMat(skinned[i], materialCache)
			if err != nil {
				return err
			}
			lightSkinnedDepthMaterial[i] = weak.Make(mat)
		}
	}
	//if lightCubeDepthMaterial, err = setupMat(assets.MaterialDefinitionLightCubeDepth, materialCache); err != nil {
	//	return err
	//}
	return nil
}

// NewLight only initializes CPU-side light state. Shadow render passes are
// renderer-owned shared resources and must never be constructed while an
// editor entity is being attached.
func NewLight(device *GPUDevice, _ assets.Database, _ *MaterialCache, lightType LightType) Light {
	light := Light{
		ambient:     matrix.NewVec3(0.1, 0.1, 0.1),
		diffuse:     matrix.Vec3One(),
		specular:    matrix.Vec3One(),
		intensity:   1,
		constant:    1,
		linear:      0.0014,
		quadratic:   0.000007,
		direction:   matrix.Vec3Down(),
		lightType:   lightType,
		cutoff:      float32(matrix.Cos(matrix.Deg2Rad(32.5))),
		outerCutoff: float32(matrix.Cos(matrix.Deg2Rad(50.5))),
		reset:       true,
		device:      device,
	}
	for i := range cubeMapSides {
		light.lightSpaceMatrix[i].Reset()
	}
	v30 := matrix.Vec3Zero()
	switch light.lightType {
	case LightTypeDirectional:
		fallthrough
	default:
		const w, h = lightWidth, lightHeight
		light.camera = cameras.NewStandardCameraOrthographic(w, h, w, h, v30)
		light.camera.SetFarPlane(lightDirectionalScaleOut * 2.0)
	case LightTypePoint:
		light.camera = cameras.NewStandardCamera(lightDepthMapWidth, lightDepthMapHeight,
			lightDepthMapWidth, lightDepthMapHeight, v30)
		// Make FOV exactly large enough for each face of cubemap
		light.camera.SetFOV(90)
		light.camera.SetFarPlane(50.0)
	case LightTypeSpot:
		light.camera = cameras.NewStandardCamera(lightDepthMapWidth, lightDepthMapHeight,
			lightDepthMapWidth, lightDepthMapHeight, v30)
		light.camera.SetFOV(90)
		light.camera.SetNearPlane(0.01)
		light.camera.SetFarPlane(10.0)
	}
	light.SetRange(0)
	return light
}

func (l *Light) FrameDirty() bool { return l.frameDirty || l.reset }

func (l *Light) Type() LightType { return l.lightType }
func (l *Light) IsValid() bool   { return l.device != nil }

func (l *Light) SetBakeMode(mode string) { l.baked = mode == "baked" }
func (l *Light) IsBaked() bool           { return l.baked }

// BakedSun captures the environment without keeping the direct source in
// the renderer's light lists. Its direction points from the surface to the sun.
func (l *Light) BakedSun() SkyEnvironment {
	if l.lightType != LightTypeDirectional || !l.baked {
		return SkyEnvironment{}
	}
	return SkyEnvironment{SunDirection: l.direction.Negative(), SunRadiance: l.diffuse.Scale(matrix.Float(l.intensity))}
}
func (l *Light) CastsShadows() bool {
	return l.castsShadows
}

// directionalShadowLightIndex returns the GPU light index that owns the shared
// cascaded shadow maps. The current renderer has one set of directional CSM
// render passes, so exactly one directional light can cast shadows per frame.
func (l LightsForRender) directionalShadowLightIndex() int32 {
	for i := range min(len(l.Lights), MaxLocalLights) {
		light := &l.Lights[i]
		if light.IsValid() && light.Type() == LightTypeDirectional && light.CastsShadows() {
			return int32(i)
		}
	}
	return -1
}

func (t *LightShadowShaderData) SelectLights(lights LightsForRender) {
	t.LightIndex = lights.directionalShadowLightIndex()
	if t.modelSource != nil {
		t.model = *t.modelSource
	}
}

func lightTransformDrawingToDepth(drawing *Drawing, cascade uint8, shared DrawInstance) Drawing {
	copy := *drawing
	if copy.Static != nil {
		copy.Static = copy.Static.shadowSection(cascade)
		copy.Mesh = copy.Static.mesh
	}
	// Compiled materials share the surface record, including skinning and
	// displacement inputs. The shadow program recomputes the same coverage.
	if variant := drawing.Material.SelectRoot().shadowVariants[cascade]; variant != nil {
		copy.Material = drawing.Material.variantInstance(variant, drawing.Material.Textures)
		copy.SkipShadows = true
		return copy
	}
	copy.Material = lightDepthMaterial[cascade].Value()
	skin := drawing.ShaderData.SkinningHeader()
	skinned := lightSkinnedDepthMaterial[cascade].Value()
	if skin != nil && skinned != nil {
		copy.Material = skinned
		if pose, ok := shared.(*skinnedPassInstance); ok && pose.skin == skin {
			copy.ShaderData = pose
			return copy
		}
		base := NewShaderDataBase()
		copy.ShaderData = WithSurfaceSkin(&LightShadowShaderData{ShaderDataBase: base, LightIndex: -1}, drawing.ShaderData)
		LinkDrawInstanceLifecycle(drawing.ShaderData, copy.ShaderData)
		return copy
	}
	masked := lightMaskedDepthMaterial[cascade].Value()
	cutout := masked != nil && drawing.Material.shaderInfo.Name == "pbr_masked" && len(drawing.Material.Textures) > 0
	if cutout {
		copy.Material = drawing.Material.variantInstance(masked, drawing.Material.Textures[:1])
	}
	// Older asset packs may have only some of the cutout passes. Never
	// share a masked instance buffer layout with an opaque depth shader.
	if _, isMasked := shared.(*maskedShadowShaderData); shared != nil && shared.SkinningHeader() == nil && isMasked == cutout {
		copy.ShaderData = shared
		return copy
	}
	base := NewShaderDataBase()
	var modelSource *matrix.Mat4
	if drawing.Transform == nil {
		modelSource = drawing.ShaderData.Base().ModelPtr()
		base.SetModel(*modelSource)
	} else {
		base.SetModel(drawing.ShaderData.Base().InitModel)
	}
	if cutout {
		source, _ := drawing.ShaderData.(interface{ ShadowOpacity() float32 })
		copy.ShaderData = &maskedShadowShaderData{ShaderDataBase: base, LightIndex: -1, Opacity: 1, modelSource: modelSource, source: source}
	} else {
		copy.ShaderData = &LightShadowShaderData{ShaderDataBase: base, LightIndex: -1, modelSource: modelSource}
	}
	LinkDrawInstanceLifecycle(drawing.ShaderData, copy.ShaderData)
	return copy
}

func (l *Light) recalculate(camera cameras.Camera) {
	l.recalculateGrid(camera, nil)
}

func (l *Light) recalculateGrid(camera cameras.Camera, grid *shadowGrid) {
	if !l.reset && !camera.IsDirty() {
		return
	}
	if l.lightType == LightTypeDirectional {
		l.position = l.direction.Scale(-matrix.Float(camera.FarPlane()) * 0.5)
		l.position.AddAssign(l.lastFollowPos)
	}
	switch l.lightType {
	case LightTypeDirectional:
		direction := l.direction
		if direction.LengthSquared() == 0 {
			direction = matrix.Vec3Down()
		}
		direction.Normalize()
		up := matrix.Vec3Up()
		if matrix.Abs(direction.Y()) > 0.999 {
			up = matrix.Vec3Right()
		}
		rotation := matrix.Mat4LookAt(matrix.Vec3Zero(), direction, up)
		cameraToLight := camera.View()
		cameraToLight.Inverse()
		cameraToLight = matrix.Mat4Multiply(cameraToLight, rotation)
		splits := camera.CSMCascadeDistances()
		csmProjections := camera.LightFrustumCSMProjections()
		for i := range min(len(csmProjections), MaxCascades) {
			// Fit a rotation-invariant sphere around each camera slice. Computing
			// its extent in view space avoids cancellation at large world offsets.
			near := matrix.Float(receiverNear(splits, camera.NearPlane(), i))
			far := matrix.Float(splits[i])
			scale := far
			if camera.IsOrthographic() {
				scale = 1
			}
			proj := csmProjections[i]
			extent := matrix.Vec3{scale / proj[0], scale / proj[5], (far - near) * 0.5}
			center := matrix.Mat4MultiplyVec4(cameraToLight, matrix.Vec4{0, 0, -(near + far) * 0.5, 1})
			if grid != nil {
				// The distant map can cover a full turn. Keep its light-space
				// lattice fixed while the near maps follow the view direction.
				if c, ok := camera.(*shadowCamera); ok && c.anchored && i == c.count-1 {
					center = matrix.Mat4MultiplyVec4(rotation, camera.Position().AsVec4WithW(1))
					extent[2] = far
				}
				l.lightSpaceMatrix[i] = grid.cascade(i, rotation, center, extent.Length())
				continue
			}
			// Leave a texel border for filtering and snap in the fixed light
			// basis so sub-texel camera movement cannot slide the depth grid.
			texel := 2 * extent.Length() / (lightDepthMapWidth - 4)
			radius := texel * lightDepthMapWidth * 0.5
			view := rotation
			view.Translate(matrix.Vec3{-matrix.Round(center.X()/texel) * texel,
				-matrix.Round(center.Y()/texel) * texel, -center.Z()})
			var projection matrix.Mat4
			// Off-camera casters between the sun and the slice can still
			// shadow it. Vulkan depth increases along the light direction.
			projection.Orthographic(-radius, radius, -radius, radius,
				-radius-lightDirectionalScaleOut, radius)
			l.lightSpaceMatrix[i] = matrix.Mat4Multiply(view, projection)
		}
	case LightTypePoint:
	case LightTypeSpot:
	}
	l.reset = false
}

func (l *Light) minMaxFromCorners(view matrix.Mat4, corners geometry.FrustumCorners) matrix.Vec3MinMax {
	mm := matrix.NewVec3MinMax()
	for i := range corners {
		trf := matrix.Mat4MultiplyVec4(view, corners[i])
		mm.Min.SetX(min(mm.Min.X(), trf.X()))
		mm.Max.SetX(max(mm.Max.X(), trf.X()))
		mm.Min.SetY(min(mm.Min.Y(), trf.Y()))
		mm.Max.SetY(max(mm.Max.Y(), trf.Y()))
		mm.Min.SetZ(min(mm.Min.Z(), trf.Z()))
		mm.Max.SetZ(max(mm.Max.Z(), trf.Z()))
	}
	return mm
}

func (l *Light) transformToGPULight() GPULight {
	g := GPULight{
		Position:  l.position,
		Direction: l.direction,
	}
	for i := range g.Matrix {
		g.Matrix[i] = l.lightSpaceMatrix[i]
	}
	return g
}

func (l *Light) transformToGPULightInfo() GPULightInfo {
	return GPULightInfo{
		Position:     l.position,
		Intensity:    l.intensity,
		Cutoff:       l.cutoff,
		Direction:    l.direction,
		OuterCutoff:  l.outerCutoff,
		Ambient:      l.ambient,
		Constant:     l.constant,
		Diffuse:      l.diffuse,
		Linear:       l.linear,
		Specular:     l.specular,
		Quadratic:    l.quadratic,
		NearPlane:    float32(l.camera.NearPlane()),
		FarPlane:     float32(l.camera.FarPlane()),
		Type:         int32(l.lightType),
		ShadowIndex:  -1,
		ClusterRange: l.clusterRange,
	}
}

func (l *Light) WorldSpace(followcam cameras.Camera) matrix.Vec3 {
	l.recalculate(followcam)
	return l.position
}

func (l *Light) Direction(followcam cameras.Camera) matrix.Vec3 {
	l.recalculate(followcam)
	return l.direction
}

func (l *Light) SetPosition(position matrix.Vec3) {
	if l.lightType == LightTypeDirectional {
		return
	}
	if l.position.Equals(position) {
		return
	}
	l.position = position
	l.setDirty()
}

func (l *Light) SetDirection(dir matrix.Vec3) {
	if l.direction.Equals(dir) {
		return
	}
	l.direction = dir
	l.setDirty()
}

func (l *Light) SetIntensity(intensity float32) {
	if matrix.Approx(l.intensity, intensity) {
		return
	}
	l.intensity = intensity
	l.setDirty()
}

func (l *Light) SetConstant(constant float32) {
	if matrix.Approx(l.constant, constant) {
		return
	}
	l.constant = constant
	l.setDirty()
}

func (l *Light) SetLinear(linear float32) {
	if matrix.Approx(l.linear, linear) {
		return
	}
	l.linear = linear
	l.setDirty()
}

func (l *Light) SetQuadratic(quadratic float32) {
	if matrix.Approx(l.quadratic, quadratic) {
		return
	}
	l.quadratic = quadratic
	l.setDirty()
}

// StableID identifies a light across frame snapshots and view reordering.
// Zero is reserved for unregistered lights.
func (l *Light) StableID() uint64      { return l.stableID }
func (l *Light) SetStableID(id uint64) { l.stableID = id }

// Range is the authored override. Zero selects the type's automatic range.
func (l *Light) Range() float32 { return l.rangeOverride }

// EffectiveRange is the influence radius used for culling and shading.
func (l *Light) EffectiveRange() float32 { return l.clusterRange }

func (l *Light) SetRange(radius float32) {
	if !(radius > 0) || matrix.IsInf(radius, 0) {
		radius = 0
	}
	l.rangeOverride = radius
	l.setEffectiveRange(EffectiveLightRange(l.lightType, radius))
}

// EffectiveLightRange shares the automatic cutoff with the offline baker.
func EffectiveLightRange(kind LightType, radius float32) float32 {
	if radius > 0 && !matrix.IsInf(radius, 0) {
		return radius
	}
	switch kind {
	case LightTypePoint:
		return 50
	case LightTypeSpot:
		return 10
	}
	return 0
}

// ShadowPriority biases shadow refresh scheduling without changing intensity.
func (l *Light) ShadowPriority() float32 { return l.shadowPriority }
func (l *Light) SetShadowPriority(priority float32) {
	if matrix.IsNaN(priority) || matrix.IsInf(priority, 0) {
		priority = 0
	}
	if l.shadowPriority != priority {
		l.shadowPriority = priority
		l.setDirty()
	}
}

// SetClusterRange sets the influence radius in world units for clustered
// point and spot lights. Their last 10% fades to zero. A nonpositive range
// makes the light unbounded. Use SetRange(0) to restore automatic reach.
func (l *Light) SetClusterRange(radius float32) {
	l.rangeOverride = max(0, radius)
	l.setEffectiveRange(radius)
}

func (l *Light) setEffectiveRange(radius float32) {
	if l.clusterRange == radius {
		return
	}
	l.clusterRange = radius
	l.setDirty()
}

func (l *Light) SetCutoff(cutoff float32) {
	if matrix.Approx(l.cutoff, cutoff) {
		return
	}
	l.cutoff = cutoff
	l.setDirty()
}

func (l *Light) SetOuterCutoff(outerCutoff float32) {
	if matrix.Approx(l.outerCutoff, outerCutoff) {
		return
	}
	l.outerCutoff = outerCutoff
	l.setDirty()
}

func (l *Light) SetAmbient(ambient matrix.Vec3) {
	if l.ambient.Equals(ambient) {
		return
	}
	l.ambient = ambient
	l.setDirty()
}

func (l *Light) SetDiffuse(diffuse matrix.Vec3) {
	if l.diffuse.Equals(diffuse) {
		return
	}
	l.diffuse = diffuse
	l.setDirty()
}

func (l *Light) SetSpecular(specular matrix.Vec3) {
	if l.specular.Equals(specular) {
		return
	}
	l.specular = specular
	l.setDirty()
}

func (l *Light) SetCastsShadows(castsShadows bool) {
	if l.castsShadows == castsShadows {
		return
	}
	l.castsShadows = castsShadows
	l.setDirty()
}

func (l *Light) ResetFrameDirty() bool {
	wasReset := l.frameDirty || l.reset
	l.frameDirty = false
	l.reset = false
	return wasReset
}

func (l *Light) setDirty() {
	l.frameDirty = true
	l.reset = true
}
