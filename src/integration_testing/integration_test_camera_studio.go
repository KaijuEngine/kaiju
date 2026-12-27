//go:build debug && editor

package integration_testing

import (
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["camera-studio"] = testCameraStudio }

// Use the same close/open sequence as Editor.setWorkspaceState so sharing
// the stage viewport exercises the transition between the two workspaces.
type cameraStudioEditor struct {
	*workspaceTestEditor
	materials studio.Workspace
	lights    lighting_workspace.Workspace
	active    editor_workspace.Workspace
}

func (ed *cameraStudioEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	switch id {
	case ed.materials.ID():
		return &ed.materials, true
	case ed.lights.ID():
		return &ed.lights, true
	}
	return nil, false
}
func (ed *cameraStudioEditor) SelectWorkspace(id string) error {
	next, ok := ed.Workspace(id)
	if !ok {
		return fmt.Errorf("unexpected workspace %s", id)
	}
	if ed.active != next {
		if ed.active != nil {
			ed.active.Close()
		}
		ed.active = next
		next.Open()
	}
	return nil
}

func testCameraStudio(host *engine.Host) {
	base, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	ed := &cameraStudioEditor{workspaceTestEditor: base}
	fail := func(msg string) { ed.cleanup(); panic("camera-studio: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	dir := capturePath("lighting/camera-studio")
	must(os.MkdirAll(dir, 0755))
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = ed.ProjectFileSystem()
	// Saving the camera stack also invalidates Stage lighting previews.
	must(ed.ContentPreviewer().Initialize(ed))
	ed.Events().OnContentAdded.Add(func([]string) { db.SetProjectContentIndex(ed.Cache().List()) })
	m, l := &ed.materials, &ed.lights
	must(m.Initialize(ed))
	must(l.Initialize(ed))
	must(ed.SelectWorkspace(m.ID()))
	host.SetFrameRateLimit(60)
	host.Updater.AddUpdate(func(dt float64) { ed.active.Update(dt) })
	get := func(id string) *document.Element {
		d := m.Doc
		if ed.active == l {
			d = l.Doc
		}
		e, ok := d.GetElementById(id)
		if !ok {
			fail("missing " + id + " in " + ed.active.ID())
		}
		return e
	}
	click := func(id string) {
		el := get(id)
		if el.UI.IsDisabled() || !el.UI.IsActive() {
			fail("unavailable control " + id)
		}
		el.UI.ExecuteEvent(ui.EventTypeClick)
	}
	capture := func(name string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, filepath.Join(dir, name+".png")))
		fmt.Println("camera-studio", name)
		return img
	}
	// Compare only the rendered pane. Button color and status text also
	// change during Compare and would otherwise hide a skipped dispatch.
	pane := func(name, id string) *image.RGBA {
		img := capture(name)
		rect := elementBoundsRectangle(host, img.Bounds(), get(id).UI).Inset(5)
		if rect.Empty() {
			fail("empty " + id)
		}
		dst := image.NewRGBA(image.Rectangle{Max: rect.Size()})
		draw.Draw(dst, dst.Bounds(), img, rect.Min, draw.Src)
		return dst
	}
	var before *image.RGBA
	palette := func(name string) {
		for _, item := range get("palette").Children {
			if item.InnerLabel().Text() == name {
				item.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		fail("missing palette item " + name)
	}
	feedback := func(v string) {
		for _, row := range get("properties").Children {
			if len(row.Children) == 2 && row.Children[0].UI.IsType(ui.ElementTypeSlider) {
				field := row.Children[1].UI
				field.ToInput().SetTextWithoutEvent(v)
				field.ExecuteEvent(ui.EventTypeSubmit)
				return
			}
		}
		fail("no feedback control")
	}
	var asset string
	var picker *document.Document
	var frame int
	start := time.Now()
	var advance func()
	advance = func() {
		frame++
		if time.Since(start) > 50*time.Second {
			fail(fmt.Sprintf("timeout at %d", frame))
		}
		if ed.active == m {
			status := get("build").InnerLabel().Text()
			if strings.Contains(status, "Last valid") {
				fail(status)
			}
			if status != "Live" {
				frame--
				host.RunAfterFrames(1, advance)
				return
			}
		}
		switch frame {
		case 6:
			capture("library")
			palette("Camera Effect")
		case 13:
			capture("passthrough")
			palette("time")
		case 15:
			info, err := m.AutomationState()
			must(err)
			source := info["state"].(ms.State)
			if len(source.Doc.Nodes) != 3 || source.Doc.Nodes[2].Op != "time" {
				fail("could not add time node")
			}
			click("undo")
			get("catalog").UI.ToSelect().PickOptionWithoutEvent(0)
			get("catalog").UI.ExecuteEvent(ui.EventTypeChange)
		case 17:
			palette("Depth Echo")
		case 24:
			capture("graph")
			click("appearance")
		case 30:
			capture("controls")
			feedback("0.9")
		case 35:
			before = pane("feedback", "preview")
			click("compare")
		case 42:
			off := pane("compare", "preview")
			info, err := m.AutomationState()
			must(err)
			if info["compare"] != true || get("compare").InnerLabel().Text() != "Show effect" || cinematicDelta(before, off) < .005 {
				fail("Compare did not bypass Depth Echo")
			}
			click("compare")
			click("code")
		case 47:
			capture("code")
			click("graph")
			click("save")
		case 52:
			msg := get("message").InnerLabel().Text()
			if strings.HasPrefix(msg, "Building ") {
				frame--
				break
			}
			if !strings.HasPrefix(msg, "Saved ") {
				fail(msg)
			}
			entries := ed.Cache().ListByType("Material")
			if len(entries) != 1 {
				fail("expected one material")
			}
			asset = entries[0].Id()
			raw, err := ed.ProjectFileSystem().ReadFile(entries[0].Path)
			must(err)
			source, err := ms.ReadSource(raw)
			must(err)
			if source.Doc.Domain != materials.DomainCamera || ms.Parameter(&source.Doc, "feedback").Default[0] != .9 {
				fail("lost control")
			}
			click("apply")
			if ed.active != l {
				fail("Add to Camera did not open Lighting")
			}
			if host.LightingProfiles.Default.Post.Passes[0].Asset != asset {
				fail(get("status").InnerLabel().Text())
			}
			entity := host.NewEntity()
			_, err = stages.SetupEntityFromDescription(entity, host, &stages.EntityDescription{Mesh: "texturable_cube", Material: "pbr_opaque.material", Scale: matrix.Vec3One()})
			must(err)
			ed.stageView.Camera().FrameBounds(geometry.AABB{Extent: matrix.Vec3{2, 2, 2}})
		case 65:
			before = pane("lighting", "view")
			if !get("postTab").HasClass("active") {
				fail("missing camera panel")
			}
			get("cameraOn0").UI.ToCheckbox().SetChecked(false)
		case 67:
			if !host.LightingProfiles.Default.Post.Passes[0].Disabled {
				fail("disable pass")
			}
			click("undo")
		case 70:
			capture("pass")
			get("cameraValue0").UI.ToInput().SetTextWithoutEvent("0.64")
			get("cameraValue0").UI.ExecuteEvent(ui.EventTypeChange)
			click("cameraAdd")
		case 75:
			after := pane("stack", "view")
			if cinematicDelta(before, after) < .01 {
				fail("adding lens distortion had no visible effect")
			}

			get("cameraInspector").Children[0].Children[0].UI.ExecuteEvent(ui.EventTypeClick)
			click("undo")
			click("redo")
			click("cameraPick1")
		case 80:
			click("save")
			cfg, err := lighting.ReadProject(ed.ProjectFileSystem())
			must(err)
			passes := cfg.Default.Post.Passes
			if passes.Len() != 2 || passes[0].Effect != "lensDistortion" || passes[1].Asset != asset || passes[1].Values[0] != .64 {
				fail(fmt.Sprintf("saved stack %v", passes))
			}
			get("cameraGraphRow").Children[0].UI.ExecuteEvent(ui.EventTypeClick)
			if ed.active != m {
				fail("Edit graph did not return to Studio")
			}
		case 90:
			capture("reopened")
			info, err := m.AutomationState()
			must(err)
			if info["id"] != asset {
				fail("wrong graph reopened")
			}
			click("appearance")
		case 94:
			feedback("0.45")
			click("save")
		case 99:
			if strings.HasPrefix(get("message").InnerLabel().Text(), "Building ") {
				frame--
				break
			}
			if get("apply").InnerLabel().Text() != "Back to Camera" {
				fail("missing return action")
			}
			click("apply")
		case 110:
			if ed.active != l || !get("postTab").HasClass("active") || !get("cameraPick1").HasClass("active") || host.LightingProfiles.Default.Post.Passes.Len() != 2 {
				fail("lost original pass on return")
			}
			capture("returned")
			entry, err := ed.Cache().Read(asset)
			must(err)
			raw, err := ed.ProjectFileSystem().ReadFile(entry.Path)
			must(err)
			saved, err := ms.ReadSource(raw)
			must(err)
			if ms.Parameter(&saved.Doc, "feedback").Default[0] != .45 {
				fail("reopened edit not saved")
			}
			// Exercise the other entry point. Reuse the graph in an override,
			// then remove that extra use and reload the project from disk.
			get("platform").UI.ToSelect().PickOptionByLabelWithoutEvent("Linux")
			get("platform").UI.ExecuteEvent(ui.EventTypeChange)
			get("cameraCatalog").UI.ToSelect().PickOptionByLabelWithoutEvent("Camera Effect")
			markup.InspectDocument = func(path string, doc *document.Document) {
				if strings.HasSuffix(path, "content_selector_overlay.go.html") {
					picker = doc
				}
			}
			click("cameraAdd")
			markup.InspectDocument = nil
			if picker == nil {
				fail("missing Camera Effect picker")
			}
		case 116:
			capture("picker")
			list, ok := picker.GetElementById("list")
			if !ok {
				fail("missing material list")
			}
			found := false
			for _, item := range list.Children {
				if item.Attribute("data-id") == asset {
					item.UI.ExecuteEvent(ui.EventTypeClick)
					found = true
					break
				}
			}
			if !found {
				fail("saved effect wasn't offered by the Lighting picker")
			}
		case 122:
			passes := host.LightingProfiles.Resolve("", "linux").Post.Passes
			if passes.Len() != 3 || passes[2].Asset != asset || passes[2].ID == passes[1].ID || host.LightingProfiles.Default.Post.Passes.Len() != 2 {
				fail("picker did not add a separate use to the override")
			}
			get("cameraGraphRow").Children[0].UI.ExecuteEvent(ui.EventTypeClick)
		case 131:
			click("apply")
		case 138:
			if ed.active != l || get("platform").UI.ToSelect().Value() != "linux" || !get("cameraPick2").HasClass("active") {
				fail("lost platform scope or selected duplicate pass")
			}
			capture("override")
			get("cameraInspector").Children[0].Children[3].UI.ExecuteEvent(ui.EventTypeClick)
			if host.LightingProfiles.Resolve("", "linux").Post.Passes.Len() != 2 {
				fail("remove failed")
			}
			click("profileTab")
			for _, row := range get("profilePanel").Children {
				for _, button := range row.Children {
					if button.Attribute("onclick") == "reload" {
						button.UI.ExecuteEvent(ui.EventTypeClick)
					}
				}
			}
			click("postTab")
		case 145:
			if len(host.LightingProfiles.Overrides) != 0 || host.LightingProfiles.Default.Post.Passes[1].Asset != asset {
				fail("reload did not restore saved stack")
			}
			fmt.Println("camera-studio workflow complete")
			ed.cleanup()
			os.Exit(0)
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(4, advance)
}
