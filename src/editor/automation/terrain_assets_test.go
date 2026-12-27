package automation

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestTerrainAssetWorkflow(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local r=kaiju.rvt.open() r.path="Content/Ridge.rvt" kaiju.rvt.save(r)`)
	saved := run(t, h, newRidge+`t.save{revision=d.revision,path="Content/Alps/West/Ridge.terrain"}`).Data.(Args)["action"].(Args)
	run(t, h, `
		local a,t=kaiju.assets,kaiju.terrain
		local asset=a.get("Content/Alps/West/Ridge.terrain")
		local terrains=a.list{kind="Terrain"}
		assert(#terrains==1 and terrains[1].id==asset.id and asset.name=="Ridge")
		assert(#a.list()==2 and #a.list("Ridge*")==2 and #a.list{limit=1}==1)
		assert(#a.list{kind="Terrain",query="Crest"}==0)
		assert(not pcall(t.open,{assetId=a.get("Content/Ridge.rvt").id}))
		local d=t.open{assetId=asset.id}
		assert(d.assetId==asset.id and d.id~=d.assetId)
		assert(t.inspect{assetId=asset.id}.revision==d.revision)
		assert(t.list{query="ridge"}[1]==d.path)
		assert(t.sample{assetId=asset.id,vertex=1}.position)
		assert(not pcall(t.open,{path=d.path,assetId=asset.id}))
		assert(not pcall(t.inspect,{assetId=d.id}))
		d=t.patch{revision=d.revision, edits={{op="add",name="Summit"}}}
		t.save{revision=d.revision}
	`)
	asset, err := o.Current.Cache.Resolve("Content/Alps/West/Ridge.terrain")
	if err != nil {
		t.Fatal(err)
	}
	if saved["assetId"] != asset.Id() || saved["path"] != asset.Path {
		t.Fatal(saved)
	}
	inspect := func(h *Offline) Args {
		t.Helper()
		req, _ := json.Marshal(Args{"query": "terrain.inspect", "params": Args{"assetId": asset.Id()}})
		r, err := Session("headless", h, Permissions{}).Handler()(t.Context(), "inspect", req)
		if err != nil {
			t.Fatal(err)
		}
		return r.Data.(Args)["result"].(Args)
	}
	before := inspect(o)
	run(t, h, `local a=kaiju.assets
		a.move{id=a.get("Content/Alps/West/Ridge.terrain").id,folder="Content/Alps"}`)
	run(t, h, `local a=kaiju.assets
		a.rename{id=a.get("Content/Alps/Ridge.terrain").id,name="Crest"}`)
	doc, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	after := inspect(&Offline{Current: doc})
	if after["path"] != "Content/Alps/Crest.terrain" || after["name"] != "Crest" || after["id"] != before["id"] || after["assetId"] != asset.Id() || after["layerCount"] != 3 {
		t.Fatal(after)
	}
	run(t, h, `
		local a,t=kaiju.assets,kaiju.terrain
		local d=t.open{path="Content/Alps/Crest.terrain"}
		assert(d.layers[3].name=="Summit")
		t.save{revision=d.revision,path="Content/Alps/West/Other.terrain"}
	`)
	run(t, h, `
		local a,t=kaiju.assets,kaiju.terrain
		local x=t.open{path="Content/Alps/Crest.terrain"}
		local y=t.open{path="Content/Alps/West/Other.terrain"}
		assert(x.id~=y.id and x.assetId~=y.assetId)
		assert(#t.list()==2 and #a.list{kind="Terrain"}==2)
	`)
}

func TestTerrainMoveRequiresSuccessfulSaveRequest(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, newRidge+`t.save{revision=d.revision}`)
	const move = `local a=kaiju.assets; a.move{id=a.get("Content/Terrains/Ridge.terrain").id,folder="Content"}`
	denied, _ := json.Marshal(Args{"script": move})
	if _, err := Session("headless", o, Permissions{}).Handler()(t.Context(), "execute", denied); err == nil {
		t.Fatal("moved a terrain without save permission")
	}
	abort, _ := json.Marshal(Args{"script": move + `; error("abort")`})
	if _, err := h(t.Context(), "execute", abort); err == nil {
		t.Fatal("committed a failed script")
	}
	run(t, h, `assert(kaiju.terrain.list()[1]=="Content/Terrains/Ridge.terrain")`)
}
