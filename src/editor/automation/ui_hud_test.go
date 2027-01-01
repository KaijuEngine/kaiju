// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/scripting"
)

func TestUIStudioHUDRequirements(t *testing.T) {
	for _, r := range []StudioRequirement{
		{Kind: "hud", Path: "root"},
		{Kind: "hud", Min: new(.9)},
		{Kind: "hud", Min: new(22.0)},
		{Kind: "hud", Max: new(4.5)},
	} {
		if err := r.validate(); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	item := verificationCase()
	item.Requirements = []StudioRequirement{{Kind: "hud"}, {Kind: "hud"}}
	if err := item.Validate(); err == nil {
		t.Fatal("duplicate HUD requirements")
	}
	item.Requirements = item.Requirements[:1]
	item.View.Seconds = 9
	item.View.Backdrop = "city"
	opt := scenarioCheckOptions{Resolutions: []studioResolution{{240, 400, new(2.0)}, {1024, 640, nil}}}
	cases, err := opt.sweep(item)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0].View != (StudioView{Width: 240, Height: 400, DPR: 2, Seconds: 9, Backdrop: "city"}) || cases[1].View.DPR != 1.5 || cases[1].View.Height != 640 || item.View.Width != 320 {
		t.Fatal(cases, item)
	}
}

const hudTrial = `local u=kaiju.ui
local d=u.create{path="Content/UI/HUD.kui",source=[[<kui version="1">
<style>body{margin:0;background-color:#000000}div{width:180px;height:44px;color:#ffffff;background-color:#000000}</style>
<body key="root"><div key="score">Score</div></body></kui>]]}
local s={name="HUD",view={width=320,height=180,dpr=1},requirements={{kind="hud",min=4.5}}}
`

func TestUIStudioHUDSessionGuards(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	for _, tc := range []struct{ input, part string }{
		{"resolutions={{width=240,height=300}},widths={320}", "choose widths or resolutions"},
		{"resolutions={{width=240,height=300},{width=999,height=320,dpr=0.5}}", "resolution 2"},
		{"resolutions={{width=240}}", "resolution 1"},
		{"resolutions={{width=240,height=300,dpr=0}}", "resolution 1"},
		{"resolutions={{width=240,height=300,bogus=5}}", "bogus"},
	} {
		payload, _ := json.Marshal(Args{"script": hudTrial + "return u.check{revision=d.revision,scenario=s," + tc.input + "}"})
		if _, err := h(t.Context(), "execute", payload); err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Fatal(tc.input, err)
		}
	}
}

func TestUIStudioHUDSessionVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	_, o := contentProject(t)
	s := Session("headless", o, Permissions{})
	// The sweep and contrast edit start three separate Vulkan workers.
	s.ExecuteTimeout = 3 * scripting.DefaultTimeout
	run(t, s.Handler(), hudTrial+`
 local r=u.check{revision=d.revision,scenario=s,resolutions={{width=240,height=400,dpr=2},{width=640,height=360}}}
 assert(#r.reports==2 and r.unverified==0 and r.views[1].dpr==2 and r.views[2].dpr==1)
 assert(r.reports[1].hudChecked==1 and not r.reports[1].compared)
 assert(r.passed, r.reports[1].failures[1] and r.reports[1].failures[1].message or "landscape failed")
 local p=u.patch{revision=d.revision,edits={{op="css",selector="div",name="color",value="#222222"}}}
 local fail=u.check{revision=p.revision,scenario=s}
 assert(not fail.passed and fail.unverified==0 and fail.reports[1].failures[1].kind=="hud.contrast")
 assert(fail.reports[1].failures[1].path=="root/score")
 `)
}
