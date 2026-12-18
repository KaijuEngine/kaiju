//go:build editor && debug

package integration_testing

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
)

// Start and finish with the three rotated flowers on the center row. Keep
// temporary brush edits out of the final Stage used by the Play comparison.
func checkAdvancedTileBrushes(ctx context.Context, handler mcp.Handler, ed *editor.Editor, h *engine.Host, root string, run func(string), step func(func()), gesture func(string, float32, float32, float32, float32), click func(string)) {
	el := ed.StageWorkspace().TilePaintElement
	check := func(ok bool, what string) {
		if !ok {
			panic("advanced tile brush: " + what + " (" + el("tileStatus").InnerLabel().Text() + ")")
		}
	}
	button := func(id string) { step(func() { click("tile" + id) }) }
	choose := func(id string, extend bool) {
		step(func() {
			if extend {
				h.Window.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift)
				defer h.Window.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
			}
			for _, e := range el("tileChoices").Children[1:] {
				if e.Attribute("data-tile") == id {
					e.UI.ExecuteEvent(ui.EventTypeClick)
					return
				}
			}
			panic("missing tile " + id)
		})
	}
	undo := func() { step(func() { ed.History().Undo() }) }
	redo := func() { step(func() { ed.History().Redo() }) }
	count := func(n int) {
		run(fmt.Sprintf(`local n=kaiju.stage.tiles{id="Flowers"}.count
 assert(n==%d,"tile count "..n)
 assert(kaiju.project.validate().valid)`, n))
	}
	button("More")
	gesture("Line", -2, -2, 2, -2)
	count(16)
	undo()
	gesture("Clear", -1, 0, 1, 0)
	count(8)
	undo()
	gesture("Ellipse", -2, -2, 2, 2)
	count(29)
	run(`local k=kaiju.stage
 assert(not k.tile{id="Flowers",x=-2,y=2}.occupied)
 assert(k.tile{id="Flowers",x=0,y=2}.occupied)`)
	undo()
	gesture("Connected", 0, 0, 0, 0)
	choose("grass", false)
	gesture("Replace", 0, 0, 0, 0)
	run(`local k=kaiju.stage
 for x=-1,1 do assert(k.tile{id="Flowers",x=x,y=0}.cell.tile=="grass") end
 assert(k.tile{id="Flowers",x=4,y=2}.cell.tile=="flower")`)
	undo()
	choose("flower", true)
	gesture("Pattern", -2, 1, 2, 1)
	run(`for x=-2,2 do assert(kaiju.stage.tile{id="Flowers",x=x,y=1}.cell.tile==(x%2==0 and "grass" or "flower")) end`)
	undo()
	button("Scatter")
	button("Back")
	button("Settings")
	step(func() {
		el("tileName").UI.ToInput().SetText("Meadow")
		el("tileSeed").UI.ToInput().SetText("117")
		el("tileDensity").UI.ToInput().SetText("43")
		click("tileSave")
	})
	step(func() {
		check(el("tileSaved").UI.ToSelect().Value() == "Meadow", "preset not saved")
		el("tileSeed").UI.ToInput().SetText("99")
		el("tileDensity").UI.ToInput().SetText("100")
	})
	button("CloseSettings")
	choose("path", false)
	button("Settings")
	button("Load")
	step(func() {
		check(el("tileSeed").UI.ToInput().Text() == "117" && el("tileDensity").UI.ToInput().Text() == "43" && el("tileScatter").HasClass("active"), "preset did not restore controls")
	})
	button("More")
	gesture("Scatter", -2, -2, 2, 2)
	run(`local k=kaiju.stage
 local n=k.tiles{id="Flowers"}.count
	assert(n==19,"scatter density "..n)
 local grass=false
 for _,c in ipairs(k.copy_tiles{id="Flowers",from={x=-2,y=-2},to={x=2,y=2}}) do
  assert(c.tile=="grass" or c.tile=="flower")
  if c.tile=="grass" then grass=true end
 end
 assert(grass,"lost preset stamp")`)
	undo()
	button("Back")
	button("Settings")
	button("Forget")
	step(func() { check(el("tileSaved").UI.ToSelect().Value() == "", "preset not removed") })
	button("CloseSettings")
	gesture("Pick", 0, 0, 0, 0)
	button("More")
	// A placed sprite must not consume its source cell.
	gesture("Entity", 0, 2, 0, 2)
	count(11)
	run(`local obj=kaiju.stage.current():get("Flower"):describe()
 assert(obj.fields.Region=="flower" and obj.rotation[3]==-90 and obj.worldPosition[2]==2)
 assert(not kaiju.stage.tile{id="Flowers",x=0,y=2}.occupied)`)
	undo()
	count(11)
	button("Convert")
	run("kaiju.viewport.camera{width=640,height=360}")
	capture := func(name string) []byte {
		result, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":5}`))
		if err != nil {
			panic(err)
		}
		if err = os.WriteFile(filepath.Join(root, name+".png"), result.PNG, 0600); err != nil {
			panic(err)
		}
		return result.PNG
	}
	before := capture("before-convert")
	gesture("Convert", 0, 0, 0, 0)
	verify := func(name string) {
		count(10)
		run(`local obj=kaiju.stage.current():get("Flower"):describe()
   assert(obj.fields.Region=="flower" and obj.fields.SortingLayer==2 and obj.rotation[3]==-90)
   assert(not kaiju.stage.tile{id="Flowers",x=0,y=0}.occupied)`)
		_, rms, _, err := automation.ComparePNGRegion(before, capture(name), image.Rect(300, 160, 340, 200))
		if err != nil || rms > .01 {
			panic(fmt.Sprintf("rotated flower conversion RMS %.5f: %v", rms, err))
		}
	}
	verify("converted")
	undo()
	count(11)
	redo()
	verify("converted-redo")
	undo()
	count(11)
	button("Back")
}
