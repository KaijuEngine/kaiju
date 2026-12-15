package automation

import (
	"os"
	"testing"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
)

func TestMaterialExplorationExample(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	script, err := os.ReadFile("../../../docs/examples/automation/material_exploration.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(script))
	run(t, h, `local m=kaiju.material;local s=m.current();local r=s.revision
	m.audition{input='charge',value=0.1}
	assert(m.inspect().revision==r)
	m.audition{}
	assert(m.inspect().revision==r)`)
}

func TestAuditionIsTemporary(t *testing.T) {
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	temp := s.Clone()
	temp.Doc.Name = "temporary"
	d := materialDraft{audition: &temp, auditionBase: ms.Revision(s), State: s}
	if d.previewState().Doc.Name != "temporary" || s.Doc.Name == "temporary" {
		t.Fatal("audition leaked")
	}
	d.State.Doc.Name = "edited"
	if d.previewState().Doc.Name != "edited" {
		t.Fatal("stale audition")
	}
}

func TestMaterialBranchTransactions(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material;m.create{preset='toon-glass'};m.save{path='Content/Branch.material'}`)
	const start = `local m=kaiju.material;local s=m.open{path='Content/Branch.material'};`
	run(t, h, start+`m.generate{seed=15,ranges={opacity={.2,.8}}};m.variation{name='Sky'}`)
	run(t, h, start+`assert(#m.gallery().branches==0)`)
	studioMustFail(t, h, start+`m.share{variation="Sky"};error("abort")`, "abort")
	denied := Session("headless", o, Permissions{}).Handler()
	studioMustFail(t, denied, start+`m.fork{name="No"}`, "save permission")
	run(t, h, start+`m.share{variation="Sky"}`)
	run(t, h, start+`local g=m.gallery{branch="Sky"}; assert(#g.branches==1 and g.branches[1].recipe.seed==15 and #g.review.available==1)
 m.checkout{branch="Sky",merge=true}
 m.response{preset="charge"};local r=m.inspect().revision
 assert(#m.sample{input='charge',value=.8}.parameters>0 and m.inspect().revision==r)
 m.paint{mask={layer='layer.highlight',strokes={{points={{0.45,0.5},{0.48,0.5}},radius=.1,hardness=.5,spacing=.2,strength=1}}}}
 m.fork{name="Paint",parent="Sky"}`)
	fresh := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, fresh, start+`assert(#m.variations()==0);local g=m.gallery();assert(#g.branches==2 and g.branches[2].parent=='Sky')
 m.transplant{branch='Paint',layer='layer.highlight'};assert(#m.inspect().layers==4)`)
	studioMustFail(t, fresh, start+`m.fork{name="Lost",galleryRevision="stale"}`, "gallery changed")
	studioMustFail(t, fresh, start+`m.checkout{branch="Paint",paths={"name"}}`, "merge=true")
	_, id, _, err := o.Current.OpenStudio("Content/Branch.material")
	if err != nil {
		t.Fatal(err)
	}
	g, _, err := authoring.LoadGallery(o.Current.Files, id)
	if err != nil || len(g.Branches) != 2 {
		t.Fatal("lost gallery", err)
	}
}
