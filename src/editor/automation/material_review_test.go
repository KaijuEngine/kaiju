package automation

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"kaijuengine.com/automation/mcp"
)

func TestMaterialReviewOverMCP(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	srv := httptest.NewServer(mcp.HTTPHandler("session", h))
	defer srv.Close()
	client := mcp.Client(srv.URL+"/mcp", "session")
	inspect := func(query, contains string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"query": query})
		r, err := client(t.Context(), "inspect", raw)
		data, _ := json.Marshal(r.Data)
		if err != nil || !bytes.Contains(data, []byte(contains)) {
			t.Fatalf("inspect %s: %s %v", query, data, err)
		}
	}
	inspect("session", "material.capture")
	inspect("material.edits", "layer.add")
	for _, op := range []string{"patch", "lock", "preview", "save", "apply", "accept", "variation"} {
		raw, _ := json.Marshal(Args{"query": "material." + op})
		if _, err := client(t.Context(), "inspect", raw); err == nil {
			t.Fatalf("inspect allowed %s", op)
		}
	}
	example, err := os.ReadFile("../../../docs/examples/automation/material.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, client, string(example))
	inspect("material.current", "Sea Glass")
	const current = `local m=kaiju.material; local d=m.current(); `
	run(t, client, current+`assert(d.source.document.name=="Sea Glass" and #d.layers==3)
 local style=m.style()
 assert(#style.functions>=3 and style.palette.tint[2]>.7)
 local nodes=m.graph{scope=style.functions[1].id}.nodes
 assert(#nodes>1 and #m.operations{query="noise"}>=1 and #m.library{query="glass"}.presets>=2)
 m.patch{revision=d.revision,edits={{op="set",id="tint",value={.8,.1,.4}},{op="set",id="opacity",value=.95}}}
 m.variation{name="Rose"}`)
	inspect("material.variations", "Rose")
	run(t, client, current+`local diff=m.compare{variation="Rose"}
 assert(#diff.available==2 and #diff.proposed==2 and #diff.conflicts==0)
 m.patch{edits={{op="set",id="opacity",value=.25},{op="node.move",id="tint",position={123,456}}}}
 m.preview{}`)
	run(t, client, current+`local diff=m.compare{variation="Rose"}
 assert(#diff.conflicts==1 and diff.conflicts[1]=="parameter/opacity")
 assert(not pcall(m.accept,{variation="Rose"}))
 assert(not pcall(m.accept,{variation="Rose",paths={"node/tint"}}))
 assert(not pcall(m.accept,{variation="Rose",paths=diff.available,proposalRevision="stale"}))
 local merged=m.accept{revision=d.revision,variation="Rose",proposalRevision=diff.proposalRevision,paths=diff.available}
 assert(#merged.changes==1 and merged.changes[1].path=="parameter/tint")
 local edited=m.inspect().source.document
 assert(edited.nodes[1].position[1]==123 and edited.parameters[1].default[1]>.79 and edited.parameters[2].default[1]==.25)
 m.preview{}`)
	run(t, client, current+`assert(d.source.document.parameters[2].default[1]==.25)
 m.open{variation="Rose"}
 assert(m.inspect().source.document.parameters[2].default[1]>.9)
 m.variation{name="Copy"}`)
	run(t, client, `local m=kaiju.material
 assert(#m.variations()==2 and #m.compare{variation="Copy",against="Rose"}.available==0)
 m.discard{name="Rose"}`)
	// A second session shares the project but no proposals or private preview.
	run(t, Session("headless", o, Permissions{}).Handler(), `assert(#kaiju.material.variations()==0 and not pcall(kaiju.material.current))`)
	if len(o.Current.Cache.List()) != 0 || len(o.Current.Stage.Entities) != 0 {
		t.Fatal("preview leaked into project")
	}
}

func TestMaterialCommitIsolationAndLocks(t *testing.T) {
	_, h := testSession()
	const current = `local m=kaiju.material; local d=m.current(); `
	run(t, h, `local m=kaiju.material; m.create{preset="toon-glass"};m.preview{}`)
	const edit = `m.patch{edits={{op="set",id="layer.highlight.width",value=.36}}} `
	run(t, h, current+edit+`m.variation{name="Wide"}`)
	const lock = `m.lock{locks={{kind="layer",id="layer.highlight"},{kind="parameter",id="opacity"}}}`
	studioMustFail(t, h, current+lock+`;error("aborted")`, "aborted")
	run(t, h, current+`assert(#d.locks==0);`+lock)
	for _, tc := range [][2]string{
		{`m.accept{variation="Wide",path={"parameter/tint"}}`, "unexpected"},
		{`m.patch{variation="Wide",edits={}}`, "unexpected"},
		{edit, "locked"},
		{`m.accept{variation="Wide"}`, "locked"},
		{`m.preview{variation="Wide"}`, "locked"},
		{`m.variation{name="Wide"}`, "discard"},
		{`m.patch{revision="stale",edits={{op="layer.add",effect="rim"}}}`, "revision"},
		{`m.patch{edits={{op="settings",settings={name="temp"}}}};m.preview{};error("abort")`, "abort"},
		{`m.discard{name="Wide"};error("abort")`, "abort"},
		{`m.preview{};m.unlock{all=true}`, "last"},
		{`m.preview{mesh="../secret"}`, "mesh"},
		{`m.preview{compare=true}`, "live"},
		{`m.patch{edits={{op="set",id="opacity",bogus=true}}}`, "unknown field"},
	} {
		studioMustFail(t, h, current+tc[0], tc[1])
	}
	run(t, h, current+`assert(#m.variations()==1 and #d.locks==2 and d.source.document.name=="Toon Glass")
 m.unlock{locks={{kind="layer",id="layer.highlight"}}}`)
	run(t, h, current+`assert(#d.locks==1)
 local change=m.accept{variation="Wide"}
 assert(#change.changes==1)
 m.preview{}`)
	run(t, h, current+`m.unlock{all=true}`)
	run(t, h, current+`assert(#d.locks==0 and #m.compare{variation="Wide"}.available==0)`)
}

func TestMaterialPrimitiveAuthoring(t *testing.T) {
	_, h := testSession()
	run(t, h, `local m=kaiju.material
 local d=m.create{name="UV gradient"}
 m.expose{id="base"}
 assert(not pcall(m.patch,{edits={{op="node.add",node={op="uv",id="uv"}},{op="connect",target="missing",pin="x",source="uv"}}}))
 assert(#m.inspect().source.document.nodes==1)
 m.patch{edits={
   {op="node.add",node={op="uv",id="uv"}},
   {op="node.add",node={op="x",id="x",args={"uv"}}},
   {op="node.add",node={op="mul",id="gradient",args={"base","x"}}},
   {op="connect",target="@output",pin="color",source="gradient"},
   {op="layer.add",effect="rim"}
 }}
 m.arrange{}
 assert(m.validate().valid)
 local final=m.inspect()
 assert(#final.layers==1 and final.revision~=d.revision)
 local copy=m.create{source=final.source}
 assert(copy.revision==final.revision)
 m.preview{}`)
	run(t, h, `assert(not pcall(kaiju.material.inspect))
 local m=kaiju.material
 assert(m.current().source.document.name=="UV gradient")
 m.patch{edits={{op="settings",settings={name="discard me"}}}}`)
	run(t, h, `assert(kaiju.material.current().source.document.name=="UV gradient")`)
}
