package automation

import (
	"encoding/json"
	"testing"
)

func TestProjectValidationSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `local s=kaiju.stage.current()
 local e=s:create("cube",{name="Player"})
 s:create("reference",{name="Link",fields={Role="Actor",Target=e.id,Component="camera"}})
 local r=kaiju.project.validate()
 assert(not r.valid and r.issues[1].code=="stage.reference")
 e.components={camera={}}
 r=kaiju.project.validate()
 assert(r.valid and r.entities==2 and r.components==2 and #r.sourceRoundTrips==1)
 assert(s:get("Player").id==e.id)
 e:delete()`)
			res, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"project.validate"}`))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(res.Data)
			var data struct {
				Result struct {
					Valid  bool
					Issues []struct{ Code string }
				}
			}
			if json.Unmarshal(raw, &data) != nil || data.Result.Valid || len(data.Result.Issues) != 1 || data.Result.Issues[0].Code != "stage.reference" {
				t.Fatal(string(raw))
			}
		})
	}
}
