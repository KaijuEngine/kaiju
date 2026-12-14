//go:build debug && editor

package integration_testing

import (
	"os"
	"time"

	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["lighting-workspace"] = func(host *engine.Host) {
		ed, err := newRenderGraphWorkspaceTestEditor(host)
		if err != nil {
			panic(err)
		}
		w := new(lighting_workspace.Workspace)
		if err = w.Initialize(ed); err != nil {
			panic(err)
		}
		w.Open()
		for _, s := range []stages.EntityDescription{
			{Mesh: "texturable_cube", Material: "pbr_opaque.material", Scale: matrix.Vec3One()},
			{Mesh: "plane", Material: "pbr_opaque.material", Position: matrix.Vec3{0, -.5, 0}, Scale: matrix.Vec3{6, 6, 6}},
		} {
			e := host.NewEntity()
			e.Transform.SetPosition(s.Position)
			e.Transform.SetScale(s.Scale)
			if _, err := stages.SetupEntityFromDescription(e, host, &s); err != nil {
				panic(err)
			}
		}
		sun := host.NewEntity()
		sun.Transform.SetRotation(matrix.Vec3{30, 15, 40})
		lights.LightEntityData{Intensity: 5, CastsShadows: true}.Init(sun, host)
		ed.stageView.Camera().FrameBounds(geometry.AABB{Extent: matrix.Vec3{2, 2, 2}})
		host.Updater.AddUpdate(w.Update)
		host.RunAfterFrames(12, func() {
			click := func(id string) {
				el, ok := w.Doc.GetElementById(id)
				if !ok {
					panic(id)
				}
				el.UI.ExecuteEvent(ui.EventTypeClick)
			}
			click("ultra")
			click("performance")
			click("undo")
			click("save")
			cfg, err := lighting.ReadProject(ed.ProjectFileSystem())
			if err != nil {
				panic(err)
			}
			if cfg.Default.Distance != 1024 {
				panic("lighting workspace did not persist undo")
			}
			click("redo")
			click("save")
			cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
			if err != nil || cfg.Default.Distance != 128 || cfg.Default.MemoryMiB != 64 {
				panic("lighting workspace did not persist redo")
			}
			click("shadowTab")
			click("skyTab")
			strength, _ := w.Doc.GetElementById("skyStrength")
			strength.UI.ToInput().SetTextWithoutEvent("0.42")
			strength.UI.ExecuteEvent(ui.EventTypeChange)
			click("undo")
			click("redo")
			click("save")
			cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
			if err != nil || cfg.Default.Skylight.Strength != .42 {
				panic("skylight undo/redo failed")
			}
			host.RunAfterTime(650*time.Millisecond, func() {
				if t := host.Window.GpuInstance.PrimaryDevice().GPUTiming(); t.Supported && (t.Sequence == 0 || t.Duration == 0) {
					panic("missing completed editor timing")
				}
				if err := os.MkdirAll(".cache/lighting", 0755); err != nil {
					panic(err)
				}
				takeScreenshotToFile(host, ".cache/lighting/workspace.png")
				w.Close()
				w.Shutdown()
				ed.cleanup()
				os.Exit(0)
			})
		})
	}
}
