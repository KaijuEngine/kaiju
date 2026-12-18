package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSpriteArtworkSession(t *testing.T) {
	for _, mode := range []string{"editor", "headless"} {
		t.Run(mode, func(t *testing.T) {
			root, o := contentProject(t)
			var raw bytes.Buffer
			if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 16, 8))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "Part.png"), raw.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			session := func(save bool) func(string, bool) {
				h := Session(mode, o, Permissions{Save: save}).Handler()
				return func(script string, fail bool) {
					t.Helper()
					data, _ := json.Marshal(Args{"script": script})
					_, err := h(t.Context(), "execute", data)
					if (err != nil) != fail {
						t.Fatalf("script %s, error %v", script, err)
					}
				}
			}
			write, read := session(true), session(false)
			write(`kaiju.assets.import{source="Part.png"}`, false)
			const start = `local sp=kaiju.sprite
 local req={images={"Content/Part.png"},path="Content/Look.sprite"}
 local p=sp.preview_import(req)
 assert(#p.document.layers==1 and #p.changes>0)
 req.revision=p.revision
 `
			const apply = start + `sp.apply_import(req)`
			read(start, false)
			read(apply, true)
			write(start+`req.revision="wrong" sp.apply_import(req)`, true)
			write(apply+` error("cancel")`, true)
			if _, err := os.Stat(filepath.Join(root, "Content", "Look.sprite")); !os.IsNotExist(err) {
				t.Fatalf("unexpected write: %v", err)
			}
			write(apply, false)
			const open = `local sp=kaiju.sprite local a=sp.open{id="Content/Look.sprite"} local l=a.document.layers `
			write(open+`sp.save{id=a.id,revision=a.revision,variations={{id="coat",name="Coat",layers={l[1].id}}}}`, false)
			write(open+`sp.save{id=a.id,revision=a.revision,variations={{id="shirt",name="Shirt",layers={l[1].id}}}}`, true)
			read(open+`assert(a.document.variations[1].id=="coat")`, false)
		})
	}
}
