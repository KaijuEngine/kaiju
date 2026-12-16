package materialstudio

import (
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func cameraPreset(id string) m.Document {
	d := m.New("Camera Effect", m.DomainCamera)
	d.Nodes = []m.Node{m.Apply("screen", "screen_uv"), m.Apply("current", "previous_pass", "screen")}
	d.Outputs["color"] = "current"
	if id == "camera-echo" {
		d.Name = "Depth Echo"
		d.Parameters = []m.Parameter{
			{ID: "feedback", Label: "Feedback", Type: m.Float, Default: []matrix.Float{.72}, Range: &[2]matrix.Float{0, .95}},
			{ID: "reach", Label: "Depth range", Type: m.Float, Default: []matrix.Float{15}, Range: &[2]matrix.Float{.1, 100}},
		}
		d.Nodes = append(d.Nodes,
			m.Node{ID: "feedback", Op: "param", Ref: "feedback"}, m.Node{ID: "reach", Op: "param", Ref: "reach"},
			m.Apply("depth", "camera_depth", "screen"), m.Constant("zero", m.Float, 0),
			m.Apply("near", "one_minus", "distance"), m.Apply("distance", "smoothstep", "zero", "reach", "depth"),
			m.Apply("opaque", "greater", "depth", "zero"), m.Apply("available", "history_valid"), m.Apply("show", "and", "opaque", "available"),
			m.Apply("weight", "mul", "near", "feedback"), m.Apply("mask", "select", "show", "weight", "zero"),
			m.Apply("clock", "time"), m.Apply("wave", "sin", "clock"), m.Constant("radius", m.Float, 3),
			m.Apply("shift", "mul", "wave", "radius"), m.Apply("texel", "pixel_size"), m.Apply("offset", "mul", "texel", "shift"),
			m.Apply("sampleUV", "add", "screen", "offset"), m.Apply("last", "history_color", "sampleUV"),
			m.Apply("echo", "mix", "current", "last", "mask"))
		d.Outputs["color"] = "echo"
	}
	return d
}
