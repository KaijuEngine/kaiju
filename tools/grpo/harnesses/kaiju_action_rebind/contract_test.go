package gameplay

import (
	"kaijuengine.com/platform/hid"
	"testing"
)

func TestContract(t *testing.T) {
	c := hid.ActionConfig{{Name: "use", Bindings: []hid.Binding{{Key: "A"}}}}
	if _, e := Rebind(c, "use", "A"); e != nil {
		t.Fatal(e)
	}
}
