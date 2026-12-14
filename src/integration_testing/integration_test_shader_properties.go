//go:build editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/vulkan_workspace/shader_designer"
	"kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["shader-properties"] = testShaderProperties }

// Exercise the real form, compiler, asset publisher, editor save, game archive
// and Vulkan upload with two instances of one custom material. Requires glslc.
func testShaderProperties(host *engine.Host) {
	check := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	ed, err := newWorkspaceTestEditor(host)
	check(err)
	fs := ed.ProjectFileSystem()
	for _, folder := range []string{pfs.ContentFolder, pfs.StockFolder, pfs.ProjectBuildFolder, pfs.SrcShaderFolder} {
		check(fs.MkdirAll(folder, 0755))
	}
	check(fs.WriteFile(pfs.ProjectConfigFile, []byte("{}"), 0644))
	const vert = pfs.SrcShaderFolder + "/custom.vert"
	const frag = pfs.SrcShaderFolder + "/custom.frag"
	check(fs.WriteFile(vert, []byte(`#version 450
layout(binding=0) uniform Camera { mat4 view; mat4 projection; };
layout(location=0) in vec3 position;
layout(location=8) in mat4 model;
layout(location=12) in vec4 tint;
#ifdef CHANGE_TYPE
layout(location=13) in int intensity;
#else
layout(location=13) in float intensity;
#endif
layout(location=0) out vec4 rgba;
void main() {
#ifdef DISABLE_INTENSITY
    rgba = tint;
#else
    rgba = vec4(tint.rgb * float(intensity), tint.a);
#endif
    gl_Position = projection * view * model * vec4(position, 1.0);
}`), 0644))
	check(fs.WriteFile(frag, []byte(`#version 450
layout(binding=1) uniform sampler2D diffuse;
layout(location=0) in vec4 rgba;
layout(location=0) out vec4 outColor;
layout(location=1) out vec4 outPosition;
layout(location=2) out vec4 outNormal;
void main() {
    outColor = rgba * texture(diffuse,vec2(0.5));
    outPosition = vec4(0.0);
    outNormal = vec4(0.0,0.0,1.0,0.0);
}`), 0644))
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	man := new(ui.Manager)
	man.Init(host)
	designer := new(shader_designer.ShaderDesigner)
	designer.Initialize(host, man, ed)
	designer.ShowShaderWindow("", rendering.ShaderData{Name: "CustomTint", Vertex: vert, Fragment: frag, VertexFlags: "-O"})
	control := func(id string) *ui.UI {
		e, ok := designer.Document().GetElementById(id)
		if !ok {
			panic("missing shader form control " + id)
		}
		return e.UI
	}
	save := func() {
		control("shaderSave").ExecuteEvent(ui.EventTypeClick)
		status, _ := designer.Document().GetElementById("shaderStatus")
		if msg := status.InnerLabel().Text(); msg != "Shader saved" {
			panic(msg)
		}
	}
	host.RunAfterFrames(5, save)
	host.RunAfterFrames(11, func() {
		control("property-loc12-label").ToInput().SetText("Tint")
		control("property-loc12-color").ToCheckbox().SetChecked(true)
		for i := range 4 {
			control(fmt.Sprintf("property-loc12-default-%d", i)).ToInput().SetText("1")
		}
		control("property-loc13-label").ToInput().SetText("Intensity")
		control("property-loc13-default-0").ToInput().SetText("1")
		save()
		list := designer.Document().GetElementsByClass("topFields")[0]
		bounds := image.Rect(0, 0, host.Window.Width(), host.Window.Height())
		_, top, _, _ := elementBoundsPixels(host, bounds, control("property-loc12-label"))
		list.UIPanel.SetScrollY(max(0, top-165))
	})
	host.RunAfterFrames(19, func() {
		img, err := captureScreenshotImage(host)
		check(err)
		status, _ := designer.Document().GetElementById("shaderStatus")
		if status.InnerLabel().Text() != "Shader saved" {
			panic("delayed property event marked a saved shader dirty")
		}
		list := designer.Document().GetElementsByClass("topFields")[0]
		view := elementBoundsRectangle(host, img.Bounds(), list.UI)
		for _, id := range []string{"property-loc12-label", "property-loc12-default-3", "property-loc12-color", "property-loc13-default-0"} {
			box := elementBoundsRectangle(host, img.Bounds(), control(id))
			if box.Empty() || !box.In(view) {
				panic(fmt.Sprintf("%s at %v clipped by %v", id, box, view))
			}
		}
		shaders := ed.Cache().ListByType("Shader")
		if len(shaders) != 1 {
			panic("shader identity changed after saving")
		}
		shaderID := shaders[0].Id()
		designer.Destroy()
		raw, err := json.Marshal(rendering.MaterialData{Shader: shaderID, RenderPass: "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline",
			Textures: []rendering.MaterialTextureData{{Texture: assets.TextureSquare, Filter: "Linear"}}})
		check(err)
		mat, err := content_database.SaveDocument("CustomMaterial", "", raw, content_database.Material{}, fs, ed.Cache())
		check(err)
		doc, err := authoring.Open(fs.Name(), "")
		check(err)
		for i, tint := range []any{[]any{1, 0, 0, 1}, []any{0, 0, 1, 1}} {
			_, err = doc.Call("stage.create", map[string]any{"kind": "cube", "material": mat.Id(), "position": matrix.Vec3{matrix.Float(2*i - 1), 0, 0},
				"shader": map[string]any{"loc12": tint}})
			check(err)
		}
		check(doc.Save())
		doc.Close()
		doc, err = authoring.Open(fs.Name(), "")
		check(err)
		defer doc.Close()
		db.SetProjectContentIndex(doc.Cache.List())
		ed.project.FileSystem().Root = fs.Root
		*ed.project.CacheDatabase() = content_database.New()
		for _, cc := range doc.Cache.List() {
			ed.project.CacheDatabase().IndexCachedContent(cc)
		}
		ed.project.Settings.EntryPointStage = doc.Stage.Id
		check(fs.RefreshStock())
		check(ed.project.Package(db))
		archive, err := assets.NewArchiveDatabase(fs.FullPath(filepath.Join(pfs.ProjectBuildFolder, "game.dat")), nil)
		check(err)
		defer archive.Close()
		get := func(id string) []byte {
			data, err := archive.Read(id)
			check(err)
			return data
		}
		var sh rendering.ShaderData
		check(json.Unmarshal(get(shaderID), &sh))
		if len(sh.Properties) != 2 || sh.Properties[0].Label != "Tint" || !sh.Properties[0].Color || sh.Properties[1].Label != "Intensity" ||
			len(get(sh.VertexSpv)) == 0 || len(get(sh.FragmentSpv)) == 0 {
			panic("missing archived custom shader properties or binaries")
		}
		stage, err := stages.ArchiveDeserializer(get(doc.Stage.Id))
		check(err)
		host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
		loaded := stage.Load(host)
		if len(loaded.Entities) != 2 {
			panic("missing stage entities")
		}
		left := loaded.Entities[0].ShaderData().(*rendering.PropertyDrawInstance)
		right := loaded.Entities[1].ShaderData().(*rendering.PropertyDrawInstance)
		checkPixels := func(dim bool) {
			img, err := captureScreenshotImage(host)
			check(err)
			w, y := img.Bounds().Dx(), img.Bounds().Dy()/2
			var red, blue int
			for x := 0; x < w; x++ {
				p := img.RGBAAt(x, y)
				if x < w/2 && p.R > 30 && p.B < p.R/2 && p.G < p.R/2 {
					red++
				}
				if x > w/2 && p.B > 30 && p.R < p.B/2 && p.G < p.B/2 {
					blue++
				}
			}
			if blue < w/50 || (!dim && red < w/50) || (dim && red > 0) {
				panic(fmt.Sprintf("property draw failed, dim=%t red=%d blue=%d width=%d", dim, red, blue, w))
			}
		}
		reload := func(flags string, active bool, done func()) {
			before := left.PropertyRevision()
			sh.VertexFlags = flags
			designer.ShowShaderWindow(shaderID, sh)
			save()
			designer.Destroy()
			host.RunAfterFrames(12, func() {
				if left.PropertyRevision() <= before || left.Properties()[1].Active != active {
					panic("live property schema did not follow the recompiled shader")
				}
				if v, _ := left.Property("loc13"); v != float32(0) {
					panic("lost the edited scalar on reload")
				}
				checkPixels(active)
				done()
			})
		}
		rejectTypeChange := func() {
			before := left.PropertyRevision()
			sh.VertexFlags = "-O -DCHANGE_TYPE"
			designer.ShowShaderWindow(shaderID, sh)
			control("shaderSave").ExecuteEvent(ui.EventTypeClick)
			status, _ := designer.Document().GetElementById("shaderStatus")
			if msg := status.InnerLabel().Text(); !strings.HasPrefix(msg, "Save failed.") || !strings.Contains(msg, "13") {
				panic("expected a location-specific type error, got " + msg)
			}
			designer.Destroy()
			host.RunAfterFrames(10, func() {
				if left.PropertyRevision() != before {
					panic("incompatible edit replaced the live shader")
				}
				checkPixels(true)
				ed.cleanup()
				fmt.Println("Shader properties passed with Shader Designer, archived stage, independent edits and live reload")
				os.Exit(0)
			})
		}
		host.RunAfterFrames(18, func() {
			checkPixels(false)
			check(left.SetProperty("loc13", 0))
			if val, _ := right.Property("loc13"); val != float32(1) {
				panic("edited the other instance")
			}
			host.RunAfterFrames(10, func() {
				checkPixels(true)
				// Optimizing away the scalar brings the red cube back. Restoring
				// the input must immediately apply the previously saved zero.
				reload("-O -DDISABLE_INTENSITY", false, func() {
					reload("-O", true, rejectTypeChange)
				})
			})
		})
	})
}
