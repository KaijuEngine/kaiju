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

func TestPrincipledTransmissionSocket(t *testing.T) {
	var m Material
	err := json.Unmarshal([]byte(`{"alphaLinked":true,"nodes":[
		{"type":"OUTPUT_MATERIAL","name":"out","is_active_output":true,"inputs":{"Surface":{"node":"surface","output":"BSDF"}}},
		{"type":"BSDF_PRINCIPLED","name":"surface","inputs":{
			"Base Color":{"node":"paint","output":"Color"},"Alpha":{"node":"paint","output":"Alpha"},
			"Metallic":0,"Roughness":0.75,"Normal":[0,0,0],
			"Transmission Weight":{"node":"backlight","output":"Color"}}},
		{"type":"TEX_IMAGE","name":"paint","path":"color.tif","colorSpace":"sRGB"},
		{"type":"TEX_IMAGE","name":"backlight","path":"leaf.jpg","colorSpace":"sRGB"}
	]}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := m.Surface(); err != nil || !s.TransmissionSRGB || s.Transmission != "leaf.jpg" {
		t.Fatalf("transmission link %+v, error %v", s, err)
	}
	m.Nodes[3] = json.RawMessage(`{"type":"TEX_IMAGE","name":"backlight","path":"../outside.jpg","colorSpace":"sRGB"}`)
	if _, err := m.Surface(); err == nil {
		t.Fatal("accepted non-local transmission image")
	}
	for _, input := range []string{"0.75", "1.2", "null"} {
		m.Nodes[1] = json.RawMessage(`{"type":"BSDF_PRINCIPLED","name":"surface","inputs":{
			"Base Color":{"node":"paint","output":"Color"},"Alpha":{"node":"paint","output":"Alpha"},
			"Metallic":0,"Roughness":0.75,"Normal":[0,0,0],"Transmission Weight":` + input + `}}`)
		s, err := m.Surface()
		if input == "0.75" {
			if err != nil || s.TransmissionWeight != .75 || s.Transmission != "" {
				t.Fatalf("constant transmission %+v, error %v", s, err)
			}
		} else if err == nil {
			t.Errorf("accepted invalid transmission weight %s", input)
		}
	}
}
