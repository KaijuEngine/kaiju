package automation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestStageReferencesExample(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/examples/automation/stage_references.lua")
	if err != nil {
		t.Fatal(err)
	}
	_, offline := contentProject(t)
	run(t, Session("headless", offline, Permissions{}).Handler(), string(raw))
}

func TestStageReferencesSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			root, o := contentProject(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			run(t, h, `
 local s=kaiju.stage.current()
 local p=s:create("entity",{name="Pip"})
 s:create("reference",{name="Player link",fields={Role="Player",Target=p.id}})
 p.name="Felix"
 local r=kaiju.stage.references{}
 assert(r.valid and r.roles.Player[1]==p.id)
 s:save("References")`)
			reopened, err := authoring.Open(root, "References")
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			ro := Session(mode, &Offline{Current: reopened}, Permissions{}).Handler()
			run(t, ro, `
 local s=kaiju.stage.current()
 local p=s:get("Felix")
 local link=s:get("Player link")
 assert(link:describe().fields.Target==p.id)
 local dup=link:duplicate()
 local check=kaiju.stage.references{}
 assert(not check.valid and #check.issues==1)
 dup:delete()
 p:delete()
 check=kaiju.stage.references{}
 assert(not check.valid and check.issues[1].id==link.id)
 local replacement=s:create("entity",{name="Felix"})
 assert(not kaiju.stage.references{}.valid)
 link:set{fields={Target=replacement.id}}
 assert(kaiju.stage.references{}.valid)
 `)
			if _, err := ro(t.Context(), "inspect", json.RawMessage(`{"query":"stage.references"}`)); err != nil {
				t.Fatal(err)
			}
			if _, err := ro(t.Context(), "execute", json.RawMessage(`{"script":"kaiju.stage.current():save()"}`)); err == nil || !strings.Contains(err.Error(), "permission") {
				t.Fatal("save permission", err)
			}
		})
	}
}
