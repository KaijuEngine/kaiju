package authoring

import (
	"encoding/json"
	"os/exec"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/rendering"
)

func TestCameraEffectPublish(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires Vulkan SDK")
	}
	for _, preset := range []string{"camera-effect", "camera-echo"} {
		s, err := ms.FromPreset(preset)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := CookStudio(t.Context(), s, "example")
		if err != nil {
			t.Fatal(err)
		}
		program, err := rendering.ReadCameraProgram(raw)
		if err != nil || program.History != (preset == "camera-echo") {
			t.Fatal(preset, err)
		}
		opened, err := ms.ReadSource(raw)
		if err != nil || ms.Revision(opened) != ms.Revision(s) {
			t.Fatal("editable source lost", err)
		}
		var mesh rendering.MaterialData
		if err := json.Unmarshal(raw, &mesh); err != nil || mesh.Camera == nil {
			t.Fatal("camera asset was not recognized", err)
		}
		if _, err := mesh.Compile(nil, nil); err == nil {
			t.Fatal("camera program accepted as mesh material")
		}
		program.Code[0] ^= 1
		if rendering.ValidateCameraProgram(program) == nil {
			t.Fatal("accepted damaged SPIR-V")
		}
	}
}
