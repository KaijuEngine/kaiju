/******************************************************************************/
/* global_shader_data.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

type PointShadow struct {
	Point    matrix.Vec2 // X,Z
	Radius   float32
	Strength float32
}

type GlobalShaderData struct {
	View                  matrix.Mat4
	Projection            matrix.Mat4
	UIView                matrix.Mat4
	UIProjection          matrix.Mat4
	CameraPosition        matrix.Vec4
	UICameraPosition      matrix.Vec3
	Time                  float32
	ScreenSize            matrix.Vec2
	CascadeCount          int32
	ShadowOrigins         uint32
	CascadePlaneDistances [4]float32
	VertLights            [MaxLocalLights]GPULight
	LightInfos            [MaxLocalLights]GPULightInfo
	// Keep this tail in std140 order with kaiju.glsl. Older shaders read
	// just the prefix, including the existing directional shadow uniforms.
	SceneSky         matrix.Vec4
	SceneHorizon     matrix.Vec4
	SceneGround      matrix.Vec4
	SceneSun         matrix.Vec4
	SceneSunRadiance matrix.Vec4
	SceneIndirect    matrix.Vec4
	ClusteredLights
	SkyGrids           [2]matrix.Vec4
	SkyParams, SkyTint matrix.Vec4
	reflectionUniforms
	Atmosphere atmosphereUniforms
	Post       postUniforms
	// Normalized bounds of a pixel-perfect world view. Empty for regular cameras.
	PixelRect matrix.Vec4
}

func (ubo *GlobalShaderData) setSky(env SkyEnvironment) {
	ubo.SceneSky = env.Zenith.AsVec4WithW(1)
	ubo.SceneHorizon = env.Horizon.AsVec4WithW(env.Exposure)
	ubo.SceneGround = env.Ground.AsVec4WithW(min(1, max(0, env.Transmission)))
	ubo.SceneSun = env.SunDirection.AsVec4WithW(max(0, env.AerialDensity))
	ubo.SceneSunRadiance = env.SunRadiance.AsVec4WithW(0)
}

// Material shaders query incident light independently of the background.
// Supplying the key here avoids creating or temporarily replacing stage
// entities, including when other views render simultaneously.
func (ubo *GlobalShaderData) setSkyKey(env SkyEnvironment) {
	ubo.CascadeCount = 0
	if env.SunDirection.Length() > 0 {
		ubo.LightInfos[0] = GPULightInfo{
			Type: int32(LightTypeDirectional), Direction: env.SunDirection.Normal().Negative(),
			Diffuse: env.SunRadiance, Specular: env.SunRadiance,
			Intensity: 1, ShadowIndex: -1,
		}
	}
}

// Snapshots can move between slots, be reused at a new pose or belong to
// different cameras. Cache the actual inputs to Light.recalculate per view.
type cascadeCameraKey struct {
	paged       bool
	anchored    bool
	gridLight   int32
	view        matrix.Mat4
	near, far   float32
	ortho       bool
	splits      [4]float32
	projections [MaxCascades]matrix.Mat4
	count       int
}

// Keep CPU culling in sync with the UBO recorded for this view. Updating
// all view UBOs before recording draws must not overwrite another view's
// light matrices or mutate the caller's retained frame snapshot.
type viewLights struct {
	atmosphere         atmosphereCache
	profileCamera      shadowCamera
	sunOverride        matrix.Vec3
	camera             cascadeCameraKey
	receiverProjection matrix.Mat4
	receiverViewport   matrix.Vec4
	shadowGrid         shadowGrid
	values             [MaxLocalLights]Light
	count              int
}

func (v *viewLights) capture(camera cameras.Camera, src LightsForRender) LightsForRender {
	return v.captureGrid(camera, src, false)
}

func (v *viewLights) captureGrid(camera cameras.Camera, src LightsForRender, paged bool) LightsForRender {
	limit := min(len(src.Lights), len(v.values))
	if limit < v.count {
		clear(v.values[limit:v.count])
	}
	var key cascadeCameraKey
	haveCamera := false
	for i := range limit {
		in, out := &src.Lights[i], &v.values[i]
		if !in.IsValid() {
			if out.IsValid() {
				*out = Light{}
			}
			continue
		}
		if in.lightType != LightTypeDirectional || camera == nil {
			*out = *in
			continue
		}
		adjusted := *in
		if v.sunOverride != (matrix.Vec3{}) && int32(i) == src.directionalShadowLightIndex() {
			adjusted.direction = v.sunOverride
			in = &adjusted
		}
		if !haveCamera {
			if c, ok := camera.(*shadowCamera); ok {
				key.anchored = c.anchored
			}
			key.view, key.near, key.far = camera.View(), camera.NearPlane(), camera.FarPlane()
			key.ortho = camera.IsOrthographic()
			key.splits = camera.CSMCascadeDistances()
			key.count = copy(key.projections[:], camera.LightFrustumCSMProjections())
			if paged && key.count > 0 && key.splits[0] > 0 {
				key.gridLight = src.directionalShadowLightIndex()
				key.paged = key.gridLight >= 0
			}
			if key.paged {
				// Retain the unjittered lens from the typed snapshot. An
				// interface assertion per cascade can allocate when the Go
				// runtime populates its type assertion cache during idle.
				v.receiverProjection, v.receiverViewport = camera.Projection(), camera.Viewport()
				v.shadowGrid.move(camera.Position(), matrix.Float(key.splits[0]), !v.camera.paged)
			}
			haveCamera = true
		}
		if out.IsValid() && out.lightType == LightTypeDirectional && out.direction == in.direction &&
			out.lastFollowPos == in.lastFollowPos && v.camera == key {
			// Color, intensity, and shadow ownership can change independently.
			matrices, position := out.lightSpaceMatrix, out.position
			*out = *in
			out.lightSpaceMatrix, out.position, out.reset = matrices, position, false
			continue
		}
		*out = *in
		out.reset = true
		if key.paged && int32(i) == key.gridLight {
			out.recalculateGrid(camera, &v.shadowGrid)
		} else {
			out.recalculate(camera)
		}
	}
	v.camera, v.count = key, limit
	return LightsForRender{Lights: v.values[:limit], HasChanges: src.HasChanges}
}

// lights contains the view-specific transforms prepared by viewLights.capture.
func globalShaderDataForCamera(camera cameras.Camera, uiCamera cameras.Camera, lights LightsForRender, runtime float32, screenSize matrix.Vec2) GlobalShaderData {
	ubo := GlobalShaderData{
		View:         matrix.Mat4Identity(),
		Projection:   matrix.Mat4Identity(),
		UIView:       matrix.Mat4Identity(),
		UIProjection: matrix.Mat4Identity(),
		Time:         runtime,
		ScreenSize:   screenSize,
	}
	if camera != nil {
		camOrtho := matrix.Float(0)
		if camera.IsOrthographic() {
			camOrtho = 1
		}
		ubo.View = camera.View()
		ubo.Projection = camera.Projection()
		ubo.CameraPosition = camera.Position().AsVec4WithW(camOrtho)
		ubo.CascadeCount = int32(camera.NumCSMCascades())
		csmCascadeDistances := camera.CSMCascadeDistances()
		ubo.CascadePlaneDistances = [4]float32{
			float32(csmCascadeDistances[0]),
			float32(csmCascadeDistances[1]),
			float32(csmCascadeDistances[2]),
			float32(csmCascadeDistances[3]),
		}
	}
	if uiCamera != nil {
		ubo.UIView = uiCamera.View()
		ubo.UIProjection = uiCamera.Projection()
		ubo.UICameraPosition = uiCamera.Position()
	}
	if camera != nil {
		shadowLightIndex := lights.directionalShadowLightIndex()
		for i := range lights.Lights {
			if lights.Lights[i].IsValid() {
				ubo.VertLights[i] = lights.Lights[i].transformToGPULight()
				info := lights.Lights[i].transformToGPULightInfo()
				if int32(i) == shadowLightIndex {
					info.ShadowIndex = 0
				}
				ubo.LightInfos[i] = info
			}
		}
	}
	return ubo
}
