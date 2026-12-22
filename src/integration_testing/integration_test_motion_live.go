//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["motion-live"] = testMotionLive }

// Use an authenticated client, real editor adapter and native fields in one
// session. An artist edit between two requests must defeat the stale write.
func testMotionLive(host *engine.Host) {
	root := automationEditorFixture()
	check := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	w, handler, cleanup, err := editor.IntegrationMotion(host, root)
	check(err)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	token := rand.Text()
	server, err := session.Listen(ctx, 0, token, handler)
	check(err)
	client := mcp.Client("http://"+server.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		go func() {
			defer cancel()
			_, err := client(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			_, err = client(ctx, "help", json.RawMessage(`{"query":"motion.preview"}`))
			check(err)
			execute := func(code string) error {
				raw, _ := json.Marshal(session.Args{"script": "local m=kaiju.motion; " + code})
				_, err := client(ctx, "execute", raw)
				return err
			}
			run := func(code string) {
				if err := execute(code); err != nil {
					panic(fmt.Errorf("%s: %w", code, err))
				}
			}
			capture := func(opts string) []byte {
				r, err := client(ctx, "capture", json.RawMessage(opts))
				check(err)
				if len(r.PNG) == 0 {
					panic("missing frame")
				}
				return r.PNG
			}
			artist := func(id, value string) {
				done := make(chan struct{})
				host.RunOnMainThread(func() {
					host.RunAfterFrames(6, func() {
						e, ok := w.Doc.GetElementById(id)
						if !ok || !e.UI.IsActive() {
							panic("missing control " + id)
						}
						if value == "" {
							e.UI.ExecuteEvent(ui.EventTypeClick)
						} else {
							e.UI.ToInput().SetTextWithoutEvent(value)
							e.UI.ExecuteEvent(ui.EventTypeSubmit)
						}
						close(done)
					})
				})
				select {
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			run(`assert(kaiju.supports("motion.live"))
				m.draw{version=1,width=640,height=360,duration=3,
					shapes={{type="text",id="heading",text="TEST",size=42,x=320,y=160}},
					tracks={{id="rise",target="heading",property="opacity",unit="glyph",from=0,to=1,spread=.3,duration=.5}}}
				return m.preview{select="heading",track="rise",time=.4}`)
			_, err = client(ctx, "inspect", json.RawMessage(`{"query":"motion.current"}`))
			check(err)
			run(`local d=m.current(); assert(d.selection[1]=="heading" and d.dirty)`)
			artist("propValue1", "SIGNAL")
			artist("mtSpread", "0.45")
			if execute("m.preview{}") == nil {
				panic("accepted a stale publication")
			}
			run(`local d=m.current()
				assert(d.drawing.shapes[1].text=="SIGNAL" and d.drawing.tracks[1].spread==.45)
				m.patch{revision=d.draftRevision,edits={{op="shape.update",id="heading",values={fill="#44DDCC"}}}}`)
			capture(`{"target":"motion","against":"current","times":[0.4,1],"width":640,"height":360}`)
			run("m.preview{propose=true}")
			artist("beforeMotion", "")
			run("local d=m.current(); assert(d.proposal and not d.after)")
			artist("afterMotion", "")
			artist("acceptMotion", "")
			run(`local d=m.current(); assert(not d.proposal and d.drawing.shapes[1].fill=="#44DDCC")
				m.save{path="Content/Signal.kmotion"}`)
			run(`local d=m.current(); assert(not d.dirty and d.path=="Content/Signal.kmotion")`)
			const frame = `{"target":"motion","time":0.4}`
			before := capture(frame)
			run(`m.open{path="Content/Signal.kmotion"}
				local d=m.inspect().drawing
				assert(d.shapes[1].text=="SIGNAL" and d.shapes[1].fill=="#44DDCC" and d.tracks[1].spread==.45)`)
			if !bytes.Equal(before, capture(frame)) {
				panic("saved frame changed")
			}
			// Author through live controls, then let the artist change the
			// generated key and inspect the result over MCP.
			run(`m.workspace{editorRevision=m.current().editorRevision,select="heading",time=1,autoKey=true}`)
			run(`local d=m.current();assert(d.autoKey and d.time==1)
				m.workspace{editorRevision=d.editorRevision,keyAt={id="heading",property="position",value={360,150}}}`)
			artist("mtX", "408")
			run(`local d=m.current();assert(d.key==2 and d.drawing.tracks[2].keyframes[2].value[1]==408)
				assert(m.profile{times={0,.5,1}}.valid)
				m.workspace{editorRevision=d.editorRevision,detail="fill"}`)
			artist("mo_linear", "")
			run(`local d=m.current();assert(d.detail=="fill" and d.drawing.shapes[1].fill.linear[1]=="#44DDCC")
				m.workspace{editorRevision=d.editorRevision,detail=""}`)
			run(`local d=m.current();assert(d.detail==""); m.workspace{editorRevision=d.editorRevision,inputPage=1}`)
			run(`local d=m.current();assert(d.inputPage==1 and d.panel=="inputs");m.workspace{editorRevision=d.editorRevision,output="open"}`)
			run(`local d=m.current();assert(d.output.open and not d.output.busy);m.workspace{editorRevision=d.editorRevision,output="close"}`)
			run(`local d=m.current();assert(not d.output.open);m.workspace{editorRevision=d.editorRevision,tutorial="start",lesson="type"}`)
			run(`local d=m.current();assert(d.tutorial.lesson=="type");m.workspace{editorRevision=d.editorRevision,tutorial="close"}`)
			cancel()
			host.RunOnMainThread(func() {
				cleanup()
				check(os.RemoveAll(root))
				fmt.Println("motion-live: authenticated MCP, native edits, conflict, comparison, approval, save and replay passed")
				os.Exit(0)
			})
		}()
	})
}
