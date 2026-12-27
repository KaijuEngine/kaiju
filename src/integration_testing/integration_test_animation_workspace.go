//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace/animation_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["animation-workspace"] = testAnimationWorkspace }

// Key a Stage primitive in Animation, drag in Tracks, edit its curve,
// round-trip the asset and verify the authored Stage stayed untouched.
func testAnimationWorkspace(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	must(os.MkdirAll(capturePath("animation"), 0755))
	ed.settings.ShowGrid = true
	ed.settings.Gizmo = editor_settings.DefaultGizmoSettings()
	fs := ed.ProjectFileSystem()
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	must(ed.contentPreview.Initialize(ed))
	ed.Project().LoadBuiltInBindings()
	stage := new(stage_workspace.StageWorkspace)
	must(stage.Initialize(ed))
	stage.Open()
	w := new(animation_workspace.Workspace)
	must(w.Initialize(ed))
	host.SetFrameRateLimit(60)
	host.Updater.AddUpdate(stage.Update)
	host.Updater.AddUpdate(w.Update)
	m := ed.StageView().Manager()
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			must(fmt.Errorf("missing animation UI %q", id))
		}
		return e
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	submit := func(id, text string) {
		e := el(id).UI
		e.ToInput().SetTextWithoutEvent(text)
		e.ExecuteEvent(ui.EventTypeSubmit)
	}
	capture := func(name string) int {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, capturePath("animation/"+name+".png")))
		// Measure the orange selection outline, independently of the gizmo.
		// Reading inspector values alone misses stale renderer transforms.
		left, top, width, height := ed.StageView().ViewportRect()
		count, sum := 0, 0
		for y := int(top); y < int(top+height); y++ {
			for x := int(left); x < int(left+width); x++ {
				p := img.RGBAAt(x, y)
				if p.R > 185 && p.G > 44 && p.G < 130 && p.B < 60 {
					count++
					sum += y
				}
			}
		}
		if count < 50 {
			must(fmt.Errorf("%s missing selected cube (%d outline pixels)", name, count))
		}
		return sum / count
	}
	mouseAt := func(fraction float32, lane float32) {
		view := el("tlCanvas").UI
		center := moveToPaintedCenter(host, view)
		size := view.Layout().PixelSize()
		w, h := float32(size.X()), float32(size.Y())
		row := float32(int(host.Window.ScalePixels(23)))
		left := min(float32(int(w)/3), 10*row)
		x := float32(center.X) - w/2 + left + fraction*(w-row/2-left)
		if fraction < 0 {
			x = float32(center.X) - w/2 + row
		}
		y := float32(center.Y) - h/2 + (1.5+lane)*row
		host.Window.Mouse.SetPosition(x, y, float32(host.Window.Width()), float32(host.Window.Height()))
	}
	host.RunAfterFrames(6, func() {
		cube, ok := stage.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
		if !ok {
			must(fmt.Errorf("missing primitive"))
		}
		cube.SetName("Lift")
		cube.Transform.SetPosition(matrix.Vec3Zero())
		m.ClearSelection()
		m.SelectEntity(cube)
		cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
		cam.SetYawPitchZoom(30, -18, 4.5)
		cam.SetLookAt(matrix.NewVec3(0, .5, 0))
		stage.Close()
		w.Open()
	})
	host.RunAfterFrames(16, func() {
		submit("clipName", "Lift")
		submit("frame", "30")
		submit("positiony", "1")
		submit("frame", "60")
		submit("positiony", "0")
	})
	var restY, apexY int
	host.RunAfterFrames(23, func() {
		restY = capture("tracks")
		mouseAt(.5, 0)
		host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(25, func() { mouseAt(.6, 0) })
	host.RunAfterFrames(27, func() { mouseAt(.6, 0); host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(31, func() {
		if v := el("tlTime").UI.ToInput().Text(); v != "0.6" {
			must(fmt.Errorf("dragged key time %q, status %s", v, el("animationStatus").InnerLabel().Text()))
		}
		submit("tlIn", "2")
		click("tlCurves")
		click("motionTab")
		click("motionPath")
		submit("pointX", "0.75")
		click("motionGhost")
	})
	host.RunAfterFrames(38, func() {
		apexY = capture("curves")
		click("motionGhost")
		click("motionPath")
		click("poseTab")
		click("tlAddMarker")
	})
	var id string
	host.RunAfterFrames(45, func() {
		submit("tlValue", "Apex")
		click("saveClip")
		list := ed.Cache().ListByType("Animation")
		if w.Dirty() || len(list) != 1 {
			must(fmt.Errorf("save failed: %s", el("animationStatus").InnerLabel().Text()))
		}
		id = list[0].Id()
		data, err := fs.ReadFile(list[0].ContentPath())
		must(err)
		p, err := animation.Decode(data)
		must(err)
		c := p.Clip()
		if c.Name != "Lift" || len(c.Tracks) != 1 || len(c.Tracks[0].Keys) != 3 || c.Tracks[0].Keys[1].In != 2 || p.Sample(0, .6) != 1 || len(c.Markers) != 1 || c.Markers[0].Name != "Apex" || c.Markers[0].Time != .6 {
			must(fmt.Errorf("unexpected saved clip %+v", c))
		}
		w.OpenAsset(id)
	})
	host.RunAfterFrames(52, func() {
		submit("frame", "36")
		click("tlPoses")
	})
	host.RunAfterFrames(60, func() {
		reopenedY := capture("poses")
		if restY-apexY < 20 || restY-reopenedY < 20 {
			must(fmt.Errorf("selection did not lift in preview: rest=%d apex=%d reopened=%d", restY, apexY, reopenedY))
		}
		if v := el("positiony").UI.ToInput().Text(); v != "1" || m.Snapshot().Entities[0].Position != matrix.Vec3Zero() {
			must(fmt.Errorf("preview value %q or changed Stage", v))
		}
		click("assignClip")
		if len(m.Snapshot().Entities[0].DataBinding) < 1 {
			must(fmt.Errorf("assignment failed: %s", el("animationStatus").InnerLabel().Text()))
		}
		// Add a second axis, collapse the group then drag both keys together.
		submit("positionx", "0.5")
		click("tlTracks")
	})
	host.RunAfterFrames(67, func() {
		capture("axes")
		mouseAt(-1, 1)
		host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(69, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(73, func() {
		mouseAt(.6, 1)
		host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(75, func() { mouseAt(.7, 1) })
	host.RunAfterFrames(77, func() { mouseAt(.7, 1); host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(82, func() {
		if el("frame").UI.ToInput().Text() != "42" || el("positionx").UI.ToInput().Text() != "0.5" || el("positiony").UI.ToInput().Text() != "1" {
			must(fmt.Errorf("group drag did not preserve both axes at frame 42"))
		}
		w.Undo()
		w.Undo()
		if w.Dirty() {
			must(fmt.Errorf("group undo didn't restore saved clip"))
		}
		submit("frame", "0")
		cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
		cam.SetYawPitchZoom(0, 0, 4)
		cam.SetLookAt(matrix.Vec3Zero())
	})
	// Drag the move gizmo along X and check that it authored an undoable
	// clip edit without moving the underlying Stage entity.
	move := func(dx, dy float32) {
		win := host.Window
		left, top, width, height := ed.StageView().ViewportRect()
		win.Mouse.SetPosition(left+width*.5+dx, top+height*.5+dy, float32(win.Width()), float32(win.Height()))
	}
	host.RunAfterFrames(87, func() { move(56, -7) })
	host.RunAfterFrames(90, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(93, func() { move(115, -22) })
	host.RunAfterFrames(96, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(101, func() {
		if !w.Dirty() || el("positionx").UI.ToInput().Text() == "0" || el("positiony").UI.ToInput().Text() != "0" || m.Snapshot().Entities[0].Position != matrix.Vec3Zero() {
			must(fmt.Errorf("gizmo failed to key only local X, got %q, %q, status %q", el("positionx").UI.ToInput().Text(), el("positiony").UI.ToInput().Text(), el("animationStatus").InnerLabel().Text()))
		}
		w.Undo()
		if w.Dirty() {
			must(fmt.Errorf("gizmo drag did not undo in one edit"))
		}
		click("reviewTab")
		click("checkNew")
	})
	host.RunAfterFrames(106, func() {
		el("checkName").UI.ToInput().SetTextWithoutEvent("Rest pose")
		el("checkProperty").UI.ToInput().SetTextWithoutEvent("position")
		el("checkAxis").UI.ToInput().SetTextWithoutEvent("y")
		click("checkSave")
	})
	host.RunAfterFrames(111, func() { click("checkAnalyze") })
	host.RunAfterFrames(116, func() {
		if text := el("reviewBody").InnerLabel().Text(); !strings.Contains(text, "PASS  Rest pose") {
			must(fmt.Errorf("motion review failed: %s", text))
		}
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, capturePath("animation/review.png")))
		click("checkRemove")
		if w.Dirty() {
			must(fmt.Errorf("motion check removal did not restore clip"))
		}
		click("motionTab")
		click("motionPath")
		click("motionGhost")
	})
	// Grab the apex onion skin by its tracked point from the rest pose.
	// Project the offset from the actual camera to support window scaling.
	var grabX, grabY float32
	host.RunAfterFrames(122, func() {
		_, _, width, height := ed.StageView().ViewportRect()
		cam := ed.StageView().Camera().Camera()
		proj := cam.Projection()
		screen, ok := matrix.Mat4ToScreenSpace(matrix.Vec3{.75, 1, 0}, cam.View(), proj, matrix.NewVec4(0, 0, width, height))
		if !ok {
			must(fmt.Errorf("apex is behind camera"))
		}
		if proj[matrix.Mat4x1y1] > 0 {
			screen[1] = matrix.Float(height) - screen[1]
		}
		grabX, grabY = float32(screen[0])-width*.5, float32(screen[1])-height*.5
		move(grabX, grabY)
	})
	host.RunAfterFrames(125, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(128, func() { move(grabX+90, grabY) })
	host.RunAfterFrames(131, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(137, func() {
		capture("path-drag")
		if !w.Dirty() || el("frame").UI.ToInput().Text() != "36" || el("positionx").UI.ToInput().Text() == "0" || el("positiony").UI.ToInput().Text() != "1" || m.Snapshot().Entities[0].Position != matrix.Vec3Zero() {
			must(fmt.Errorf("path drag changed the wrong pose: frame %s, x %s, y %s, status %q", el("frame").UI.ToInput().Text(), el("positionx").UI.ToInput().Text(), el("positiony").UI.ToInput().Text(), el("animationStatus").InnerLabel().Text()))
		}
		w.Undo()
		if w.Dirty() {
			must(fmt.Errorf("path drag did not undo in one edit"))
		}
		w.Close()
		ed.cleanup()
		os.Exit(0)
	})
}
