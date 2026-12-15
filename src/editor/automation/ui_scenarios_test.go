package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestUIStudioSuitePersistence(t *testing.T) {
	_, o := contentProject(t)
	files := o.Current.Files
	const asset = "screen"
	s, err := LoadStudioSuite(files, asset)
	if err != nil {
		t.Fatal(err)
	}
	item := StudioScenario{Name: "Normal", View: StudioView{Width: 128, Height: 100, DPR: 1}, Data: Args{"label": "Welcome"}}
	if err = s.Put(item); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 128, 100))); err != nil {
		t.Fatal(err)
	}
	if err = s.Approve(files, item.Name, buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	saved, err := SaveStudioSuite(files, asset, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = SaveStudioSuite(files, asset, s); err == nil {
		t.Fatal("stale suite accepted")
	}
	next, err := LoadStudioSuite(files, asset)
	if err != nil || next.Revision == "" || next.Revision != saved.Revision || next.Scenarios[0].Data["label"] != "Welcome" {
		t.Fatal(err, next)
	}
	raw, err := next.Baseline(files, item.Name)
	if err != nil || !bytes.Equal(raw, buf.Bytes()) {
		t.Fatal(err)
	}
	if err = files.WriteFile(studioReviewDir+"/"+next.Baselines[item.Name]+".png", []byte("tamper"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = next.Baseline(files, item.Name); err == nil {
		t.Fatal("altered baseline accepted")
	}
	if err = next.Remove(item.Name); err != nil || len(next.Baselines) != 0 || len(next.Scenarios) != 0 {
		t.Fatal(err, next)
	}
	if err = files.WriteFile(suitePath(asset), []byte(`{"version":1,"asset":"screen","unknown":1}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadStudioSuite(files, asset); err == nil {
		t.Fatal("unknown data lost")
	}
}

const pinStudioCase = `local u=kaiju.ui
local d=u.open{path="Content/UI/Test.kui"}
local suite=u.scenarios()
u.scenario{revision=d.revision,suiteRevision=suite.suiteRevision,scenario={
name="Small",view={width=320,height=180,dpr=1},data={label="Inventory"},
requirements={{kind="visible",path="root/title"}}}}`

func TestUIStudioScenarioSession(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, studioCreate+`ui.save{data={label="Demo"}}`)
	denied := Session("headless", o, Permissions{}).Handler()
	raw, _ := json.Marshal(Args{"script": pinStudioCase})
	if _, err := denied(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "permission") {
		t.Fatal(err)
	}
	for _, tc := range []struct{ script, part string }{
		{pinStudioCase + `; error("abort")`, "abort"},
		{strings.Replace(pinStudioCase, "suite.suiteRevision", `"stale"`, 1), "suiteRevision"},
		{strings.Replace(pinStudioCase, "visible", "misspelt", 1), "requirement"},
	} {
		payload, _ := json.Marshal(Args{"script": tc.script})
		if _, err := h(t.Context(), "execute", payload); err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Fatal(tc.part, err)
		}
	}
	run(t, h, pinStudioCase)
	if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatal(err)
	}
	fresh, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	reader := Session("headless", &Offline{Current: fresh}, Permissions{}).Handler()
	if _, err = reader(t.Context(), "inspect", json.RawMessage(`{"query":"ui.scenarios","params":{"path":"Content/UI/Test.kui"}}`)); err != nil {
		t.Fatal(err)
	}
	run(t, reader, `local u=kaiju.ui
 local d=u.open{path="Content/UI/Test.kui"}
 assert(#u.scenarios().scenarios==1 and u.scenarios{name="Small"}.scenario.data.label=="Inventory")
 local report=u.check{revision=d.revision,requireBaseline=true}
 assert(not report.passed and report.unverified==1 and report.reports[1].failures[1].kind=="unverified")`)
	ci, err := os.ReadFile("../../../docs/examples/automation/ui_ci.lua")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(Args{"script": string(ci), "params": Args{"path": "Content/UI/Test.kui", "requireBaseline": true}})
	if _, err = reader(t.Context(), "execute", payload); err == nil || !strings.Contains(err.Error(), "[unverified]") {
		t.Fatal("CI must fail without a required image", err)
	}
}

func TestUIStudioScenarioVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, studioCreate+`ui.save{data={label="Demo"}}`)
	run(t, h, pinStudioCase)
	capture := func(kind string) []byte {
		raw, _ := json.Marshal(Args{"target": "ui", "path": "Content/UI/Test.kui", "scenario": "Small", "image": kind})
		result, err := h(t.Context(), "capture", raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.Decode(bytes.NewReader(result.PNG)); err != nil {
			t.Fatal(err)
		}
		return result.PNG
	}
	actual := capture("actual")
	doc, err := authoring.OpenStudio(o.Current, "Content/UI/Test.kui")
	if err != nil {
		t.Fatal(err)
	}
	files := o.Current.Files
	suite, err := LoadStudioSuite(files, doc.ID())
	if err != nil {
		t.Fatal(err)
	}
	if err = suite.Approve(files, "Small", actual); err != nil {
		t.Fatal(err)
	}
	if _, err = SaveStudioSuite(files, doc.ID(), suite); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, capture("baseline")) {
		t.Fatal("golden drift")
	}
	capture("diff")
	ci, err := os.ReadFile("../../../docs/examples/automation/ui_ci.lua")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(Args{"script": string(ci), "params": Args{"path": doc.Path(), "requireBaseline": true}})
	if _, err := h(t.Context(), "execute", payload); err != nil {
		t.Fatal(err)
	}
	run(t, h, `local u=kaiju.ui
 local d=u.open{path="Content/UI/Test.kui"}
 local pass=u.check{revision=d.revision,requireBaseline=true,measure={"root/title"}}
 assert(pass.passed and pass.reports[1].compared and pass.reports[1].metrics["root/title"].rect.width>0)
 local p=u.patch{revision=d.revision,edits={{op="css",selector=".heading",name="background-color",value="#ff0000"}}}
 local fail=u.check{revision=p.revision}
 assert(not fail.passed and fail.unverified==0 and fail.reports[1].changedPixels>0)
 local sweep=u.check{revision=p.revision,name="Small",widths={319,320,321}}
 assert(#sweep.reports==3 and sweep.passed and not sweep.reports[2].compared)
 u.variation{name="Red",revision=p.revision,data={label="Preview"}}`)
	review, err := h(t.Context(), "capture", json.RawMessage(`{"target":"ui","scenario":"Small","variation":"Red","image":"review"}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(review.PNG))
	if err != nil || cfg.Width != 960 || cfg.Height != 180 || review.Data.(Args)["changedPixels"].(int) == 0 {
		t.Fatal("expected reference, candidate and heat map", err, review.Data)
	}
	run(t, h, `local u=kaiju.ui;local v=u.compare{name="Red"};assert(not u.check{revision=v.revision,variation="Red"}.passed)`)
}
