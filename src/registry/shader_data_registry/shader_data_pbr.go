/******************************************************************************/
/* shader_data_pbr.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package shader_data_registry

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// ShaderDataPBRFlagTransmission enables thin-sheet transmission from the
// metallic-roughness texture's alpha channel for masked PBR in sky-lit views.
// Keep this bit in sync with transmissionFlag in pbr.frag.
const ShaderDataPBRFlagTransmission = StandardShaderDataFlags(1 << 1)

func init() {
	register(func() rendering.DrawInstance {
		return &ShaderDataPBR{
			ShaderDataBase: rendering.NewShaderDataBase(),
			VertColors:     matrix.ColorWhite(),
			MeRoEmAo:       matrix.NewVec4(1, 1, 0, 1),
			LightIds:       [...]int32{-1, -1, -1, -1},
		}
	}, "pbr")
}

type ShaderDataPBR struct {
	rendering.ShaderDataBase `visible:"false"`

	VertColors matrix.Color
	MeRoEmAo   matrix.Vec4
	Flags      StandardShaderDataFlags `visible:"false"`
	LightIds   [4]int32                `visible:"false"`
}

func (ShaderDataPBR) Size() int {
	return int(rendering.ShaderBaseDataSize +
		unsafe.Sizeof(ShaderDataPBR{}.VertColors) +
		unsafe.Sizeof(ShaderDataPBR{}.MeRoEmAo) +
		unsafe.Sizeof(ShaderDataPBR{}.Flags) +
		unsafe.Sizeof(ShaderDataPBR{}.LightIds))
}

func (s *ShaderDataPBR) SelectLights(lights rendering.LightsForRender) {
	selectPBRLights(&s.ShaderDataBase, &s.LightIds, lights)
}

func (s *ShaderDataPBR) ShadowOpacity() float32 { return s.VertColors[3] }

// SetTemporalMotionSlot tags a rigid PBR instance for temporal reconstruction.
// Assign each moving instance a stable slot 1..62. Zero is static. Use 63
// for deforming surfaces or overflow to reject history on those pixels.
func (s *ShaderDataPBR) SetTemporalMotionSlot(slot uint32) {
	slot = min(slot, rendering.TemporalMotionSlots)
	if slot == s.TemporalMotionSlot() {
		return
	}
	s.Flags = (s.Flags &^ (63 << 2)) | (slot << 2)
	if s.Flags&^ShaderDataStandardFlagEnable == 0 {
		s.Flags = 0
	} else {
		s.Flags |= ShaderDataStandardFlagEnable
	}
	s.MarkDataChanged()
}

func (s *ShaderDataPBR) TemporalMotionSlot() uint32 { return (s.Flags >> 2) & 63 }

func selectPBRLights(base *rendering.ShaderDataBase, ids *[4]int32, lights rendering.LightsForRender) {
	shouldUpdate := lights.HasChanges
	t := base.Transform()
	shouldUpdate = shouldUpdate || (t != nil && t.IsDirty())
	if !shouldUpdate && len(lights.Lights) > 0 {
		// A stage may finish attaching its lights before a deferred mesh drawing
		// is added. The collection change has already been consumed in that case,
		// but an all-disabled ID set shows that this PBR instance has never selected
		// from the existing lights.
		hasSelectedLight := false
		for i := range ids {
			hasSelectedLight = hasSelectedLight || ids[i] >= 0
		}
		shouldUpdate = !hasSelectedLight
	}
	if !shouldUpdate {
		return
	}
	for i := range ids {
		ids[i] = -1
	}
	slot := 0
	for i := range lights.Lights {
		if slot >= len(ids) {
			break
		}
		if lights.Lights[i].IsValid() {
			ids[slot] = int32(i)
			slot++
		}
	}
}
