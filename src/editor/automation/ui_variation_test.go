package automation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestUIStudioVariationSession(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	fail := func(script, part string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("%s: wanted %q, got %v", script, part, err)
		}
	}
	run(t, h, studioCreate+`ui.preview{data={label="Gate"}}`)
	const patch = `local u=kaiju.ui;local d=u.resume()
 local a=u.patch{revision=d.revision,edits={{op="css",selector=".heading",name="color",value="gold"}}}
 local b=u.patch{revision=a.revision,edits={{op="text",key="title",value="Arrival"}}}
 u.variation{name="Amber",revision=b.revision}`
	fail(patch+`;error("rollback")`, "rollback")
	run(t, h, `assert(#kaiju.ui.variations()==0)`)
	run(t, h, patch)
	fail(patch, "already taken")
	fail(`kaiju.ui.accept{name="Amber",version="stale"}`, "version")
	run(t, h, `local u=kaiju.ui; local v=u.compare{name="Amber"}
	 local selected=u.accept{name="Amber",version=v.version,changes={1}}
	 assert(selected.revision~=v.revision and selected.revision~=v.base)
	 assert(u.source():find("gold") and u.source():find("{label}"))
	 local complete=u.accept{name="Amber",version=v.version,changes={2}}
	 assert(complete.revision==v.revision)`)
	fail(`local u=kaiju.ui;local v=u.compare{name="Amber"}
	 u.accept{name="Amber",version=v.version,changes={1,1}}`, "repeated")
	fail(`local u=kaiju.ui;local v=u.compare{name="Amber"}
	 u.accept{name="Amber",version=v.version,Changes={1}}`, "unexpected")
	run(t, h, `local u=kaiju.ui;local v=u.compare{name="Amber",source=true}
 assert(#v.changes==2 and v.changes[1].after=="gold")
 assert(v.before:find("{label}") and v.after:find("Arrival"))
 assert(u.context().revision==v.base)
 local d=u.accept{name="Amber",version=v.version}
 assert(d.revision==v.revision)
 assert(u.undo{revision=d.revision}.revision==v.base)
 assert(u.redo{revision=v.base}.revision==d.revision)
 assert(u.validate().valid)
 u.preview{}`)
	run(t, h, `local u=kaiju.ui;local d=u.resume();local n=u.patch{revision=d.revision,edits={{op="text",key="title",value="Next"}}}
 u.variation{name="Next",revision=n.revision}`)
	run(t, h, `local u=kaiju.ui;local v=u.compare{name="Next",against="Amber"}
 assert(#v.changes==1 and v.changes[1].before=="Arrival")
 u.discard{name="Amber",version=v.againstVersion}`)
	run(t, h, `assert(#kaiju.ui.variations()==1)`)
	other := Session("headless", o, Permissions{}).Handler()
	run(t, other, `assert(#kaiju.ui.variations()==0)`)
}

func TestUIStudioVariationProtection(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, studioCreate+`ui.save{data={label="Hello"}}`)
	run(t, h, `local u=kaiju.ui;local d=u.resume();u.variation{name="Old",revision=d.revision}`)
	doc, err := authoring.OpenStudio(o.Current, "Content/UI/Test.kui")
	if err != nil {
		t.Fatal(err)
	}
	suite, err := SaveStudioSuite(o.Current.Files, doc.ID(), StudioSuite{Protections: []authoring.StudioProtection{{Selector: ".heading", Property: "color"}, {Key: "title"}}})
	if err != nil {
		t.Fatal(err)
	}
	fail := func(script, part string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("%s: wanted %q, got %v", script, part, err)
		}
	}
	fail(`kaiju.ui.resume()`, "suite changed")
	fail(`local u=kaiju.ui; u.accept{name="Old",version=u.variations()[1].version}`, "suite changed")
	const open = `local u=kaiju.ui; local d=u.open{path="Content/UI/Test.kui"}; assert(#d.protections==2); `
	fail(open+`u.patch{revision=d.revision,edits={{op="text",key="title",value="evil"}}}`, "protected UI")
	fail(open+`u.patch{revision=d.revision,edits={{op="replace",value=u.source():gsub("#ffffff","red")}}}`, "protected UI")
	run(t, h, open+`local next=u.patch{revision=d.revision,edits={{op="rule",key="root",name="padding",value="8px"}}};u.save{revision=next.revision,data={label="OK"}}`)
	after, err := LoadStudioSuite(o.Current.Files, doc.ID())
	if err != nil || after.Revision != suite.Revision {
		t.Fatal(after, err)
	}
}

type studioLiveReview struct {
	*Offline
	state  UIState
	shared *StudioProposal
}

func (l *studioLiveReview) Invoke(ctx context.Context, name string, args Args) (any, error) {
	switch name {
	case "ui.current":
		return UIState{l.state.Document.Clone(), l.state.Data}, nil
	case "ui.share":
		p := args["proposal"].(StudioProposal)
		l.shared = &p
		return true, nil
	case "ui.apply":
		s := l.state.Document
		return true, s.Patch(args["base"].(string), []authoring.StudioEdit{{Op: "replace", Value: args["document"].(*authoring.StudioDocument).Source()}})
	}
	return l.Offline.Invoke(ctx, name, args)
}
func TestUIStudioVariationLive(t *testing.T) {
	_, o := contentProject(t)
	doc, err := authoring.NewStudio(o.Current, "Content/UI/Menu.kui", `<kui version="1"><body key="root"><div key="title">Hello</div></body></kui>`)
	if err != nil {
		t.Fatal(err)
	}
	live := &studioLiveReview{Offline: o, state: UIState{Document: doc, Data: Args{}}}
	h := Session("editor", live, Permissions{}).Handler()
	before := doc.Revision()
	run(t, h, `local u=kaiju.ui;local d=u.current(); local v=u.patch{revision=d.revision,edits={{op="text",key="title",value="Hi"}}};u.variation{name="Short",revision=v.revision}`)
	if live.shared != nil || doc.Revision() != before {
		t.Fatal("private proposal leaked")
	}
	run(t, h, `local u=kaiju.ui; u.share{name="Short",version=u.compare{name="Short"}.version}`)
	if live.shared == nil || live.shared.Base != before || doc.Revision() != before || len(live.shared.Changes) != 1 {
		t.Fatal("invalid review", live.shared)
	}
	partial, err := live.shared.Selected(doc, []int{1})
	if err != nil || partial.Revision() != live.shared.Document.Revision() || doc.Revision() != before {
		t.Fatal("selection changed source", err)
	}
	if _, err := live.shared.Selected(partial, []int{1}); err == nil {
		t.Fatal("applied a stale selection")
	}
	run(t, h, `local u=kaiju.ui;local d=u.accept{name="Short",version=u.compare{name="Short"}.version};u.apply{revision=d.revision}`)
	if doc.Revision() == before || doc.Undo(doc.Revision()) != nil || doc.Revision() != before {
		t.Fatal("expected one undoable acceptance")
	}
}
