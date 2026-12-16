package automation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestCameraEffectVulkanHeadless(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local m=kaiju.material
 m.create{preset="camera-effect"}
 m.patch{edits={
 {op="node.add",node={id="u",op="x",args={"screen"}}},
 {op="node.add",node={id="clock",op="time"}},
 {op="node.add",node={id="gradient",op="color",args={"u","clock","u"}}},
 {op="node.add",node={id="valid",op="history_valid"}},
 {op="node.add",node={id="result",op="select",args={"valid","gradient","current"}}},
 {op="connect",target="@output",pin="color",source="result"}}}
 m.preview{}`)
	r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"studio","width":192,"height":128,"time":0.75,"settle":5}`))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(r.PNG))
	if err != nil {
		t.Fatal(err)
	}
	left, g, _, _ := img.At(2, 3).RGBA()
	right, g2, _, _ := img.At(189, 124).RGBA()
	if left > 0x3000 || right < 0xf000 || g < 0x9000 || g != g2 {
		t.Fatalf("expected full-frame UV gradient and constant time, got %x %x %x %x", left, g, right, g2)
	}
}

func TestCameraEffectSaveAndBind(t *testing.T) {
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	example, err := os.ReadFile("../../../docs/examples/automation/camera_effect.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, `local inputs={}
 for _,op in ipairs(kaiju.material.operations{domain="camera"}) do inputs[op.name]=true end
 assert(inputs.screen_uv and inputs.previous_pass and inputs.time and inputs.history_color and inputs.camera_depth and not inputs.normal and not inputs.light)`)
	run(t, h, string(example))
	run(t, h, `local m=kaiju.material
 m.create{preset="camera-echo"}
 m.patch{edits={{op="set",id="feedback",value=.63}}}
 m.save{path="Content/Echo.material"}`)
	run(t, h, `local d=kaiju.material.open{path="Content/Echo.material"}
 assert(d.id and kaiju.material.profile{}.history)
 kaiju.render.configure{post={enabled=true,passes={{id="a",effect="blur"},{id="echo",effect="cameraEffect",asset=d.id,params={mix=.65}},{id="g",effect="filmGrain"}}}}
 kaiju.render.save{}`)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h = Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	run(t, h, `local m=kaiju.material
 local graph=m.open{path="Content/Echo.material"}
 local p=kaiju.render.settings().effective.post.passes
 assert(#p==3 and p[2].asset==graph.id and p[2].params.mix==.65 and p[3].id=="g")
 assert(m.validate{}.valid and m.compile{}.backend=="camera")`)
	studioMustFail(t, h, `kaiju.render.configure{post={passes={{id="bad",effect="cameraEffect"}}}}`, "saved Camera Effect material ID")
}
