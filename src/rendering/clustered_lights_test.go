package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestClusteredLightLayout(t *testing.T) {
	var data GlobalShaderData
	if packedOffset(data, unsafe.Offsetof(data.ClusterParams)) != 10976 || packedOffset(data, unsafe.Offsetof(data.ClusterMasks)) != 10992 ||
		packedSize(data.ClusteredLights) != 144 || packedOffset(data.LightInfos[0], unsafe.Offsetof(data.LightInfos[0].ClusterRange)) != 100 ||
		packedSize(data) > 16*1024 {
		t.Fatal("clustered lighting must match kaiju.glsl and fit the minimum Vulkan UBO capacity")
	}
}

// Mirror the compatibility mask for shaders using the old global uniforms.
func clusterTestMask(ubo *GlobalShaderData, point matrix.Vec3) uint32 {
	params := ubo.ClusterParams
	mask := uint32(params[3])
	if params[0] == 2 {
		eye := matrix.Mat4MultiplyVec4(ubo.View, point.AsVec4WithW(1))
		clip := matrix.Mat4MultiplyVec4(ubo.Projection, eye)
		x := int(matrix.Clamp((clip[0]/clip[3]+1)*8, 0, 15))
		y := int(matrix.Clamp((clip[1]/clip[3]+1)*4, 0, 7))
		depth := -eye[2]
		if ubo.CameraPosition[3] == 0 {
			depth = matrix.Log2(depth)
		}
		z := int(matrix.Clamp(depth*params[1]+params[2], 0, 7))
		mask |= ubo.ClusterMasks[x] & ubo.ClusterMasks[16+y] & ubo.ClusterMasks[24+z]
	}
	return mask
}

func TestClusteredLightsConservativeBounds(t *testing.T) {
	g := &GPUDevice{}
	for _, cam := range []*cameras.StandardCamera{
		cameras.NewStandardCamera(16, 8, 16, 8, matrix.Vec3Zero()),
		cameras.NewStandardCameraOrthographic(16, 8, 16, 8, matrix.Vec3Zero()),
	} {
		cam.SetPositionAndLookAt(matrix.Vec3Zero(), matrix.Vec3{0, 0, -1})
		cam.SetFOV(90)
		cam.SetNearPlane(.125)
		cam.SetFarPlane(64)
		lights := LightsForRender{Lights: make([]Light, MaxLocalLights)}
		lights.Lights[0] = NewLight(g, nil, nil, LightTypeDirectional)
		lights.Lights[1] = NewLight(g, nil, nil, LightTypePoint)
		lights.Lights[1].SetClusterRange(.75)
		lights.Lights[1].SetPosition(matrix.Vec3{0, 0, .2}) // straddles the eye
		lights.Lights[2] = NewLight(g, nil, nil, LightTypePoint)
		lights.Lights[2].SetClusterRange(0)
		lights.Lights[3] = NewLight(g, nil, nil, LightTypePoint)
		lights.Lights[3].SetPosition(matrix.Vec3{0, 0, -120})
		lights.Lights[19] = NewLight(g, nil, nil, LightTypeSpot)
		lights.Lights[19].SetClusterRange(.6)
		center := matrix.Vec3{-2, 1, -4}
		lights.Lights[19].SetPosition(center)
		data := globalShaderDataForCamera(cam, nil, lights, 0, matrix.Vec2{16, 8})
		data.Projection[8] += .02
		data.Projection[9] -= .02
		data.buildLightClusters(cam, lights)
		check := func(point matrix.Vec3, want uint32) {
			t.Helper()
			if got := clusterTestMask(&data, point); got != want {
				t.Fatalf("ortho=%v, point=%v got mask %#x, want %#x", cam.IsOrthographic(), point, got, want)
			}
		}
		const global = 1 | 1<<2
		check(matrix.Vec3{0, 0, -.3}, global|1<<1)
		for _, point := range []matrix.Vec3{{5, 1, -4}, {-2, -3, -4}, {-2, 1, -40}} {
			check(point, global)
		}
		for x := -3; x <= 3; x++ {
			for y := -3; y <= 3; y++ {
				for z := -3; z <= 3; z++ {
					offset := matrix.Vec3{matrix.Float(x), matrix.Float(y), matrix.Float(z)}
					if offset != matrix.Vec3Zero() {
						offset = offset.Normal().Scale(.5999)
					}
					check(center.Add(offset), global|1<<19)
				}
			}
		}
	}
}

func TestClusteredLightingViewUpdate(t *testing.T) {
	var data GlobalShaderData
	g := &GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{nil: {}}}
	g.globalUniforms[nil].mapped[0] = unsafe.Pointer(&data)
	cam := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3{0, 0, 4})
	cam.SetLookAt(matrix.Vec3Zero())
	v := newRenderView(RenderViewOptions{Name: DefaultRenderViewName, ClusteredLighting: true}, 0)
	frame := newRenderViewFrame(v)
	v.SetClusteredLighting(false)
	lights := LightsForRender{Lights: make([]Light, MaxLocalLights)}
	for i := range lights.Lights {
		lights.Lights[i] = NewLight(g, nil, nil, LightTypePoint)
		lights.Lights[i].SetClusterRange(.5)
	}
	update := func() {
		if err := g.updateGlobalUniformBufferForView(frame, cam, nil, lights, 0); err != nil {
			t.Fatal(err)
		}
	}
	if n := testing.AllocsPerRun(100, update); n != 0 {
		t.Fatalf("per-view update with %d lights allocated %v times", MaxLocalLights, n)
	}
	if got := clusterTestMask(&data, matrix.Vec3Zero()); got != (1<<MaxLocalLights)-1 {
		t.Fatalf("incomplete mask, got %#x", got)
	}
	lights.Lights = nil
	update()
	if data.ClusteredLights != (ClusteredLights{ClusterParams: matrix.Vec4{1}}) {
		t.Fatal("removed lights leaked into the next frame")
	}
	frame = newRenderViewFrame(v)
	update()
	if data.ClusteredLights != (ClusteredLights{ClusterParams: matrix.Vec4{1}}) {
		t.Fatal("deprecated view switch disabled automatic lighting")
	}
}

func TestProfileKeepsVisibleLightAcrossCameraSort(t *testing.T) {
	var u GlobalShaderData
	g := &GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{nil: {}}}
	g.globalUniforms[nil].mapped[0] = unsafe.Pointer(&u)
	cam := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3{0, 0, 6})
	profile, _ := lighting.Preset("balanced")
	profile.Clustered = true
	v := newRenderView(RenderViewOptions{Name: DefaultRenderViewName, Lighting: profile}, 0)
	lights := LightsForRender{Lights: make([]Light, 5)}
	for i := range lights.Lights {
		lights.Lights[i] = NewLight(g, nil, nil, LightTypePoint)
		lights.Lights[i].SetIntensity(1)
		lights.Lights[i].SetClusterRange(4)
	}
	// Moving the camera across the midpoint swaps the last two lights
	// in the host's distance-sorted list. Both still reach the origin.
	for _, x := range []matrix.Float{-.25, .25} {
		cam.SetPositionAndLookAt(matrix.Vec3{x, 0, 6}, matrix.Vec3Zero())
		lights.Lights[3].SetPosition(matrix.Vec3{4 * x, 1, 0})
		lights.Lights[4].SetPosition(matrix.Vec3{-4 * x, 1, 0})
		if err := g.updateGlobalUniformBufferForView(newRenderViewFrame(v), cam, nil, lights, 0); err != nil {
			t.Fatal(err)
		}
		if got := clusterTestMask(&u, matrix.Vec3Zero()); got != 0b11111 {
			t.Fatalf("camera x=%g dropped a light reaching the receiver: %05b", x, got)
		}
	}
	profile.Clustered = false
	if err := v.SetLighting(profile); err != nil {
		t.Fatal(err)
	}
	if err := g.updateGlobalUniformBufferForView(newRenderViewFrame(v), cam, nil, lights, 0); err != nil {
		t.Fatal(err)
	}
	if got := clusterTestMask(&u, matrix.Vec3Zero()); got != 0b11111 {
		t.Fatalf("retired profile option dropped a visible light: %05b", got)
	}
}

func TestMaterialLightMask(t *testing.T) {
	if MaxLocalLights > 24 {
		t.Fatal("the global mask requires exact float32 integer representation")
	}
	var u GlobalShaderData
	u.LightInfos[1].Intensity = 1
	u.LightInfos[5].Ambient[0] = 0.1
	u.LightInfos[8].Ambient[1] = 0.1
	u.LightInfos[13].Ambient[2] = 0.1
	u.LightInfos[MaxLocalLights-1].Intensity = 2
	u.materialLightMask()
	if got := clusterTestMask(&u, matrix.Vec3Zero()); got != 1<<1|1<<5|1<<8|1<<13 {
		t.Fatalf("legacy slots including ambient and holes: %#x", got)
	}
	u.LightInfos[8] = GPULightInfo{}
	u.materialLightMask()
	if got := clusterTestMask(&u, matrix.Vec3Zero()); got != 1<<1|1<<5|1<<13|1<<(MaxLocalLights-1) {
		t.Fatalf("legacy slots after removal: %#x", got)
	}
	for _, mode := range []matrix.Float{1, 2} {
		u.ClusterParams = matrix.Vec4{mode, 4, 5, 17}
		before := u.ClusteredLights
		u.materialLightMask()
		if u.ClusteredLights != before {
			t.Fatal("overwrote clustered view")
		}
	}
}

func BenchmarkBuildLightClusters(b *testing.B) {
	cam := cameras.NewStandardCamera(1920, 1080, 1920, 1080, matrix.Vec3{0, 0, 4})
	cam.SetLookAt(matrix.Vec3Zero())
	g := &GPUDevice{}
	lights := LightsForRender{Lights: make([]Light, MaxLocalLights)}
	for i := range lights.Lights {
		lights.Lights[i] = NewLight(g, nil, nil, LightTypePoint)
		lights.Lights[i].SetClusterRange(2)
		lights.Lights[i].SetPosition(matrix.Vec3{matrix.Float(i%5 - 2), 0, -matrix.Float(i)})
	}
	data := globalShaderDataForCamera(cam, nil, lights, 0, matrix.Vec2{1920, 1080})
	b.ReportAllocs()
	for b.Loop() {
		data.buildLightClusters(cam, lights)
	}
}
