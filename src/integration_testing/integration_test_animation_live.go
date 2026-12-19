//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["animation-live"] = animationLive }
func animationLive(host *engine.Host) {
	root := automationEditorFixture()
	const fixture = `package main
import "kaijuengine.com/engine"
//kaiju:component drive
type Drive struct{
 Strength float64 "field:\"strength\" animate:\"true\""
}
//kaiju:cue engage
func (*Drive) Engage(ctx engine.Context, active bool){}
`
	if err := os.WriteFile(filepath.Join(root, "src/drive.go"), []byte(fixture), 0600); err != nil {
		panic(err)
	}
	w, h, cleanup, err := editor.IntegrationAnimation(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(6, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			check := func(err error) {
				if err != nil {
					panic(err)
				}
			}
			_, err := h(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			run := func(s string) {
				data, _ := json.Marshal(session.Args{"script": s})
				if _, err := h(ctx, "execute", data); err != nil {
					panic(fmt.Errorf("%s: %w", s, err))
				}
			}
			run(`local s=kaiju.stage.current()
   local p=s:create("entity",{name="Hinge",components={drive={strength=1}}})
   s:create("cube",{name="Panel",parent=p.id})
   kaiju.viewport.frame_all()`)
			run(`local a=kaiju.animation
   local draft=a.new{name="Swing",duration=2,owner="Hinge"}
   a.patch{revision=draft.revision,operations={
    {op="key",channel={target="Panel",property="rotation",axis="y"},key={time=0,value=0}},
    {op="key",track=0,key={time=2,value=90}},
    {op="marker",marker={time=1,name="Half"}}}}
   a.preview{links={Panel=kaiju.stage.current():get("Panel").id},time=1}`)
			run(`local a=kaiju.animation
   assert(a.evaluate{}.values[1].value==45)
   assert(kaiju.stage.current():get("Panel").rotation.y==0)
   local r=a.current().revision
   a.patch{revision=r,operations={{op="key",track=0,key={time=2,value=120}}}}
   a.preview{frame=60}`)
			run(`local a=kaiju.animation
   assert(a.evaluate{}.values[1].value==60)
   a.undo{revision=a.current().revision}`)
			run(`local a=kaiju.animation
   assert(a.evaluate{}.values[1].value==45)`)
			// Publish a copied key, move it via cut/paste from a second VM,
			// then delete it to restore the original curve for the inspector.
			run(`local a=kaiju.animation
   local c=a.copy{tracks={0},from=2,to=2}
   local d=a.paste{revision=c.revision,clipboard=c.clipboard,frame=90}
   a.preview{revision=d.revision}`)
			run(`local a=kaiju.animation
   local d=a.current()
   assert(d.time==1.5 and #d.clip.tracks[1].keys==3)
   local c=a.cut{revision=d.revision,tracks={0},from=d.time,to=d.time}
   d=a.paste{revision=c.revision,clipboard=c.clipboard,time=0.5}
   a.preview{revision=d.revision,adjacent="next",track=0}`)
			run(`local a=kaiju.animation
   local d=a.current()
   assert(d.time==2 and d.clip.tracks[1].keys[2].time==0.5)
   d=a.patch{revision=d.revision,operations={{op="delete",tracks={0},from=0.5,to=0.5}}}
   a.preview{revision=d.revision,time=1}`)
			// Hand the same unsaved revision to the inspector, then read the
			// artist's typed value and event back through a fresh Lua VM.
			ready := make(chan struct{})
			host.RunOnMainThread(func() {
				host.RunAfterFrames(4, func() {
					field, _ := w.Doc.GetElementById("fieldValue")
					field.UI.ToInput().SetTextWithoutEvent("12")
					button, _ := w.Doc.GetElementById("fieldKey")
					button.UI.ExecuteEvent(ui.EventTypeClick)
					args, _ := w.Doc.GetElementById("eventArgs")
					if len(args.Children) != 2 || !args.Children[1].UI.IsActive() {
						panic("missing typed event controls")
					}
					args.Children[1].Children[1].UI.ToInput().SetTextWithoutEvent("true")
					add, _ := w.Doc.GetElementById("addCue")
					add.UI.ExecuteEvent(ui.EventTypeClick)
					close(ready)
				})
			})
			select {
			case <-ready:
			case <-ctx.Done():
				panic(ctx.Err())
			}
			run(`local a=kaiju.animation
   local c=a.current().clip
   assert(c.tracks[2].property=="strength" and a.evaluate{}.values[2].value==12)
   assert(c.cues[1].event=="engage" and c.cues[1].args[1]==true)
   local d=a.patch{revision=a.current().revision,operations={
     {op="cue",index=0,cue={component="drive",event="engage",args={true},
       crossing={target="Panel",property="rotation",axis="y",value=45,direction="rising"}}},
     {op="check",check={name="Engage",kind="cue",component="drive",event="engage",marker="Half",tolerance=0.001}}}}
   assert(a.check().passed)
   a.preview{target="Panel",point={1,0,0},pathVisible=true,ghosts=true}`)
			run(`local a=kaiju.animation
   local d=a.current()
   assert(d.target=="Panel" and d.point[1]==1 and d.pathVisible and d.ghosts)
   local v=a.patch{revision=d.revision,operations={{op="recipe",recipe="overshoot",tracks={0}}}}
   assert(not a.check().passed and a.trace().events[1].time<1)
   a.variation{revision=v.revision,name="Fast"}`)
			run(`local a=kaiju.animation
   assert(a.check().passed)
   assert(a.compare{variation="Fast"}.regressions[1]=="Engage")
   a.share{revision=a.current().revision,name="Fast"}`)
			reviewed := make(chan struct{})
			host.RunOnMainThread(func() {
				host.RunAfterFrames(4, func() {
					tab, _ := w.Doc.GetElementById("reviewTab")
					tab.UI.ExecuteEvent(ui.EventTypeClick)
					host.RunAfterFrames(3, func() {
						pair, _ := w.Doc.GetElementById("pairSheet")
						pair.UI.ToCheckbox().SetCheckedWithoutEvent(true)
						sheet, _ := w.Doc.GetElementById("renderSheet")
						sheet.UI.ExecuteEvent(ui.EventTypeClick)
						var waitForSheet func()
						waitForSheet = func() {
							image, _ := w.Doc.GetElementById("reviewImage")
							if image.HasClass("animHidden") {
								if ctx.Err() != nil {
									panic("animation contact sheet unavailable")
								}
								host.RunAfterFrames(3, waitForSheet)
								return
							}
							host.RunAfterFrames(4, func() {
								img, err := captureScreenshotImage(host)
								check(err)
								check(os.MkdirAll(".cache/animation", 0755))
								check(writeScreenshotImage(img, ".cache/animation/comparison.png"))
								button, _ := w.Doc.GetElementById("acceptVariant")
								button.UI.ExecuteEvent(ui.EventTypeClick)
								close(reviewed)
							})
						}
						host.RunAfterFrames(3, waitForSheet)
					})
				})
			})
			select {
			case <-reviewed:
			case <-ctx.Done():
				panic(ctx.Err())
			}
			run(`local a=kaiju.animation
   assert(not a.check().passed)
   a.undo{revision=a.current().revision}`)
			run(`local a=kaiju.animation
   assert(a.check().passed)
   a.save{path="Content/Swing.kanim"}`)
			run(`local a=kaiju.animation
   local saved=a.current()
   assert(not saved.dirty and saved.id~="")
   a.assign{owner="Hinge",name="Swing",id=saved.id,links={Panel=kaiju.stage.current():get("Panel").id}}
   kaiju.stage.current():save("Main")`)
			doc, err := authoring.Open(root, "Main")
			check(err)
			asset, err := doc.OpenAnimation("Content/Swing.kanim", "")
			check(err)
			if asset.Model.Plan().Sample(0, 1) != 45 || len(asset.Model.Clip().Checks) != 1 || asset.Model.Clip().Cues[0].Crossing == nil {
				panic("wrong saved sample")
			}
			links, err := doc.AnimationLinks("Hinge")
			check(err)
			if links["Panel"] == "" {
				panic("missing saved slot")
			}
			check(doc.Files.Close())
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("animation-live passed"); os.Exit(0) })
		}()
	})
}
