package authoring

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
)

func TestModelPathWithEmbeddedTexture(t *testing.T) {
	d := open(t, fixture(t), "")
	model := db.CachedContent{Path: "Content/item.glb", Config: db.ContentConfig{Type: "Mesh", Name: "Item", ID: "model"}}
	texture := db.CachedContent{Path: model.Path, Virtual: true, Config: db.ContentConfig{Type: "Texture", Name: "Item / embedded_0", ID: "image", LinkedId: model.Id()}}
	d.Cache.IndexCachedContent(model)
	d.Cache.IndexCachedContent(texture)
	for key, id := range map[string]string{model.Path: model.Id(), "item.glb": model.Id(), texture.Id(): texture.Id(), texture.Config.Name: texture.Id()} {
		if a, err := d.asset(key, ""); err != nil || a.Id() != id {
			t.Errorf("lookup %s: %v %v", key, a, err)
		}
	}
}

func TestImportDocument(t *testing.T) {
	root := fixture(t)
	write(t, root, "block.obj", `o Block
usemtl Mat
v 0 0 0
v 1 0 0
v 0 1 0
vt 0 0
vt 1 0
vt 0 1
vn 0 0 1
vn 0 0 1
vn 0 0 1
f 1/1/1 2/2/2 3/3/3`)
	d := open(t, root, "")
	a := args{"source": "block.obj", "path": "Content/Props/block.obj"}
	plan, err := d.PlanImport(a)
	if err != nil || plan["kind"] != "Mesh" {
		t.Fatal(plan, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".kaiju")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("dry run wrote project", err)
	}
	a["revision"] = plan["revision"]
	release, err := AcquireEditorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.ImportAsset(t.Context(), a)
	release()
	if err == nil {
		t.Fatal("wrote to editor-owned project")
	}
	result, err := d.ImportAsset(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	id := result["id"].(string)
	if result["ids"].([]string)[0] != id {
		t.Fatal(result)
	}
	mesh := call(t, d, "assets.get", args{"id": id}).(args)
	if mesh["mesh"] == nil || mesh["path"] != a["path"] {
		t.Fatal(mesh)
	}
	obj := call(t, d, "stage.create", args{"kind": "mesh", "mesh": id}).(args)
	if obj["mesh"] != id {
		t.Fatal(obj)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	for _, doc := range []*Document{d, open(t, root, "")} {
		e := call(t, doc, "stage.get", args{"id": obj["id"]}).(args)
		verts, indices, err := doc.Geometry(e["mesh"].(string))
		if err != nil || len(verts) != 3 || len(indices) != 3 {
			t.Fatal("geometry", len(verts), len(indices), err)
		}
	}
}

func TestEffectImportAndStageRoundTrip(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	data, err := os.ReadFile("../../vfx/campfire.vfx")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "fire.vfx", string(data))
	a := args{"source": "fire.vfx"}
	plan, err := d.PlanImport(a)
	if err != nil || plan["kind"] != "Effect" {
		t.Fatal(plan, err)
	}
	a["revision"] = plan["revision"]
	result, err := d.ImportAsset(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	obj := call(t, d, "stage.create", args{"kind": "effect", "fields": args{"Id": result["id"]}}).(args)
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := call(t, open(t, root, d.Name), "stage.get", args{"id": obj["id"]}).(args)
	if loaded["fields"].(args)["Id"] != result["id"] {
		t.Fatal(loaded)
	}
}

func TestSVGAutomationImport(t *testing.T) {
	root := fixture(t)
	const source = `<svg width="24px" viewBox="-1 2 24 12"><path id="line"/><use href="#line"/></svg>`
	write(t, root, "icon.svg", source)
	d := open(t, root, "")
	a := args{"source": "icon.svg", "path": "Content/Icons/icon.svg"}
	plan, err := d.PlanImport(a)
	if err != nil || plan["kind"] != "SVG" || d.Files.Exists("Content/Icons/icon.svg") {
		t.Fatal(plan, err)
	}
	a["revision"] = plan["revision"]
	result, err := d.ImportAsset(t.Context(), a)
	if err != nil || result["kind"] != "SVG" || len(result["ids"].([]string)) != 1 {
		t.Fatal(result, err)
	}
	reopened := open(t, root, "")
	lookup := args{"id": result["id"]}
	for _, doc := range []*Document{d, reopened} {
		details := call(t, doc, "assets.get", lookup).(args)
		meta, ok := details["svg"].(args)
		if !ok || meta["widthUnit"] != "px" || meta["height"] != nil || meta["viewBox"] == nil {
			t.Fatal(details)
		}
	}
	write(t, root, "Content/Icons/icon.svg", `<svg><use href="other.svg#x"/></svg>`)
	broken := open(t, root, "")
	if details := call(t, broken, "assets.get", lookup).(args); details["importError"] == nil || details["svg"] != nil {
		t.Fatal(details)
	}
}

func TestImportRejectsActiveOrExternalContent(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	for file, data := range map[string]string{
		"tool.lua":     "return 1",
		"font.ttf":     "ttf",
		"code.shader":  "{}",
		"bad.html":     `<script>print(1)</script>`,
		"bad.css":      `@import url("file:///untrusted");`,
		"bad.material": `{"Textures":[{"Texture":"../texture.png"}]}`,
		"bad.vfx":      `{"version":1,"name":"Test","layers":[{"name":"Sparks","capacity":1,"rate":1,"lifetime":[1,1],"appearance":{"shape":"spark","texture":"C:/outside/image.png","color":["#ffffff"],"size":[1]}}]}`,
		"bad.svg":      `<svg><image href="https://example.com/image.png"/></svg>`,
		"bad.png":      "not a texture",
	} {
		write(t, root, file, data)
		if _, err := d.ImportAsset(t.Context(), args{"source": file}); err == nil {
			t.Errorf("imported %s", file)
		}
	}
	if d.Files.Exists(".kaiju") || len(d.Cache.List()) != 0 {
		t.Fatal("invalid input modified project")
	}
}
func TestImportRevisions(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	write(t, root, "hud.css", "div {}")
	a := args{"source": "hud.css"}
	plan, err := d.PlanImport(a)
	if err != nil {
		t.Fatal(err)
	}
	a["revision"] = plan["revision"]
	write(t, root, "hud.css", "body {}")
	if _, err := d.ImportAsset(t.Context(), a); err == nil {
		t.Fatal("accepted stale input")
	}
	if _, err := os.Stat(filepath.Join(root, "Content", "hud.css")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("wrote stale file")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.ImportAsset(ctx, a); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	delete(a, "revision")
	r, err := d.ImportAsset(t.Context(), a)
	if err != nil || r["path"] != "Content/hud.css" {
		t.Fatal(r, err)
	}
	write(t, root, "hud.css", "body {color: red}")
	if _, err := d.PlanImport(a); err == nil {
		t.Fatal("accepted conflicting target")
	}
}
func TestImportInPlaceTexture(t *testing.T) {
	root := fixture(t)
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Content", "wall.jpg"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := open(t, root, "")
	r, err := d.ImportAsset(t.Context(), args{"source": "Content/wall.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	cc, err := d.Cache.Read(r["id"].(string))
	if err != nil || cc.Product == "" {
		t.Fatal(cc, err)
	}
	current, err := d.Files.ReadFile(cc.Path)
	if err != nil || !bytes.Equal(buf.Bytes(), current) {
		t.Fatal("source replaced", err)
	}
	raw, err := d.Files.ReadFile(cc.Product)
	if err != nil {
		t.Fatal(err)
	}
	if _, format, err := image.Decode(bytes.NewReader(raw)); err != nil || format != "png" {
		t.Fatal(format, err)
	}
}
