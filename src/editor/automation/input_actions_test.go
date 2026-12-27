package automation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestInputActionsSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			root, o := contentProject(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			read := Session(mode, o, Permissions{}).Handler()
			script, err := os.ReadFile("../../../docs/examples/automation/input_actions.lua")
			if err != nil {
				t.Fatal(err)
			}
			run(t, read, string(script))
			run(t, read, `local i=kaiju.input
				assert(kaiju.supports("input.actions"))
				local c=i.controls()
				assert(#c.keys>0 and #c.buttons>0 and #c.axes>0 and #c.gestures>=8)
                assert(i.validate{actions={{name="zoom",bindings={{gesture="pinch",scale=2}}}}}.valid)
                assert(not i.validate{actions={{name="bad",bindings={{gesture="swipe_up",momentum=true}}}}}.valid)
				local bad=i.validate{actions={{name="jump",bindings={{key="notakey"}}}}}
				assert(not bad.valid and bad.error)
				assert(i.current().revision=="missing")`)
			const save = `kaiju.input.save{revision="missing",actions={{name="move",bindings={{axis="left_x",deadzone=.15},{gesture="pan_x",momentum=true}}}}}`
			fail := func(call mcp.Handler, src, part string) {
				t.Helper()
				raw, _ := json.Marshal(Args{"script": src})
				if _, err := call(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), part) {
					t.Fatalf("%s: expected %q, got %v", src, part, err)
				}
			}
			fail(read, save, "permission")
			fail(h, save+`; error("abort")`, "abort")
			fail(h, `kaiju.stage.current():create("cube");`+save, "separately")
			fail(h, `kaiju.input.save{actions={}}`, "revision")
			fail(h, `kaiju.input.save{revision="missing"}`, "array")
			fail(h, `kaiju.input.save{revision="missing",actions={{name="test",bindings={{axis="bad"}}}}}`, "axis")
			if o.Current.Files.Exists(pfs.InputActionsPath) {
				t.Fatal("unexpected write")
			}
			run(t, h, save)
			fail(h, save, "changed")
			req, _ := json.Marshal(Args{"script": string(script), "params": Args{"save": true}})
			if _, err := h(t.Context(), "execute", req); err != nil {
				t.Fatal(err)
			}
			doc, err := authoring.Open(root, "")
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			run(t, Session("headless", &Offline{Current: doc}, Permissions{}).Handler(), `
				local m=kaiju.input.current()
				assert(#m.actions==2 and m.actions[1].bindings[1].axis=="left_x")
				assert(m.actions[1].bindings[2].gesture=="pan_x" and m.actions[1].bindings[2].momentum)
                assert(m.actions[2].name=="menuNext" and m.revision~="missing")`)
			run(t, h, `kaiju.input.save{actions={},revision=kaiju.input.current().revision}`)
			run(t, read, `assert(#kaiju.input.current().actions==0)`)
		})
	}
}
