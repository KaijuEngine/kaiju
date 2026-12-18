package effects

import (
	"fmt"
	"testing"

	"kaijuengine.com/vfx"
)

func TestOrderedSpriteSheet(t *testing.T) {
	p, err := vfx.Parse([]byte(`{"version":1,"name":"Flight","layers":[
 {"name":"Embers","capacity":4,"rate":3,"lifetime":[1,1],"appearance":{"shape":"sprite","texture":"page","flipbook":{"columns":2,"rows":1},"size":[1,1],"color":["#ffffff","#ffffff"]}},
 {"name":"Trace","capacity":1,"rate":1,"lifetime":[1,1],"appearance":{"shape":"ribbon","segments":8,"size":[0.5,0.25],"color":["#ffffff","#fc4367"]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	read := func(id string) ([]byte, error) {
		if id != "sheet" {
			return nil, fmt.Errorf("unexpected sheet %q", id)
		}
		return []byte(`{"ContentID":"sheet","kind":"sprite","version":1,"texture":"other","pixelsPerUnit":4,"regions":[
 {"id":"frames","name":"Flight","source":[8,0,16,8],"size":[16,8],"pivot":[8,4],"trim":[0,0]},
 {"id":"odd","name":"Odd","source":[0,0,7,8],"size":[7,8],"pivot":[3,4],"trim":[0,0]}]}`), nil
	}
	o := SpriteOptions{Sprite: "sheet", Region: "frames"}
	doc, region, err := o.Resolve(p, read)
	if err != nil || doc.Texture != "other" || region.ID != "frames" || p.Texture(0) != "page" || p.Layers() != 2 {
		t.Fatal(doc, region, err)
	}
	for _, bad := range []SpriteOptions{{Sprite: "sheet"}, {Region: "frames"}, {Sprite: "sheet", Region: "unknown"}, {Sprite: "sheet", Region: "odd"}, {Sprite: "lost", Region: "frames"}} {
		if _, _, err := bad.Resolve(p, read); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if _, _, err := (SpriteOptions{}).Resolve(p, nil); err != nil {
		t.Fatal(err)
	}
}
