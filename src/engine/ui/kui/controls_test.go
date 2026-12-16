package kui

import (
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/windowing"
)

func TestTypedControls(t *testing.T) {
	const source = `<kui version="1"><body key="root"><div key="bar" bind="Panel">
 <label key="a" bind="objective"></label>
 <progress key="b" bind="cloak" max="10" value="3"></progress>
 <label key="c" bind="Cash">Start</label>
 </div></body></kui>`
	host := engine.NewHost("bindings", nil, assets.NewMockDB(map[string][]byte{"hud": []byte(source)}))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	manager := &ui.Manager{Host: host}
	manager.Group.Attach(host)
	doc, err := Load(manager, "hud", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Destroy()
	type HUD struct {
		Objective, Cash *ui.Label
		Cloak           *ui.ProgressBar
		Panel           *ui.Panel
	}
	h, err := Bind[HUD](doc)
	if err != nil {
		t.Fatal(err)
	}
	if h.Cash.Text() != "Start" || h.Cloak.Value() != .3 || h.Panel == nil {
		t.Fatal(h)
	}
	h.Objective.SetText("Steal both keys")
	h.Cloak.SetValue(.75)
	again, err := Bind[HUD](doc)
	if err != nil || again.Objective.Text() != "Steal both keys" || again.Cloak.Value() != .75 {
		t.Fatal(again, err)
	}
	if bad, err := Bind[struct {
		Cash  *ui.Label
		Cloak *ui.Input
	}](doc); err == nil || bad.Cash != nil || !strings.Contains(err.Error(), "root/bar/b") {
		t.Fatal("wrong native type or partial result", bad, err)
	}
	if _, err = Bind[struct{ Missing *ui.Label }](doc); err == nil {
		t.Fatal("accepted missing field")
	}
	if _, err = Bind[struct{ cash *ui.Label }](doc); err == nil {
		t.Fatal("accepted unexported field")
	}
	if _, err = Bind[any](doc); err == nil {
		t.Fatal("accepted non struct")
	}
}

func TestValidateControls(t *testing.T) {
	for _, body := range []string{
		`<label key="a" bind="counter"/><label key="b" bind="Counter"/>`,
		`<label key="a" bind="bad-name"/>`,
		`<label key="a" bind="{name}"/>`,
		`<label key="a" bind="name"><span key="a1">Nested</span></label>`,
		`<input key="a" type="{type}" bind="name"/>`,
		`<input key="a" if="hidden" bind="name"/>`,
		`<div key="a" repeat="rows" by="id"><input key="b" bind="field"/></div>`,
		`<span key="a" data-kui-bind="name"/>`,
	} {
		if _, err := Parse(`<kui version="1"><body key="r">` + body + `</body></kui>`); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestControlScope(t *testing.T) {
	const source = `<kui version="1"><body key="r"><use key="one" src="card"/><use key="two" src="card"/><input key="f" type="radio" bind="choice"/></body></kui>`
	const card = `<kui version="1"><body key="r"><input key="c" type="range" bind="choice"/></body></kui>`
	doc, err := Parse(card)
	if err != nil || len(doc.Controls) != 1 || doc.Controls[0] != (Control{Field: "Choice", Key: "c", Type: "Slider"}) {
		t.Fatal(doc, err)
	}
	result, err := Compile(source, nil, func(id string) (string, error) { return card, nil })
	if err != nil || strings.Count(result.HTML, `data-kui-bind="Choice"`) != 1 {
		t.Fatal(result, err)
	}
}
