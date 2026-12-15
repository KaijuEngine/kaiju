//go:build ai_driver

package aidriver

import (
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestGameUIReceipts(t *testing.T) {
	h := engine.NewHost("UI test", nil, assets.NewMockDB(map[string][]byte{"test": []byte(`<kui version="1"><action name="travel"/><body key="root"><button id="travel" key="route" onclick="travel">View route</button></body></kui>`)}))
	defer h.OnClose.Execute()
	h.Window = &windowing.Window{}
	m := &ui.Manager{Host: h}
	calls := 0
	doc, err := kui.Load(m, "test", nil, map[string]func(*document.Element){"travel": func(*document.Element) { calls++ }})
	if err != nil {
		t.Fatal(err)
	}
	q := uiQuery{Asset: "test", Path: "root/route", Limit: 5}
	before := q.snapshot(h)
	nodes := before["controls"].([]session.Args)
	if len(nodes) != 1 || nodes[0]["path"] != q.Path {
		t.Fatal(before)
	}
	e, _ := doc.GetElementById("travel")
	for range 65 {
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	doc.Destroy()
	q.Instance = nodes[0]["instance"].(uint64)
	after := q.snapshot(h)
	events := after["actions"].([]kui.GameAction)
	if calls != 65 || len(events) != 64 || events[63].Name != "travel" || events[0].Sequence != 2 || after["historyLost"] != true || len(after["controls"].([]session.Args)) != 0 {
		t.Fatal(after)
	}
	q.After = 64
	if got := q.snapshot(h); len(got["actions"].([]kui.GameAction)) != 1 || got["historyLost"] != false {
		t.Fatal(got)
	}
}
