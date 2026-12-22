//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["motion-stage"] = integrationTestMotionStage }

// Exercise the same composition in the inspector, screen and world.
const motionStatusSource = `{
		"version":1, "width":640, "height":320, "duration":1, "fps":60,
		"parameters":{
			"y":160, "accent":{"type":"color","default":"#00FFC0"},
			"label":{"type":"text","default":"READY"}
		},
		"shapes":[
			{"id":"panel","type":"group","x":320,"y":{"param":"y"},"children":[
				{"id":"body","type":"rect","x":-224,"y":-30,"width":448,"height":60,
					"radius":10,"fill":{"linear":["#17283F","#102334"]}},
				{"id":"label","type":"text","x":-200,"align":"left","size":18,
					"text":{"param":"label"},"fill":"#EFF6FF","bold":true},
				{"id":"lamp","type":"circle","radius":12,"fill":{"param":"accent"}},
				{"id":"track","type":"line","x":36,"x2":200,"y2":0,"stroke":"#435876","strokeWidth":5},
				{"id":"bar","type":"line","x":36,"x2":200,"y2":0,"stroke":{"param":"accent"},"strokeWidth":5}
			]}
		],
		"tracks":[{"id":"charge","target":"bar","property":"trimEnd","from":0,"to":1,"duration":1}]
	}`

// Save one asset and two Stage components, then exercise the actual game
// loader. Only the output mode and instance overrides distinguish the draws.
func integrationTestMotionStage(h *engine.Host) {
	ed, err := newWorkspaceTestEditor(h)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	fs := ed.ProjectFileSystem()
	asset, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/Status.kmotion", []byte(motionStatusSource))
	must(err)
	binding := func(output, params string) []stages.EntityDataBinding {
		return []stages.EntityDataBinding{{RegistraionKey: component.BindingKey(), Fields: map[string]any{
			"Id": asset.Id(), "Output": output, "Parameters": params, "Width": 640, "Height": 320,
			"Autoplay": false, "StartTime": .25,
		}}}
	}
	authored := stages.Stage{Entities: []stages.EntityDescription{
		{Id: "hud", Name: "HUD", Scale: matrix.Vec3One(),
			DataBinding: binding("screen", `{"y":40,"accent":"#00FFFF","label":"UPLINK"}`)},
		{Id: "display", Name: "Display", Scale: matrix.Vec3{2.4, 1.2, .12},
			Mesh: string(rendering.PrimitiveMeshTexturableCube), Material: assets.MaterialDefinitionUnlit,
			ShaderData:  []stages.EntityDescriptionShaderDataField{{Name: "UVs", Value: matrix.Vec4{0, 0, 1, 1}}},
			DataBinding: binding("texture", `{"accent":"#FF3020","label":"OFFLINE"}`)},
	}}
	raw, err := json.Marshal(authored.ToMinimized())
	must(err)
	item, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/Test.stage", raw)
	must(err)
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	raw, err = db.Read(item.Id())
	must(err)
	stage, err := stages.Deserialize(raw)
	must(err)
	nv, nt := len(h.RenderViews.Views()), len(h.RenderTargets.Targets())
	loaded := stage.Load(h)
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	h.PrimaryCamera().SetFOV(40)
	h.SetSwapChainClearColor(matrix.Color{.02, .04, .08, 1})
	var check func(int)
	check = func(step int) {
		img, err := captureScreenshotImage(h)
		must(err)
		if dir := os.Getenv("KAIJU_MOTION_OUTPUT"); dir != "" {
			must(writeScreenshotImage(img, filepath.Join(dir, fmt.Sprintf("motion-stage-%d.png", step))))
		}
		w, height := img.Bounds().Dx(), img.Bounds().Dy()
		scale := min(float64(w)/640, float64(height)/320)
		top := img.RGBAAt(w/2, height/2-int(scale*120))
		mid := img.RGBAAt(w/2, height/2)
		fmt.Printf("motion-stage %d: HUD %v, display %v\n", step, top, mid)
		if step == 2 {
			if top.G > 80 || mid.G > 80 || len(h.RenderViews.Views()) != nv || len(h.RenderTargets.Targets()) != nt {
				must(fmt.Errorf("motion-stage: stale graphics or view after entity destruction"))
			}
			ed.cleanup()
			os.Exit(0)
		}
		hud := component.PlaybackFor(loaded.EntitiesById["hud"])
		panel := component.PlaybackFor(loaded.EntitiesById["display"])
		if hud == nil || panel == nil || panel == hud {
			must(fmt.Errorf("motion-stage: missing independent players"))
		}
		must(hud.Err())
		must(panel.Err())
		if hud.Time() != .25 || top.R > 50 || top.G < 200 || top.B < 200 {
			must(fmt.Errorf("motion-stage: HUD changed with display"))
		}
		if step == 0 {
			if panel.Time() != .25 || mid.R < 180 || mid.G > 100 {
				must(fmt.Errorf("motion-stage: missing authored display"))
			}
			must(panel.Set(map[string]any{"accent": "#20FF70", "label": "CONNECTED"}))
			panel.SeekFrame(60)
		} else {
			if panel.Time() != 1 || mid.G < 180 || mid.R > 100 {
				must(fmt.Errorf("motion-stage: updated display not visible"))
			}
			for _, e := range loaded.Roots {
				h.DestroyEntity(e)
			}
		}
		h.RunAfterFrames(8, func() { check(step + 1) })
	}
	h.RunAfterFrames(12, func() { check(0) })
}
