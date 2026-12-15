package automation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestUIStudioProductionExamples(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	_, project := contentProject(t)
	h := Session("headless", project, Permissions{}).Handler()
	source, err := os.ReadFile("../../../docs/examples/automation/ui_production.lua")
	if err != nil {
		t.Fatal(err)
	}
	for _, screen := range []string{"inventory", "hud", "settings", "menu", "log", "all"} {
		t.Run(screen, func(t *testing.T) {
			root, drafts := contentProject(t)
			h := Session("headless", drafts, Permissions{Save: true}).Handler()
			params := Args{}
			if screen != "all" {
				params["screen"] = screen
			}
			raw, _ := json.Marshal(Args{"script": string(source), "params": params})
			result, err := h(t.Context(), "execute", raw)
			if err != nil {
				t.Fatal(err)
			}
			var output struct {
				Value []struct {
					Screen  string
					Profile StudioProfile
					Lines   struct {
						Count, First, Last, Realized int
						ScrollY                      float64
					}
				}
			}
			if data, err := json.Marshal(result.Data); err != nil || json.Unmarshal(data, &output) != nil {
				t.Fatal(result.Data)
			}
			want := map[string]int{"inventory": 1, "hud": 2, "settings": 1, "menu": 2, "log": 1}
			if screen != "all" {
				want = map[string]int{screen: want[screen]}
			}
			for _, r := range output.Value {
				if want[r.Screen] == 0 {
					t.Fatalf("unexpected result for %s", r.Screen)
				}
				want[r.Screen]--
				if r.Profile.Frames < 1 || r.Profile.FrameMs <= 0 {
					t.Fatal(r)
				}
				if r.Screen == "log" {
					l := r.Lines
					if l.Count != 4096 || l.First <= 0 || l.Last >= l.Count || l.Last-l.First+1 != l.Realized || l.Realized <= 0 || l.Realized > 64 || l.ScrollY < 100 {
						t.Fatal(l)
					}
					t.Logf("after %.1f px scroll, realized %d of %d lines (%d–%d)", l.ScrollY, l.Realized, l.Count, l.First, l.Last)
				}
			}
			for key, count := range want {
				if count != 0 {
					t.Fatalf("missing or duplicate results for %s", key)
				}
			}
			if screen == "all" {
				return
			}
			// Each individual example leaves an editable preview. Save a theme
			// edit, then verify source editing and undo in a fresh project session.
			run(t, h, `local u=kaiju.ui
				local d=u.resume()
				local changed=u.patch{revision=d.revision,edits={
					{op="css",selector="body",name="background-color",value="#143049"}}}
				assert(changed.revision~=d.revision and u.validate().valid)
				u.save{revision=changed.revision}`)
			fresh, err := authoring.Open(root, "")
			if err != nil {
				t.Fatal(err)
			}
			defer fresh.Close()
			reader := Session("headless", &Offline{Current: fresh}, Permissions{}).Handler()
			run(t, reader, `local u=kaiju.ui
				local items=u.library{query=".kui"}
				assert(#items==1)
				local d=u.open{id=items[1].id}
				local before=u.source()
				assert(not d.dirty and before:find("#143049"))
				local changed=u.patch{revision=d.revision,edits={
					{op="replace",value=before.."\n"}}}
				assert(changed.revision~=d.revision)
				assert(u.undo{revision=changed.revision}.revision==d.revision)
				assert(u.source()==before)`)
		})
	}
	// The same input must fail for a different occurrence of the repeat.
	wrong := strings.Replace(string(source), "kind=\"action\",path=amber", "kind=\"action\",path=moss", 1)
	raw, _ := json.Marshal(Args{"script": wrong, "params": Args{"screen": "inventory"}})
	if _, err = h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "inspectItem") {
		t.Fatal("wrong target was not reported", err)
	}
}
