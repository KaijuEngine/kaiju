package automation

import (
	"os"
	"testing"
)

func TestVFXProceduralExample(t *testing.T) {
	_, project := contentProject(t)
	h := Session("headless", project, Permissions{}).Handler()
	sample, err := os.ReadFile("../../../docs/examples/automation/vfx-procedural.lua")
	if err != nil {
		t.Fatal(err)
	}
	if len(run(t, h, string(sample)).PNG) == 0 {
		t.Fatal("missing Silkwing contact sheet")
	}
	run(t, h, `
 local f=kaiju.vfx
 local dust=f.inspect{layer="Golden dust"}.layer
 assert(dust.motion[1].type=="morph" and #dust.motion[1].points==48)
 assert(dust.appearance.sizeKeys[1].ease=="bezier" and dust.appearance.sizeKeys[2].time==0.75)
 assert(f.inspect{layer="Right scales"}.layer.emission.shape=="surface")`)
}
