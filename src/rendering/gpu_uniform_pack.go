package rendering

import (
	"reflect"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

// Size the Vulkan buffers from shader words, independent of the CPU build.
var (
	globalUniformLayout   = newGPUPackPlan(reflect.TypeFor[GlobalShaderData]())
	viewportUniformLayout = newGPUPackPlan(reflect.TypeFor[viewportShaderData]())
	globalUniformBytes    = uintptr(globalUniformLayout.size)
	viewportUniformBytes  = uintptr(viewportUniformLayout.size)
)

const narrowGPUFloats = unsafe.Sizeof(matrix.Float(0)) == 8

// Most passes access the CPU view of a slot directly, including late changes
// during command recording (shadow origins, ray effects and skylight). In F64
// keep that copy alive until the last writer before submission. FP32 writes
// directly to the coherent mapping as before.
func (u *viewUniforms) stageUniforms(frame int) {
	if !narrowGPUFloats {
		return
	}
	u.deviceMapped[frame] = u.mapped[frame]
	if build.Editor {
		u.mapped[frame] = unsafe.Pointer(new(viewportShaderData))
	} else {
		u.mapped[frame] = unsafe.Pointer(new(GlobalShaderData))
	}
}

func (u *viewUniforms) flushUniforms(frame int) {
	if u == nil || u.deviceMapped[frame] == nil {
		return
	}
	plan := globalUniformLayout
	if build.Editor {
		plan = viewportUniformLayout
	}
	plan.pack(u.deviceMapped[frame], u.mapped[frame])
}

func (g *GPUDevice) flushUniforms() {
	if !narrowGPUFloats {
		return
	}
	frame := g.Painter.currentFrame
	for _, v := range g.globalUniforms {
		v.flushUniforms(frame)
		if v.post != nil {
			v.post.composite.flushUniforms(frame)
		}
		if v.temporal != nil {
			v.temporal.overlay.flushUniforms(frame)
		}
	}
}

// vkCmdPushConstants copies its input before returning. Keep the packed
// words in the call's scratch, leaving CPU state at its original precision.
type pushWords [32]uint32

func (w *pushWords) data(plan *gpuPackPlan, src unsafe.Pointer) unsafe.Pointer {
	if !narrowGPUFloats {
		return src
	}
	if plan.size > len(w)*4 {
		panic("push constants exceed the 128-byte budget")
	}
	plan.pack(unsafe.Pointer(w), src)
	return unsafe.Pointer(w)
}

var (
	cameraPushLayout   = newGPUPackPlan(reflect.TypeFor[cameraPush]())
	temporalPushLayout = newGPUPackPlan(reflect.TypeFor[temporalPush]())
	shaftPushLayout    = newGPUPackPlan(reflect.TypeOf(shaftGPU{}.push))
	rayPushLayout      = newGPUPackPlan(reflect.TypeFor[rayEffectPush]())
	rayLightingLayout  = newGPUPackPlan(reflect.TypeFor[rayLighting]())
	uiPushLayout       = newGPUPackPlan(reflect.TypeFor[uiPaintConstants]())
	vfxSurfaceLayout   = newGPUPackPlan(reflect.TypeFor[VFXSurface]())
	vfxMotionLayout    = newGPUPackPlan(reflect.TypeOf(vfxMotionFrame{}.push))
	vfxReductionLayout = newGPUPackPlan(reflect.TypeFor[[8]matrix.Float]())
)
