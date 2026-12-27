package material_workspace

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

type studioPreviewHost struct {
	editor_workspace.WorkspaceEditorInterface
	files *project_file_system.FileSystem
}

func (s studioPreviewHost) ProjectFileSystem() *project_file_system.FileSystem { return s.files }

func TestPreviewTemporaryPanorama(t *testing.T) {
	files, err := project_file_system.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	if err := files.Mkdir("Content", 0755); err != nil {
		t.Fatal(err)
	}
	image := append([]byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 1 +X 1\n"), 128, 64, 32, 131)
	const path = "Content/studio.hdr"
	if err := files.WriteFile(path, image, 0600); err != nil {
		t.Fatal(err)
	}
	p := studioPreview{ed: studioPreviewHost{files: &files}}
	if err := p.environment(path); err != nil || p.panorama == "" {
		t.Fatalf("panorama import: %v", err)
	}
	last := p.panorama
	if err := p.environment("../other.hdr"); err == nil || p.panorama != last || p.environmentPath != path {
		t.Fatal("bad path replaced environment")
	}
	if err := p.environment(""); err != nil || p.panorama != "" || authoring.StudioLighting().Reflections.Map != "" {
		t.Fatalf("clear panorama: %v", err)
	}
}

func TestPreviewProgramIdentity(t *testing.T) {
	d := materials.StockPBR()
	o := materialbuild.Options{ID: "editor", PBR: true, Skinned: true, Picking: true, CastShadows: true}
	first, opt := previewPlan(d, o, 0)
	if first.err != nil || !opt.Skinned || opt.Picking || !opt.CastShadows || !opt.PBR {
		t.Fatalf("preview options %+v, %v", opt, first.err)
	}
	d.Parameters[2].Default[0] = .3
	d.Parameters[2].Label = "Rim"
	d.Nodes[0].Position = [2]matrix.Float{10, 20}
	next, other := previewPlan(d, o, 1)
	if next.err != nil || next.key != first.key || other.ID == opt.ID || other.ID == o.ID {
		t.Fatalf("parameter edit changed program or pin aliases active %+v %v", other, next.err)
	}
	d.Nodes = append(d.Nodes, materials.Apply("ink", "mul", "radiance", "roughness"))
	d.Outputs["emission"] = "ink"
	next, other = previewPlan(d, o, 0)
	if next.err != nil || next.key == first.key || opt.ID != other.ID {
		t.Fatalf("structural edit failed to reuse compatible ABI %s %s %v", opt.ID, other.ID, next.err)
	}
	d.Parameters[0].Asset = "new.png"
	next, other = previewPlan(d, o, 0)
	if next.err != nil || next.key == first.key || opt.ID == other.ID {
		t.Fatalf("different samplers aliased: %s %s %v", opt.ID, other.ID, next.err)
	}
}

func TestStudioPublishedSDKAndLiveOverrides(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires Vulkan SDK")
	}
	const root = "editor/editor_embedded_content/editor_content/renderer/src"
	paths, err := filepath.Glob("../../../" + root + "/*.glsl")
	if err != nil || len(paths) == 0 {
		t.Fatalf("locating engine headers: %v", err)
	}
	sdk := fstest.MapFS{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sdk[root+"/"+filepath.Base(path)] = &fstest.MapFile{Data: data}
	}
	old := project_file_system.EngineFS
	t.Cleanup(func() { project_file_system.EngineFS = old })
	project_file_system.EngineFS.EngineFileSystemInterface = sdk
	doc := materials.StockPBR()
	opt := materialbuild.Options{ID: "test", PBR: true, Picking: true, CastShadows: true}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := authoring.BuildStudio(ctx, doc, opt); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled build: %v", err)
	}
	data, err := authoring.BuildStudio(t.Context(), doc, opt)
	if err != nil {
		t.Fatal(err)
	}
	if data.Program == nil || data.Program.Picking == nil || data.Program.Shadow == nil {
		t.Fatal("published build dropped requested variants")
	}
	if err := data.ValidateProgram(); err != nil {
		t.Fatal(err)
	}
	instance, err := rendering.NewPropertyDrawInstance(data.Program.Surface.Shader.Compile())
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Destroy()
	initial, _ := previewPlan(doc, opt, 0)
	p := studioPreview{live: &previewSample{key: initial.key, data: instance}}
	defer p.stopBuild()
	doc.Parameters[2].Default[0] = .25
	p.request(doc, opt)
	doc.Parameters[2].Default[0] = .75
	select {
	case result := <-p.pending:
		if result.data.Program != nil {
			t.Fatal("numeric edit invoked shader compiler")
		}
		if err := p.apply(result); err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("preview timed out")
	}
	value, ok := instance.Property("tint")
	if !ok || value != (matrix.Color{.25, 1, 1, 1}) {
		t.Fatalf("failed to snapshot RGB override: %v", value)
	}
	doc.Outputs["color"] = "missing"
	p.request(doc, opt)
	deadline := time.Now().Add(3 * time.Second)
	for p.pending != nil && time.Now().Before(deadline) {
		p.poll()
		time.Sleep(time.Millisecond)
	}
	if p.pending != nil || !strings.Contains(p.status, "Last valid preview") || p.live.data != instance || instance.IsDestroyed() {
		t.Fatalf("failed to retain last valid draw: %s", p.status)
	}
	p.request(materials.StockUnlit(), opt)
	p.stopBuild()
	if p.pending != nil || p.cancel != nil {
		t.Fatal("cancelled job still reachable")
	}
}

func TestStudioPreviewCameraAndBounds(t *testing.T) {
	cache := rendering.NewMeshCache(nil, nil)
	mesh := cache.Mesh("offset", []rendering.Vertex{
		{Position: matrix.Vec3{1, 3, 6}}, {Position: matrix.Vec3{5, 5, 6}},
	}, nil)
	goal := matrix.Vec3{1, 0, 0}
	m := sampleModel(mesh, goal, 1)
	if m.TransformPoint(mesh.Bounds().Center) != goal || m.TransformPoint(matrix.Vec3{5, 5, 6}) != (matrix.Vec3{2, .5, 0}) {
		t.Fatal("off-center mesh was not normalized")
	}
	if m := previewBoard(&cache); m != previewBoard(&cache) || m.Bounds().Center.Y() >= -1 {
		t.Fatal("invalid floor")
	}
	p := studioPreview{camera: cameras.ToTurntable(cameras.NewStandardCamera(2, 1, 2, 1, matrix.Vec3{0, 0, 3}))}
	p.frame()
	mouse := hid.NewMouse()
	mouse.SetDown(hid.MouseButtonLeft)
	p.control(&mouse, true, .01)
	mouse.EndUpdate()
	mouse.MoveTo(0, 0, 100, 100)
	mouse.MoveTo(50, 50, 100, 100)
	mouse.SetScroll(0, 1)
	p.control(&mouse, true, .01)
	if p.camera.Yaw() == 0 || p.camera.Zoom() >= 3.85 || p.camera.LookAt() != matrix.Vec3Zero() {
		t.Fatal("turntable drag or zoom failed")
	}
	p.frame()
	p.control(&mouse, false, .01)
	if p.camera.Yaw() != 0 || p.camera.Zoom() != 3.85 {
		t.Fatal("outside viewport changed camera")
	}
	p.orbit = true
	p.control(&mouse, false, .1)
	if p.camera.Yaw() == 0 {
		t.Fatal("orbit failed")
	}
	pivot := matrix.Vec3{1, 2, 0}
	p.camera.SetLookAt(pivot)
	p.control(&mouse, false, .1)
	if p.camera.LookAt() != pivot {
		t.Fatal("orbit discarded the pan offset")
	}
	p.lighting(1, 2)
	a, _ := authoring.StudioEnvironment(rigs[p.rig], p.exposure, 0)
	b, _ := authoring.StudioEnvironment(rigs[p.rig], p.exposure, 1)
	if a.SunDirection == b.SunDirection || a.Exposure != 2 || a.SunRadiance != b.SunRadiance || matrix.Abs(a.SunDirection.Length()-1) > .0001 {
		t.Fatal("unstable lighting")
	}
}
