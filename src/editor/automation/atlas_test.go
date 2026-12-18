package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtlasAuthoringSession(t *testing.T) {
	root, o := contentProject(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Faces.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.assets.import{source="Faces.png"}`)
	run(t, h, `kaiju.sprite.save{texture="Content/Faces.png",path="Content/Faces.sprite",slice={mode="grid",cell={4,4}}}`)
	const plan = `local q={path="Content/Portraits.atlas",inputs={"Content/Faces.sprite"},pageSize=32,padding=2,extrusion=1}
 local p=kaiju.atlas.preview(q)
 assert(#p.definition.inputs==2 and p.changed and p.definition.padding==2)
 q.revision=p.revision
 `
	run(t, h, plan)
	if _, err := os.Stat(filepath.Join(root, "Content", "Portraits.atlas")); !os.IsNotExist(err) {
		t.Fatal("preview wrote atlas", err)
	}
	reject := func(script, want string) {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(want, err)
		}
	}
	reject(plan+`q.revision="wrong" kaiju.atlas.pack(q)`, "changed")
	reject(plan+`kaiju.atlas.pack(q) error("abort")`, "abort")
	run(t, h, plan+`kaiju.atlas.pack(q)`)
	const inspect = `local q={path="Content/Portraits.atlas"}
 local p=kaiju.atlas.preview(q)
 local sp=kaiju.sprite.open{id=p.definition.sprite}
 local r=sp.document.regions[1]
 assert(p.reused==2 and not p.changed and r.id==p.definition.inputs[1].baseline.id and r.packed)
 `
	run(t, h, inspect+`q.extrusion=3
 local updated=kaiju.atlas.preview(q)
 assert(updated.moved>0 and updated.definition.inputs[1].baseline.id==r.id)
 q.revision=updated.revision
 kaiju.atlas.pack(q)`)
	run(t, h, inspect+`assert(p.definition.extrusion==3)`)
}
