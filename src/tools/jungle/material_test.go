package jungle

import (
	"encoding/json"
	"testing"
)

func TestPrincipledMapsFollowActiveSurface(t *testing.T) {
	var m Material
	err := json.Unmarshal([]byte(`{"nodes":[
		{"type":"OUTPUT_MATERIAL","name":"out","is_active_output":true,"inputs":{"Surface":{"node":"surface","output":"BSDF"}}},
		{"type":"BSDF_PRINCIPLED","name":"surface","inputs":{
			"Base Color":{"node":"paint","output":"Color"},
			"Metallic":0,"Roughness":{"node":"r","output":"Color"},"Normal":{"node":"map","output":"Normal"}}},
		{"type":"NORMAL_MAP","name":"map","space":"TANGENT","inputs":{"Color":{"node":"n","output":"Color"}}},
		{"type":"TEX_IMAGE","name":"paint","path":"101.jpg","colorSpace":"sRGB"},
		{"type":"TEX_IMAGE","name":"n","path":"102.png","colorSpace":"sRGB"},
		{"type":"TEX_IMAGE","name":"r","path":"103.png","colorSpace":"Non-Color"},
		{"type":"TEX_IMAGE","name":"unconnected","path":"unused_BaseColor.png","colorSpace":"sRGB"}
	]}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	want := PBRMaps{BaseColor: "101.jpg", Normal: "102.png", Roughness: "103.png"}
	if maps, err := m.PBRMaps(); err != nil || maps != want {
		t.Fatalf("maps %+v, error %v", maps, err)
	}
	m.AlphaLinked = true
	if _, err := m.PBRMaps(); err == nil {
		t.Fatal("accepted an unspecified opacity source")
	}
	m.Nodes[1] = json.RawMessage(`{"type":"BSDF_PRINCIPLED","name":"surface","inputs":{
		"Base Color":{"node":"paint","output":"Color"},"Alpha":{"node":"paint","output":"Alpha"},
		"Metallic":0,"Roughness":{"node":"r","output":"Color"},"Normal":{"node":"map","output":"Normal"}}}`)
	if maps, err := m.PBRMaps(); err != nil || maps != want {
		t.Fatalf("cutout maps %+v, error %v", maps, err)
	}
	m.Nodes[5] = json.RawMessage(`{"type":"TEX_IMAGE","name":"r","path":"../outside.png","colorSpace":"Non-Color"}`)
	if _, err := m.PBRMaps(); err == nil {
		t.Fatal("accepted non-local image")
	}
}
