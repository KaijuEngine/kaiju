package style

import "testing"

func TestShorthandAndLonghandCascade(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   map[string]string
	}{
		{"border:solid #2A303B 1px;border-bottom-width:0px", map[string]string{"border-top-width": "1px", "border-bottom-width": "0px", "border-bottom-color": "#2A303B", "border-bottom-style": "solid"}},
		{"border:none;border-left-style:solid", map[string]string{"border-top-width": "0", "border-left-width": "medium"}},
		{"border:3px solid red;border-bottom-style:hidden", map[string]string{"border-top-width": "3px", "border-bottom-width": "0"}},
		{"border-bottom:1px solid red;border-bottom-width:0", map[string]string{"border-bottom-style": "solid", "border-bottom-width": "0"}},
		{"border-bottom-width:0;border-bottom:solid 1px", map[string]string{"border-bottom-width": "1px", "border-bottom-color": "currentcolor"}},
		{"border-width:0;border-bottom:1px solid red", map[string]string{"border-top-width": "0", "border-bottom-width": "1px"}},
		{"border-radius:10px 20% / 7% 3px 4px;border-top-right-radius:8px", map[string]string{"border-top-left-radius": "10px 7%", "border-top-right-radius": "8px", "border-bottom-right-radius": "10px 4px", "border-bottom-left-radius": "20% 3px"}},
		{"border-radius:4px;border-radius:10px -3px", map[string]string{"border-top-left-radius": "4px", "border-top-right-radius": "4px"}},
		{"border-radius:4px;border-radius:10% / -3px", map[string]string{"border-top-left-radius": "4px"}},
		{"padding:1px 2px!important;padding-left:10px", map[string]string{"padding-left": "2px", "padding-top": "1px"}},
		{"margin-top:8px!important;margin:var(--box)", map[string]string{"margin-top": "8px", "margin-right": "2px", "margin-bottom": "1px"}},
	} {
		parts := Inline(tc.source)
		vars := Variables{"--box": ParseValues("1px 2px")}
		for i := range parts {
			parts[i] = parts[i].Resolve(vars)
		}
		got := map[string]string{}
		for _, r := range ComputeLonghands(parts) {
			got[r.Property] = r.Values.CSS()
			if r.Declaration == 0 {
				t.Fatal("lost source ordinal")
			}
		}
		for property, want := range tc.want {
			if got[property] != want {
				t.Errorf("%s: %s=%q want %s", tc.source, property, got[property], want)
			}
		}
	}
}
