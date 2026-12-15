// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/rendering/textures"
)

func TestMaterialPaintRegionMCP(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material
	local d=m.create{preset='toon-glass'}
	local s={points={{-.1,.95},{.1,.05}},wrapV=true,pressure={.4,1},radius=.08,strength=1,hardness=.4,spacing=.25}
	assert(not pcall(m.paint,{mask={layer='layer.highlight',origin={-1},tiles={2,1},strokes={s}}}))
	assert(not pcall(m.paint,{mask={layer='layer.highlight',origin={-1,0},tiles={2,1,3},strokes={s}}}))
	assert(not pcall(m.paint,{mask={layer='layer.highlight',origin={-1,0},tiles={0,0},strokes={s}}}))
	local a=m.paint{mask={layer='layer.highlight',resolution=512,origin={-1,0},tiles={2,1},strokes={s}}}
	assert(a.revision~=d.revision)
	local b=m.paint{mode='append',revision=a.revision,mask={layer='layer.highlight',strokes={s}}}
	assert(not pcall(m.paint,{mode='resize',revision=a.revision,mask={layer='layer.highlight',resolution=128}}))
	local c=m.paint{mode='resize',revision=b.revision,mask={layer='layer.highlight',resolution=256,tiles={17,1}}}
	local info=m.inspect{compact=true}
	assert(info.source==nil and info.revision==c.revision)
	local mask=info.masks[1]
	assert(mask.width==4352 and mask.height==256 and mask.strokes==2 and mask.origin[1]==-1 and #mask.pages==2)
	assert(m.validate().valid)
	m.save{path='Content/Paint.material'}`)
	run(t, h, `local m=kaiju.material
	local d=m.open{path='Content/Paint.material',compact=true}
	assert(d.masks[1].strokes==2 and #d.masks[1].pages==2 and d.source==nil)
	assert(m.validate().valid)`)
}

func TestMaterialClipBakeMCP(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	studioSDK(t)
	o := studioMovingQuad(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	res := run(t, h, `local m=kaiju.material
	m.create{name="Walking dye"}
	m.patch{edits={
		{op='node.add',node={id='point',op='position'}},
		{op='node.add',node={id='pos',op='xyz',args={'point'}}},
		{op='node.add',node={id='rgb',op='rgb',args={'pos'}}},
		{op='connect',target='@output',pin='color',source='rgb'}
	}}
	local recipe={kind='uv',node='rgb',mesh='walking',clip='Missing',padding=0,
		time=.25,frames=3,fps=2,columns=2,width=7,height=5,format='rgba16f',
		loopClip=true,rootMotion=true}
	assert(not pcall(m.bake,{recipe=recipe}))
	recipe.clip=m.clips{mesh='walking'}.clips[1].name
	local result=m.bake{recipe=recipe}
	assert(result.recipe.padding==0 and result.recipe.clip=='Walk')
	assert(m.validate().valid)
	m.publish{path='Content/WalkingBake.material'}`)
	id := res.Data.(Args)["action"].(Args)["id"].(string)
	state, _, _, err := o.Current.OpenStudio(id)
	if err != nil {
		t.Fatal(err)
	}
	if state.Quality == nil || state.Quality.Dependencies["walking"] == "" {
		t.Fatal("missing rig dependency")
	}
	found := false
	for key := range state.Quality.Dependencies {
		if key == "walking" {
			continue
		}
		raw, err := o.Current.StudioTexture(textures.BakedData + key)
		if err != nil {
			t.Fatal(err)
		}
		pixels, w, h, err := textures.DecodeBaked(raw)
		if err != nil || w != 14 || h != 10 {
			t.Fatal(w, h, err)
		}
		// Z follows half a cubic smoothstep. The third frame loops and
		// the unused fourth cell must repeat it rather than advance again.
		for y := range h {
			for x := range w {
				want := [4]float32{.078125, .421875, .078125, .078125}[(y/5)*2+x/7]
				if got := pixels[(y*w+x)*4+2]; got != want {
					t.Fatalf("at %d,%d Z = %g, want %g", x, y, got, want)
				}
			}
		}
		found = true
	}
	if !found {
		t.Fatal("no published atlas")
	}
	run(t, h, `local m=kaiju.material
	m.open{path='Content/WalkingBake.material'}
	local r=m.quality().recipe
	assert(r.padding==0 and r.loopClip and r.rootMotion and r.clip=='Walk')
	assert(m.bake{rebake=true}.recipe.clip=='Walk')
	m.bake{restore=true}
	assert(m.profile().textureSamples==0)`)
}

func TestMaterialAtlasPublication(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	res := run(t, h, `local m=kaiju.material
	m.create{name="Timed wash"}
	m.patch{edits={
		{op='node.add',node={id='tick',op='time'}},
		{op='node.add',node={id='coords',op='uv'}},
		{op='node.add',node={id='u',op='x',args={'coords'}}},
		{op='node.add',node={id='rgb',op='color',args={'u','tick','u'}}},
		{op='connect',target='@output',pin='color',source='rgb'}
	}}
	local b=m.bake{recipe={kind='uv',node='rgb',time=2,frames=3,fps=4,columns=2,width=9,height=7,format='rgba16f'}}
	local t=b.after.textures[1]
	assert(t.width==18 and t.height==14 and t.storage=='rgba16f' and t.bytes==2640)
	assert(m.validate().valid)
	m.publish{path='Content/Timed.material'}`)
	id := res.Data.(Args)["action"].(Args)["id"].(string)
	state, _, _, err := o.Current.OpenStudio(id)
	if err != nil {
		t.Fatal(err)
	}
	if !state.IsAlternative() || len(state.Quality.Dependencies) != 1 {
		t.Fatal("missing bake source or texture dependency")
	}
	for key := range state.Quality.Dependencies {
		cc, err := o.Current.Cache.Read(key)
		if err != nil || !strings.HasSuffix(cc.Path, ".ktx") || cc.Product != "" {
			t.Fatal(cc, err)
		}
		raw, err := os.ReadFile(filepath.Join(root, cc.Path))
		if err != nil {
			t.Fatal(err)
		}
		pixels, w, h, err := textures.DecodeBaked(raw)
		if err != nil || w != 18 || h != 14 || pixels[1] != 2 || pixels[9*4+1] != 2.25 {
			t.Fatal(w, h, err)
		}
		preview, err := appendTexture(o.Current, nil, textures.BakedData+key)
		if err != nil || len(preview) != 2+18*14 {
			t.Fatal("missing headless preview", err)
		}
	}
	run(t, h, `local m=kaiju.material
	m.open{path='Content/Timed.material'}
	assert(m.validate().valid and m.quality().recipe.fps==4)
	local b=m.bake{rebake=true}
	assert(b.after.textures[1].storage=='rgba16f')
	m.bake{restore=true}
	assert(m.profile().textureSamples==0)`)
}
