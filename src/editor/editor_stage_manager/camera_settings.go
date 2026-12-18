package editor_stage_manager

import (
	"math"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
)

// CameraSettings accepts both generated editor bindings and native components.
func CameraSettings(data *entity_data_binding.EntityDataEntry) engine_entity_data_camera.CameraEntityData {
	c := engine_entity_data_camera.NewCameraDataBinding()
	if data == nil {
		return c
	}
	c.Width = cameraPreviewFieldFloat(data, "Width", 0)
	c.Height = cameraPreviewFieldFloat(data, "Height", 0)
	c.FOV = cameraPreviewFieldFloat(data, "FOV", 60)
	c.NearPlane = cameraPreviewFieldFloat(data, "NearPlane", .01)
	c.FarPlane = cameraPreviewFieldFloat(data, "FarPlane", 500)
	c.Type = engine_entity_data_camera.CameraType(cameraPreviewFieldInt(data, "Type", 0))
	c.FitViewport, _ = data.FieldValueByName("FitViewport").(bool)
	c.IsMainCamera, _ = data.FieldValueByName("IsMainCamera").(bool)
	c.ReferenceWidth = int32(cameraPreviewFieldInt(data, "ReferenceWidth", 0))
	c.ReferenceHeight = int32(cameraPreviewFieldInt(data, "ReferenceHeight", 0))
	c.FitMode = engine_entity_data_camera.CameraFit(cameraPreviewFieldInt(data, "FitMode", 0))
	c.PixelsPerUnit = cameraPreviewFieldFloat(data, "PixelsPerUnit", 100)
	c.SafeArea = cameraPreviewFieldFloat(data, "SafeArea", 0)
	c.FrameGuides, _ = data.FieldValueByName("FrameGuides").(bool)
	c.PixelPerfect, _ = data.FieldValueByName("PixelPerfect").(bool)
	c.IntegerScale, _ = data.FieldValueByName("IntegerScale").(bool)
	c.Overscan, _ = data.FieldValueByName("Overscan").(bool)
	c.SnapCamera, _ = data.FieldValueByName("SnapCamera").(bool)
	c.SnapSprites, _ = data.FieldValueByName("SnapSprites").(bool)
	return c
}

func cameraPreviewFieldFloat(data *entity_data_binding.EntityDataEntry, name string, fallback matrix.Float) matrix.Float {
	if data == nil {
		return fallback
	}
	switch v := data.FieldValueByName(name).(type) {
	case float32:
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return fallback
		}
		return matrix.Float(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fallback
		}
		return matrix.Float(v)
	default:
		return fallback
	}
}

func cameraPreviewFieldInt(data *entity_data_binding.EntityDataEntry, name string, fallback int) int {
	if data == nil {
		return fallback
	}
	switch v := data.FieldValueByName(name).(type) {
	case engine_entity_data_camera.CameraFit:
		return int(v)
	case engine_entity_data_camera.CameraType:
		return int(v)
	case int:
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return int(v)
	default:
		return fallback
	}
}
