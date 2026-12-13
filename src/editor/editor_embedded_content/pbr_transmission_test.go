package editor_embedded_content

import (
	"fmt"
	"math/bits"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/registry/shader_data_registry"
)

func TestPBRTransmissionFlag(t *testing.T) {
	const flag = shader_data_registry.ShaderDataPBRFlagTransmission
	const reserved = shader_data_registry.ShaderDataStandardFlagOutline |
		shader_data_registry.ShaderDataStandardOutlineGroupMask |
		shader_data_registry.ShaderDataStandardFlagEnable
	if bits.OnesCount32(flag) != 1 || flag&reserved != 0 {
		t.Fatalf("invalid PBR transmission bit %#x", flag)
	}
	sd := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
	if sd.Flags&flag != 0 {
		t.Fatal("legacy masks must ignore unused metallic-roughness alpha")
	}
	shader_data_registry.StandardShaderDataFlagsSet(sd, flag)
	shader_data_registry.StandardShaderDataOutlineGroupSet(sd, 31)
	shader_data_registry.StandardShaderDataOutlineGroupSet(sd, 0)
	if sd.Flags&flag == 0 {
		t.Fatal("editor selection cleared PBR transmission")
	}

	source, err := os.ReadFile("editor_content/renderer/src/pbr.frag")
	if err != nil {
		t.Fatal(err)
	}
	decl := fmt.Sprintf("const uint transmissionFlag = 1u << %d;", bits.TrailingZeros32(flag))
	if !strings.Contains(string(source), decl) || !strings.Contains(string(source), "fragFlags & transmissionFlag") {
		t.Fatalf("masked PBR must guard transmission with shader data flag %#x", flag)
	}
}
