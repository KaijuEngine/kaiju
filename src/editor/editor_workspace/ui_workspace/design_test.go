package ui_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/matrix"
)

func TestTimelineKeys(t *testing.T) {
	const source = `<kui version="1"><style>
	@keyframes fade { to {opacity:1} from {opacity:0} 12.5% {opacity:.25; color:red} }
	@keyframes another { 0% {opacity:0} }
	</style><body key="root"/></kui>`
	doc, err := kui.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	keys := timelineKeys(authoring.DesignRules(source, doc), "fade")
	if len(keys) != 4 || keys[0].selector != "from" || keys[1].offset != 12.5 || keys[2].property != "color" || keys[3].selector != "to" {
		t.Fatal(keys)
	}
}

func TestDesignThemes(t *testing.T) {
	const source = `<kui version="1"><style>
:root {--accent: #ff6600; --rim: var(--accent); color: black;}
[data-ui-theme="night"] {--accent:#88ccff;}
[data-ui-theme="bright"] {--ground:#ffffff;}
@media (max-width: 640px) { :root { --accent:#33ff00; } }
</style><body key="root"/></kui>`
	d, err := kui.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	rules := authoring.DesignRules(source, d)
	themes, tokens := designTokens(rules, "night")
	if !slices.Equal(themes, []string{"", "night", "bright"}) || len(tokens) != 2 || tokens["--accent"] != "#88ccff" {
		t.Fatal(themes, tokens)
	}
	want, _ := matrix.ColorFromHexString("#88ccff")
	if got := designColor("var(--rim)", tokens, matrix.ColorWhite()); got.AsColor8() != want.AsColor8() {
		t.Fatal(got, want)
	}
	tokens["--accent"] = "var(--rim)"
	for _, value := range []string{"var(--accent)", "url(icon.png)", "red; padding:10px"} {
		if got := designColor(value, tokens, matrix.ColorWhite()); got != matrix.ColorWhite() {
			t.Fatal(value, got)
		}
	}
}

func TestDesignStyleRouting(t *testing.T) {
	w := &UIWorkspace{}
	w.design.state, w.design.maxWidth = "hover", 720
	keys := []string{"name", "price"}
	edits := w.styleEdits(keys, "color", "var(--accent)")
	if len(edits) != 2 || edits[0].Key != "name" || edits[1].Key != "price" || edits[1].MaxWidth != 720 || edits[1].State != "hover" {
		t.Fatal(edits)
	}
	w.design.selector = ".reward"
	edits = w.styleEdits(keys, "color", "")
	if len(edits) != 1 || edits[0].Key != "" || edits[0].Selector != ".reward" || edits[0].Op != "erase" {
		t.Fatal(edits)
	}
	w.design.stamp = []designProperty{{"background-color", "#fff"}, {"border-radius", "6px"}}
	stamp := w.stampEdits(keys)
	if len(stamp) != 4 || stamp[0].Key != "name" || stamp[3].Key != "price" || stamp[3].Selector != "" {
		t.Fatal(stamp)
	}
	for property, group := range map[string]int{"background-image": 0, "font-size": 1, "grid-template-columns": 2, "transition": 3, "onclick": -1} {
		if got := brushGroup(property); got != group {
			t.Fatal(property, got)
		}
	}
}

func TestDesignScrubbing(t *testing.T) {
	for _, v := range []struct {
		name, raw string
		delta     int
		want      string
	}{
		{"width", "50%", 3, "53%"},
		{"font-size", "1.25rem", 2, "1.35rem"},
		{"opacity", ".25", 80, "1.00"},
		{"opacity", "75%", 60, "100%"},
		{"gap", "2px", -4, "0px"},
		{"left", "0", -2, "-2px"},
		{"padding", "2px 3px", 1, ""},
		{"height", "calc(50% + 4px)", 2, ""},
		{"width", "var(--sidebar)", 2, ""},
	} {
		got, ok := scrubValue(v.name, v.raw, v.delta)
		if got != v.want || ok != (v.want != "") {
			t.Fatal(v, got, ok)
		}
	}
}

func TestDesignMotionPresets(t *testing.T) {
	for effect, count := range map[string]int{"Reveal": 2, "Rise": 4, "Pop": 5} {
		edits := motionPreset("intro", effect)
		if len(edits) != count || edits[0].Selector != "0%" || edits[1].Selector != "100%" {
			t.Fatal(effect, edits)
		}
		for _, e := range edits {
			if e.Timeline != "intro" || e.Op != "rule" {
				t.Fatal(e)
			}
		}
	}
}

func TestDesignGradientFields(t *testing.T) {
	angle, first, last, ok := gradientFields("linear-gradient(125deg, var(--start) 20%, rgb(255,0,0))")
	if !ok || angle != "125" || first != "var(--start) 20%" || last != "rgb(255,0,0)" {
		t.Fatal(angle, first, last, ok)
	}
	if _, _, _, ok := gradientFields("linear-gradient(red, blue, green)"); ok {
		t.Fatal("unexpected conversion of a complex gradient")
	}
}
