package materials

import (
	"strings"
	"testing"
)

func TestCameraDomain(t *testing.T) {
	d := New("test", DomainCamera)
	d.Nodes = []Node{
		Apply("uv", "screen_uv"), Apply("dt", "frame_delta"), Apply("size", "pixel_size"),
		Apply("clock", "time"), Apply("shift", "mul", "size", "clock"), Apply("coord", "add", "uv", "shift"),
		Apply("last", "history_color", "coord"), Apply("valid", "history_valid"), Apply("in", "previous_pass", "uv"),
		Apply("depth", "camera_depth", "uv"), Apply("weight", "select", "valid", "dt", "depth"), Apply("out", "mix", "in", "last", "weight")}
	d.Outputs["color"] = "out"
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := p.Emit(CameraGLSL{})
	if err != nil {
		t.Fatal(err)
	}
	if !p.CameraHistory() || len(sources) != 1 || sources[0].Stage != Compute || !strings.Contains(sources[0].Code, "frameDelta") || len(sources[0].Lines) == 0 {
		t.Fatal("incomplete camera program")
	}
	if _, err = p.Emit(GLSL{}); err == nil {
		t.Error("portable backend accepted camera domain")
	}
	d.Domain = DomainUnlit
	if _, err = Compile(d); err == nil {
		t.Error("screen-only inputs in a mesh graph")
	}
	d.Domain = DomainCamera
	d.Outputs["opacity"] = "depth"
	if _, err = Compile(d); err == nil {
		t.Error("camera opacity output accepted")
	}
	if AllowedInDomain(DomainCamera, "index") || AllowedInDomain(DomainCamera, "sample_level") {
		t.Fatal("incompatible inputs in camera palette")
	}
}
