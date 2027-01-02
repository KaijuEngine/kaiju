package gameplay

import (
	"kaijuengine.com/platform/hid"
	"testing"
)

func TestRegression(t *testing.T) {
	c := hid.ActionConfig{{Name: "next", RepeatInterval: .25, Bindings: []hid.Binding{{Key: "A"}}}, {Name: "use", Bindings: []hid.Binding{{Key: "B"}}}}
	r, e := Rebind(c, "next", "C")
	if e != nil || r[0].Bindings[0].Key != "C" || r[0].RepeatInterval != .25 {
		t.Fatal(e)
	}
	r[1].Bindings[0].Key = "D"
	if c[0].Bindings[0].Key != "A" || c[1].Bindings[0].Key != "B" {
		t.Error("alias")
	}
	for _, p := range [][2]string{{"other", "A"}, {"next", "not-a-key"}} {
		if v, e := Rebind(c, p[0], p[1]); v != nil || e == nil {
			t.Error(p)
		}
	}
}
