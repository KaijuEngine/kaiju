package rendering

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"unsafe"

	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/spirv"
)

const CameraProgramVersion = 1

func ReadCameraProgram(raw []byte) (*lighting.CameraProgram, error) {
	var asset struct{ Camera *lighting.CameraProgram }
	if err := json.Unmarshal(raw, &asset); err != nil {
		return nil, err
	}
	if err := ValidateCameraProgram(asset.Camera); err != nil {
		return nil, err
	}
	return asset.Camera, nil
}

// The generated pass uses a subset of the camera resolve layout. Optimizing
// unused inputs away is allowed, adding an incompatible binding is not.
func ValidateCameraProgram(p *lighting.CameraProgram) error {
	if p == nil || p.Version != CameraProgramVersion {
		return fmt.Errorf("expected a saved Material Studio Camera Effect")
	}
	if len(p.Code) > 2<<20 || fmt.Sprintf("%x", sha256.Sum256(p.Code)) != p.SHA256 {
		return fmt.Errorf("invalid Camera Effect module, rebuild the asset")
	}
	group, err := reflectStage("Compute", spirv.Compute, p.Code)
	if err != nil {
		return err
	}
	if group.WorkGroups != [3]uint32{8, 8, 1} || group.PushConstant == nil || group.PushConstant.End > uint64(unsafe.Sizeof(cameraPush{})) {
		return fmt.Errorf("incompatible camera workgroup or push constants")
	}
	output := false
	for _, l := range group.Layouts {
		if l.Set == 0 {
			switch l.Binding {
			case 0:
				if l.Kind == spirv.UniformBuffer && l.Count == 1 && l.Block != nil && l.Block.End <= uint64(unsafe.Sizeof(GlobalShaderData{})) {
					continue
				}
			case 1:
				if l.Kind == spirv.CombinedImageSampler && l.Count == 4 && l.Image != nil && l.Image.Dim == "2D" && !l.Image.Arrayed && !l.Image.Multisampled {
					continue
				}
			case 3:
				if l.Kind == spirv.StorageBuffer && l.Count == 1 && l.Block != nil && l.Block.RuntimeStride == 8 {
					output = true
					continue
				}
			}
		}
		return fmt.Errorf("incompatible camera descriptor %d:%d", l.Set, l.Binding)
	}
	if !output {
		return fmt.Errorf("missing camera image storage")
	}
	return nil
}
