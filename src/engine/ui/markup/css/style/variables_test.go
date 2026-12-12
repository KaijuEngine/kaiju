package style

import "testing"

func TestGridTracksAutoFill(t *testing.T) {
	g, err := ParseValues("repeat(auto-fill, minmax(132px, 1fr))").GridTracks()
	if err != nil || g.AutoFillMin.CSS() != "132px" || len(g.Tracks) != 0 {
		t.Fatalf("unexpected auto-fill tracks: %+v, %v", g, err)
	}
	for _, value := range []string{
		"repeat(auto-fill, 1fr)",
		"repeat(auto-fill, minmax(12px))",
		"repeat(auto-fill, minmax(12px, 1fr)) 1fr",
	} {
		if _, err := ParseValues(value).GridTracks(); err == nil {
			t.Errorf("unsupported repeat %q silently accepted", value)
		}
	}
}

func TestVariableOriginRollback(t *testing.T) {
	var declarations []Rule
	for _, sheet := range []struct {
		origin Origin
		css    string
	}{
		{OriginUserAgent, "--a:1px; --b:2px; --c:revert"},
		{OriginUser, "--a:3px; --b:revert!important"},
		{OriginAuthor, "--a:4px; --a:revert; --b:5px!important; --c:revert-layer"},
	} {
		for _, r := range Inline(sheet.css) {
			r.Origin = sheet.origin
			declarations = append(declarations, r)
		}
	}
	parent := Variables{"--c": ParseValues("6px")}
	vars := CascadeVariables(parent, Cascade(declarations))
	for name, want := range map[string]string{"--a": "3px", "--b": "2px", "--c": "6px"} {
		if got := vars[name].CSS(); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}

func TestVariableScopesCyclesAndFallbacks(t *testing.T) {
	parent := CascadeVariables(nil, Inline("--base:2px;--alias:var(--base);--Case:3px;--empty: ;--cycle:inherit"))
	local := CascadeVariables(parent, Inline("--base:10px;--a: var(--b, 1px);--b:var(--a);--c:var(--absent,var(--a,5px));--x:var(--Case,var(--x))"))
	for name, want := range map[string]string{"--base": "10px", "--alias": "2px", "--Case": "3px", "--empty": "", "--c": "5px"} {
		if v, ok := local[name]; !ok || v.CSS() != want {
			t.Errorf("%s = %v (%v), want %s", name, v, ok, want)
		}
	}
	for _, name := range []string{"--a", "--b", "--x", "--case", "--cycle"} {
		if _, ok := local[name]; ok {
			t.Errorf("%s should be invalid", name)
		}
	}
	for source, want := range map[string]string{
		"padding:var(--missing,var(--alias) var(--base))": "2px 10px",
		"width:calc(var(--base) * 2)":                     "calc(10px * 2)",
		"width:var(--Case)":                               "3px", "width:var(--case)": "unset",
		"width:var(--empty, 7px)": "unset", "width:var(--absent, nonsense)": "unset",
		"padding:1px var(--absent,)": "1px", "content:'var(--base)'": "'var(--base)'",
		"display:var(--base)": "unset", "position:var(--base)": "unset",
	} {
		r := Inline(source)[0]
		original := r.Values.CSS()
		got := r.Resolve(local)
		if got.Values.CSS() != want || r.Values.CSS() != original {
			t.Errorf("%s -> %q, want %q", source, got.Values.CSS(), want)
		}
	}
	if parent["--base"].CSS() != "2px" {
		t.Fatal("child modified parent")
	}
}

func TestStructuredDetails(t *testing.T) {
	v := ParseValues("url('a,b.png') 1 2, url(b.png), pointer")
	c, err := v.Cursor()
	if err != nil || len(c.Images) != 2 || c.Images[0] != (CursorImage{"a,b.png", 1, 2}) || c.Fallback != "pointer" {
		t.Fatal(c, err)
	}
	b, err := ParseValues("url(sheet.png) -10px 0 / 32px auto no-repeat #123").Background()
	if err != nil || b.Position[0].Num != -10 || b.Size[0].Num != 32 || b.Color[0].Str != "#123" {
		t.Fatal(b, err)
	}
	g, err := ParseValues("linear-gradient(45deg,red 10%,rgb(0 255 0 / 50%),blue)")[0].LinearGradient()
	if err != nil || len(g.Stops) != 3 || g.Stops[1].At != .55 || g.Stops[1].Color.RGBA != ([4]float32{0, 1, 0, .5}) {
		t.Fatal(g, err)
	}
	shadows, err := ParseValues("inset 1em 0 #abc,0 2px currentColor").Shadows()
	if err != nil || len(shadows) != 2 || shadows[0].X.Unit != "em" || !shadows[1].Color.Current {
		t.Fatal(shadows, err)
	}
	tracks, err := ParseValues("repeat(2, 1fr 2em) 4px").GridTracks()
	if err != nil || tracks.Count != 5 || tracks.Tracks[3].Unit != "em" {
		t.Fatal(tracks, err)
	}
	if start, end, err := ParseValues("2/span 3").GridLines(); err != nil || start != 2 || end != 5 {
		t.Fatal(start, end, err)
	}
	if ratio, ok := ParseValues("16 / 9").Ratio(); !ok || ratio != float32(16.0/9) {
		t.Fatal(ratio, ok)
	}
}
