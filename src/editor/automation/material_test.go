package automation

import (
	"encoding/json"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

func TestMaterialStudioInspection(t *testing.T) {
	_, o := contentProject(t)
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Name = "Studio inspection"
	raw, err := json.Marshal(Args{"Studio": s, "Program": "not for automation"})
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveDocument("Glass", "", raw, db.Material{}, o.Current.Files, o.Current.Cache)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"editor", "headless"} {
		h := Session(mode, o, Permissions{}).Handler()
		run(t, h, `local lib=kaiju.material.library()
 assert(#lib.presets>=26 and #lib.effects>=19)
 local g=kaiju.material.inspect{preset='toon-glass'}
 assert(g.source.document.name=="Toon Glass" and #g.layers==3)
 local saved=kaiju.material.inspect{id="`+cc.Id()+`"}
 assert(saved.source.document.name=="Studio inspection" and not saved.Program)
 assert(not pcall(kaiju.material.inspect,{preset='missing'}))
 assert(not pcall(kaiju.material.inspect,{id='../unknown.material'}))`)
	}
}
