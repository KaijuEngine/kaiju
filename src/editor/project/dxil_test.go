//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func TestDesktopDXILRequiresRendererSDK(t *testing.T) {
	engineFixture(t)
	p := testEngineProject(t)
	p.Settings.Renderer = rendering.BackendD3D12
	err := p.compileTo("game.exe", "")
	if err == nil || !strings.Contains(err.Error(), "Update the SDK") {
		t.Fatalf("expected a renderer compatibility error, got %v", err)
	}
}

// Build both game modes against a fresh managed SDK. WARP must draw
// the Studio material from debug assets and game.dat without build tools.
func TestDesktopDXILGame(t *testing.T) {
	if testing.Short() || os.Getenv("KAIJU_TEST_D3D12") != "1" {
		t.Skip("set KAIJU_TEST_D3D12=1 to build and run the packaged game")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	original := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = original })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	t.Setenv("KAIJU_SDK_ROOT", t.TempDir())
	t.Setenv("KAIJU_BUILD_D3D12", "")
	t.Setenv("KAIJU_RENDERER", "")
	p := testEngineProject(t)
	guidAsset(t, p, "Stage", "sample", `{"Id":"sample"}`, "")
	p.Settings.EntryPointStage = "sample"
	p.Settings.Renderer = rendering.BackendD3D12
	must(p.Settings.Save(p.FileSystem()))
	must(p.Settings.load(p.FileSystem()))
	state, err := ms.FromPreset("unlit")
	must(err)
	state.Doc = materials.New("Probe", materials.DomainUnlit)
	state.Doc.Nodes = []materials.Node{materials.Constant("green", materials.Color, 0, 1, 0)}
	state.Doc.Outputs["color"] = "green"
	mat, err := materialbuild.Build(t.Context(), state.Doc, materialbuild.Options{
		ID: "coat", IncludeDir: "../editor_embedded_content/editor_content/renderer/src",
	})
	must(err)
	raw, err := json.Marshal(struct {
		rendering.MaterialData
		Studio ms.State
	}{mat, state})
	must(err)
	guidAsset(t, p, "Material", "coat", string(raw), "")
	guidWrite(t, p, pfs.ProjectCodeGameHost, `package game_host
import (
	"os"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)
type GameHost struct{}
func NewGameHost(*engine.Host) *GameHost { return &GameHost{} }
func (*GameHost) MainLoaded(host *engine.Host, _ stages.LoadResult) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	mat, err := host.MaterialCache().Material("coat")
	if err != nil { panic(err) }
	instance, err := mat.NewInstance()
	if err != nil { panic(err) }
	host.Drawings.AddDrawing(rendering.Drawing{Material:mat, Mesh:rendering.NewMeshQuad(host.MeshCache()), ShaderData:instance})
	host.RunAfterFrames(7, func() {
		host.RunOnRenderThread(func(d *rendering.GPUDevice) {
			if d.Backend() != rendering.BackendD3D12 { panic("wrong renderer") }
			pixels, err := d.ScreenshotRGBA()
			if err != nil { panic(err) }
			size := d.LogicalDevice.SwapChain.Extent
			offset := 4 * ((size.Y()/2)*size.X() + size.X()/2)
			if err := os.WriteFile("sample.rgba", pixels[offset:offset+4], 0644); err != nil { panic(err) }
		})
		host.Close()
	})
}`)
	for _, tags := range [][]string{{"debug"}, nil} {
		result, err := p.BuildDesktopResult(nil, nil, tags...)
		must(err)
		ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
		cmd := exec.CommandContext(ctx, result.Executable)
		cmd.Dir = p.FileSystem().Name()
		// Launch directly. Neither build requires an editor or renderer override.
		cmd.Env = append(cmd.Environ(), "KAIJU_D3D12_WARP=1", "PATH=")
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("launch game %v: %v\n%s", tags, err, out)
		}
		got, err := p.FileSystem().ReadFile("sample.rgba")
		if err != nil || len(got) != 4 || got[0] > 10 || got[1] < 150 || got[2] > 10 {
			t.Fatalf("expected green quad, got %v (%v)\n%s", got, err, out)
		}
		must(p.FileSystem().Remove("sample.rgba"))
	}
}

// Exercise the actual Studio compiler, linked shader IDs, debug paths and
// release archive with no graphics device or graphics compiler at load time.
func TestDesktopDXILProducts(t *testing.T) {
	for _, tool := range []string{"glslc", "dxc", "spirv-cross"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("requires %s", tool)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	state, err := ms.FromPreset("unlit")
	must(err)
	ms.Parameter(&state.Doc, "baseMap").Asset = "albedo"
	mat, err := materialbuild.Build(t.Context(), state.Doc, materialbuild.Options{
		ID: "coat", Picking: true, CastShadows: true, IncludeDir: "../editor_embedded_content/editor_content/renderer/src",
	})
	must(err)
	camera := materials.New("copy", materials.DomainCamera)
	camera.Nodes = []materials.Node{materials.Apply("uv", "screen_uv"), materials.Apply("color", "previous_pass", "uv")}
	camera.Outputs["color"] = "color"
	cam, err := materialbuild.BuildCameraEffect(t.Context(), camera)
	must(err)

	p := guidProject(t)
	t.Chdir(p.FileSystem().Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		must(p.FileSystem().MkdirAll(dir, 0755))
	}
	add := func(kind, name string, value any) {
		t.Helper()
		raw, err := json.Marshal(value)
		must(err)
		guidAsset(t, p, kind, name, string(raw), "")
	}
	add("Material", "coat", struct {
		rendering.MaterialData
		Studio ms.State
	}{mat, state})
	add("Material", "copy", rendering.MaterialData{Camera: cam})
	guidAsset(t, p, "Texture", "albedo", "texture", "")
	p.Settings.EntryPointStage = "sample"
	guidAsset(t, p, "Stage", "sample", `{"Id":"sample"}`, "")
	compile := func(stage, source string) []byte {
		cmd := exec.Command("glslc", "-fshader-stage="+stage, "-o", "-", "-")
		cmd.Stdin = strings.NewReader("#version 450\n" + source)
		data, err := cmd.Output()
		must(err)
		return data
	}
	vs := compile("vertex", "void main() {gl_Position=vec4(0,0,0,1);}")
	ps := compile("fragment", "layout(location=0) out vec4 color; void main() {color=vec4(1);}")
	guidAsset(t, p, "Spv", "customVS", string(vs), "")
	guidAsset(t, p, "Spv", "customPS", string(ps), "")
	add("Shader", "custom", rendering.ShaderData{VertexSpv: "customVS", FragmentSpv: "customPS"})
	guidWrite(t, p, "src/main.go", `package main
var names = []string{"coat", "copy", "custom"}`)
	t.Setenv("KAIJU_RENDERER", "vulkan")
	t.Setenv("KAIJU_BUILD_D3D12", "1")
	must(p.packageDebugBuild(nil))
	debug, err := assets.NewDebugContentDatabase()
	must(err)
	defer debug.Close()
	must(p.Package(debug))
	archive, err := assets.NewArchiveDatabase(p.packagePath(), nil)
	must(err)
	t.Setenv("PATH", "")
	for _, db := range []assets.Database{debug, archive} {
		for _, m := range []*rendering.MaterialModule{&mat.Program.Surface, mat.Program.Shadow, {Vertex: vs, Fragment: ps}} {
			_, err := rendering.ReadDXIL(db, m.Vertex)
			must(err)
			_, err = rendering.ReadDXIL(db, m.Fragment, m.Vertex)
			must(err)
		}
		_, err := rendering.ReadDXIL(db, cam.Code)
		must(err)
		got, err := db.Read("customVS")
		must(err)
		if !bytes.Equal(got, vs) {
			t.Fatal("Vulkan SPIR-V changed")
		}
		if _, err := rendering.ReadDXIL(db, ps, mat.Program.Surface.Vertex); err == nil {
			t.Fatal("accepted a fragment for a different vertex signature")
		}
	}
	pick := mat.Program.Picking
	_, err = rendering.ReadDXIL(debug, pick.Fragment, pick.Vertex)
	must(err)
	if archive.Exists(rendering.DXILAssetKey(pick.Fragment, pick.Vertex)) {
		t.Fatal("release shipped the editor picking variant")
	}
	archive.Close()
	t.Setenv("KAIJU_BUILD_D3D12", "")
	must(p.Package(debug))
	vulkan, err := assets.NewArchiveDatabase(p.packagePath(), nil)
	must(err)
	defer vulkan.Close()
	if vulkan.Exists(rendering.DXILAssetKey(vs, nil)) {
		t.Fatal("Vulkan package unexpectedly contains DXIL")
	}
}
