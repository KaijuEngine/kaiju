package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring/dialoguestudio"
)

func TestDialogueSession(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	reject := func(script, want string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %s, got %v", want, err)
		}
	}
	const create = `kaiju.dialogue.save{document={version=1,start="a",nodes={
        {id="a",text="Hello",choices={{id="yes",text="Yes",condition="ready",next="b"}}},
        {id="b",text="Goodbye"}},locales={fr={a="Salut",["a/yes"]="Oui",b="Adieu"}}}}`
	reject(create, "enable Dialogue")
	if err := dialoguestudio.SetEnabled(o.Current.Files, true); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Args{"script": create})
	if _, err := Session("headless", o, Permissions{}).Handler()(t.Context(), "execute", raw); err == nil {
		t.Fatal("saved without permission")
	}
	reject(create+` error("abort")`, "abort")
	if _, err := os.Stat(filepath.Join(root, dialoguestudio.DefaultPath)); !os.IsNotExist(err) {
		t.Fatal("aborted batch persisted")
	}
	run(t, h, create)
	const open = `local d=kaiju.dialogue
        local f=d.open{}
        local doc=f.document
    `
	run(t, h, open+`
        assert(d.validate{}.valid)
        local flags={ready=true}
        assert(d.preview{locale="fr",flags=flags}.choices[1].text=="Oui")
        local imported=d.import_script{script=d.export_script{}}
        assert(d.preview{document=imported,node="a",choice="yes",locale="fr",flags=flags}.text=="Adieu")
        doc.nodes[1].portrait="absent"
        doc.nodes[2].sequence="missing"
        doc.nodes[2].voice="gone"
        local check=d.validate{document=doc}
        assert(not check.valid and #check.issues==3)
    `)
	reject(open+`d.save{document=doc,revision="old"}`, "revision")
	reject(open+`doc.nodes[1].voice="missing" d.save{document=doc,revision=f.revision}`, "missing.voice")
	reject(open+`d.save{document=doc,path="../Main.dialogue"}`, "choose a")
	reject(open+`d.preview{node="a",choice="yes"}`, "unavailable")
	run(t, h, open+`doc.nodes[1].text="Hi" d.save{document=doc,revision=f.revision}`)
	run(t, h, open+`assert(doc.nodes[1].text=="Hi")`)
	if err := dialoguestudio.SetEnabled(o.Current.Files, false); err != nil {
		t.Fatal(err)
	}
	reject(open, "enable Dialogue")
	if err := dialoguestudio.SetEnabled(o.Current.Files, true); err != nil {
		t.Fatal(err)
	}
	run(t, h, open+`assert(doc.nodes[1].text=="Hi")`)
}
