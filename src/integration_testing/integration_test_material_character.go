//go:build editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"time"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func init() { tests["material-character"] = testMaterialCharacter }

// Exercise Stage synchronization and independent playback through the actual
// Studio inspector. The disposable mesh has one joint moving along X.
func testMaterialCharacter(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	fail := func(s string) { ed.cleanup(); panic("material-character: " + s) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	const id, path = "walking", "Content/Walking.glb"
	v, idx := rendering.MeshQuadData()
	for i := range v {
		v[i].JointWeights = matrix.Vec4{1, 0, 0, 0}
	}
	mesh := km.KaijuMesh{Name: "Walking", Verts: v, Indexes: idx,
		Joints: []km.KaijuMeshJoint{{Id: 1, Parent: -1, Scale: matrix.Vec3One(), Skin: matrix.Mat4Identity()}},
		Animations: []km.KaijuMeshAnimation{{Name: "Walk", Frames: []km.AnimKeyFrame{
			{Time: 1, Bones: []km.AnimBone{{NodeIndex: 1, PathType: km.AnimPathTranslation}}},
			{Bones: []km.AnimBone{{NodeIndex: 1, PathType: km.AnimPathTranslation, Data: [4]matrix.Float{.5, 0, 0}}}},
		}}},
	}
	raw, err := mesh.Serialize()
	must(err)
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	must(fs.WriteFile(path, raw, 0644))
	ed.Cache().IndexCachedContent(db.CachedContent{Path: path, Config: db.ContentConfig{ID: id, Name: "Walking", Type: "Mesh"}})
	assets := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	assets.Pfs = fs
	assets.SetProjectContentIndex(ed.Cache().List())
	src, err := km.ReadMesh(id, host)
	must(err)
	manager := ed.StageView().Manager()
	entity := manager.AddEntity("Character", matrix.Vec3{5, 0, 0})
	entity.StageData.Description.Mesh = id
	entity.StageData.Mesh = host.MeshCache().Mesh(id, src.Verts, src.Indexes)
	entity.StageData.ShaderData = shader_data_registry.Create("pbr_skinned")
	skin := entity.StageData.ShaderData.SkinningHeader()
	skin.CreateBones([]int32{src.Joints[0].Id})
	bone := skin.BoneByIndex(0)
	bone.Transform.Initialize(host.WorkGroup())
	bone.Transform.SetParent(&entity.Transform)
	bone.Transform.SetLocalPosition(matrix.Vec3{-.25, 0, 0})
	bone.Skin = src.Joints[0].Skin
	manager.SelectEntity(entity)
	w := new(studio.Workspace)
	must(w.Initialize(ed))
	w.Open()
	s, err := ms.FromPreset("pbr")
	must(err)
	el := func(name string) *document.Element {
		row, ok := w.Doc.GetElementById(name)
		if !ok {
			fail("missing " + name)
		}
		return row
	}
	choose := func(label, option string) {
		for _, row := range el("properties").Children {
			if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeSelect) && row.Children[0].InnerLabel().Text() == label {
				row.Children[1].UI.ToSelect().PickOptionByLabel(option)
				return
			}
		}
		fail("missing " + label + " selector")
	}
	snapshot := func() *authoring.StudioPalette {
		f, err := w.DiagnosticSnapshot()
		must(err)
		if f.Palette == nil || len(f.Palette.Joints) != 1 || f.Mesh != id || !f.Board || !f.Lighting.Enabled {
			fail(fmt.Sprintf("incorrect character snapshot: %+v", f))
		}
		return f.Palette
	}
	on := true
	var before *authoring.StudioPalette
	var still *image.RGBA
	start := time.Now()
	step := 0
	var tick func()
	tick = func() {
		w.Update(1.0 / 60)
		_, readyErr := w.DiagnosticSnapshot()
		if time.Since(start) > 45*time.Second {
			fail(fmt.Sprintf("timeout at step %d: %v / %s", step, readyErr, el("message").InnerLabel().Text()))
		}
		if readyErr != nil {
			host.RunAfterFrames(1, tick)
			return
		}
		step++
		switch step {
		case 8:
			must(w.Publish(s, "", "", "", studio.PreviewOptions{Mesh: "selected", Pose: &authoring.StudioPose{Stage: true}, Ground: &on, Shadows: &on}))
		case 15:
			before = snapshot()
			if !before.Pose.Stage || matrix.Abs(before.Joints[0][12]+.25) > .0001 {
				fail("Stage transform was not removed from pose")
			}
			still, err = captureScreenshotImage(host)
			must(err)
			bone.Transform.SetLocalPosition(matrix.Vec3{.25, 0, 0})
		case 19:
			p := snapshot()
			if matrix.Abs(p.Joints[0][12]-.25) > .0001 || p == before || before.Joints[0][12] != -.25 {
				fail("Stage changes must create a detached pose")
			}
			// A changing diagnostic snapshot alone would not catch a skinned
			// instance that stopped uploading the sampled joint matrices.
			moved, err := captureScreenshotImage(host)
			must(err)
			width, height := moved.Bounds().Dx(), moved.Bounds().Dy()
			changed := 0
			for y := height / 4; y < 3*height/4; y++ {
				for x := width / 3; x < 2*width/3; x++ {
					a, b := still.RGBAAt(x, y), moved.RGBAAt(x, y)
					if matrix.Abs(int(a.R)-int(b.R))+matrix.Abs(int(a.G)-int(b.G))+matrix.Abs(int(a.B)-int(b.B)) > 40 {
						changed++
					}
				}
			}
			if changed < 200 {
				fail(fmt.Sprintf("Stage bone motion changed only %d viewport pixels", changed))
			}
			el("explore").UI.ExecuteEvent(ui.EventTypeClick)
		case 22:
			choose("Explore", "Audition")
		case 27:
			choose("Source", "Clip · Walk")
		case 34:
			before = snapshot()
			if before.Pose.Clip != "Walk" || before.Pose.Time <= 0 || before.Pose.Stage {
				fail(fmt.Sprintf("clip is not playing: %+v", before.Pose))
			}
			for _, row := range el("properties").Children {
				if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeCheckbox) && row.Children[0].InnerLabel().Text() == "Root motion" {
					row.Children[1].UI.ToCheckbox().SetChecked(true)
					break
				}
			}
		case 40:
			p := snapshot()
			if p.Pose.Time <= before.Pose.Time || !p.Pose.RootMotion || matrix.Abs(p.Joints[0][12]-matrix.Float(.5*p.Pose.Time)) > .0001 {
				fail(fmt.Sprintf("root motion and pose time diverged: %+v", p))
			}
			choose("Explore", "Paint")
		case 48:
			before = snapshot()
		case 54:
			if snapshot() != before || bone.Transform.LocalPosition()[0] != .25 {
				fail("painting did not hold the pose or modified Stage")
			}
			choose("Explore", "Audition")
		case 58:
			speed := 2.0
			off := false
			must(w.Publish(s, "", "", "", studio.PreviewOptions{Pose: &authoring.StudioPose{Clip: "Walk", Time: .25}, Speed: &speed, Playing: &off}))
		case 63:
			if snapshot().Pose.Time != .25 {
				fail("automation did not hold the requested clip time")
			}
			must(w.Publish(s, "", "", "", studio.PreviewOptions{Playing: &on}))
		case 69:
			p := snapshot()
			if p.Pose.Time < .38 || p.Pose.Time > .46 {
				fail(fmt.Sprintf("unexpected 2x playback time %.4f", p.Pose.Time))
			}
			must(w.Publish(s, "", "", "", studio.PreviewOptions{Pose: &authoring.StudioPose{}}))
		case 74:
			f, err := w.DiagnosticSnapshot()
			must(err)
			if f.Palette != nil || f.Playing || !f.Lighting.Enabled {
				fail("rest pose retained animation or lost the lighting study")
			}
			fmt.Println("material-character: Stage, playback, root motion, shadow study, paint hold and automation passed")
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		}
		host.RunAfterFrames(1, tick)
	}
	host.RunAfterFrames(1, tick)
}
