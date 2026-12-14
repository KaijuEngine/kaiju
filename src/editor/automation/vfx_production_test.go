package automation

import "testing"

func TestVFXProduction(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `
 local f=kaiju.vfx
 local a=f.create{preset="campfire"}
 f.recipe{layer="Smoke",action="create",name="Plume"}
 f.patch{layer="Smoke",set={radius=.42}}
 f.recipe{layer="Smoke",action="update"}
 local b=f.compose{preset="silver-rain",layer="Ripples",group="Rain/West"}
 assert(#b.layers==#a.layers+2)
 assert(f.source():find("Rain/West/Silver threads",1,true))
 f.patch{layer="Smoke",set={group="Chimney",locked=true}}
 assert(f.source():find("Chimney",1,true))
 f.patch{layer="Smoke",set={locked=false}}
 f.recipe{layer="Smoke",action="detach"}
 `)
}
