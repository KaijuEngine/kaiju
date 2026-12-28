//go:build debug && editor

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func init() { tests["rvt-bake"] = integrationRVTBake }

// Bake using actual Stage bindings. No receiver needs to be visible at
// authoring time. Roll back failed scripts and reject stale clear requests.
func integrationRVTBake(host *engine.Host) {
	root := automationEditorFixture()
	h, cleanup, err := editor.IntegrationAutomation(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(7, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			if _, err := h(ctx, "inspect", json.RawMessage(`{"query":"session"}`)); err != nil {
				panic(err)
			}
			run := func(code, want string) session.Args {
				raw, err := json.Marshal(session.Args{"script": "local rvt=kaiju.rvt\n" + code})
				if err != nil {
					panic(err)
				}
				out, err := h(ctx, "execute", raw)
				if want != "" {
					if err == nil || !strings.Contains(err.Error(), want) {
						panic(fmt.Sprintf("expected %q from %s, got %v", want, code, err))
					}
					return nil
				}
				if err != nil {
					panic(fmt.Errorf("%s: %w", code, err))
				}
				return out.Data.(session.Args)
			}
			asset := run(`local a=rvt.open() a.path="Content/Valley.rvt" a.settings.layout="surface" return rvt.save(a)`, "")["action"].(session.Args)
			id := asset["id"].(string)
			initial := asset["revision"].(string)
			const open = `local a=rvt.open{path="Content/Valley.rvt"}
			`
			run(open+`local s=kaiju.stage.current()
				s:create("entity",{name="River volume",components={rvtVolume={Asset=a.id,Enabled=true,Minimum={-4,-2,-4},Maximum={4,2,4}}}})
				s:create("cube",{name="Ground",scale={4,1,4},components={terrainVT={Asset=a.id,Writer=true,Receiver=false,Enabled=true}}})
				s:save("Bake")`, "")
			const bake = `rvt.bake{id=a.id,revision=a.revision,levels=2}`
			run(open+bake+` error("cancel projection")`, "cancel projection")
			run(open+`assert(a.bakedBytes==0 and a.bakedLevels==0)`, "")
			check := func(levels int) {
				done := make(chan struct{})
				host.RunOnMainThread(func() {
					stats, ok := component.RVTStats(host, id)
					if !ok || stats.BakedLevels != levels {
						panic(fmt.Sprintf("RVT activation mismatch %+v", stats))
					}
					db, key := host.AssetDatabase(), vt.BakeKey(id)
					if db.Exists(key) != (levels > 0) {
						panic("unexpected editor bake product")
					}
					if levels > 0 {
						raw, err := db.Read(key)
						if err != nil {
							panic(err)
						}
						if n, err := terrainvt.BakeInfo(raw); err != nil || n != levels {
							panic("invalid editor bake product")
						}
						fmt.Printf("RVT editor baked %d levels, %d bytes\n", levels, len(raw))
					}
					close(done)
				})
				select {
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			run(open+bake, "")
			check(2)
			run(open+`assert(a.bakedLevels==2 and a.bakedBytes>0 and not a.bakeIssue)`, "")
			run(fmt.Sprintf(`rvt.bake{id=%q,revision=%q,levels=0}`, id, initial), "changed")
			run(open+`rvt.bake{id=a.id,revision=a.revision,levels=1}`, "")
			check(1)
			run(open+`rvt.bake{id=a.id,revision=a.revision,levels=0}`, "")
			check(0)
			run(open+`assert(a.bakedLevels==0 and a.bakedBytes==0)`, "")
			run(open+bake, "")
			check(2)
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("rvt-bake passed"); os.Exit(0) })
		}()
	})
}
