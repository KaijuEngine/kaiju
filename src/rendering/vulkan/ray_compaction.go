package vulkan

import (
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

type CopyAccelerationStructureInfoKHR struct {
	SType vulkan_const.StructureType
	PNext unsafe.Pointer
	Src   AccelerationStructureKHR
	Dst   AccelerationStructureKHR
	Mode  int32
}

// Compaction is optional even on devices that support ray queries.
func HasRayCompactionCommands(pd PhysicalDevice) bool {
	table := dispatchFor(pd)
	return table[vkCmdWriteAccelerationStructuresPropertiesKHR] != 0 && table[vkCmdCopyAccelerationStructureKHR] != 0
}

func CmdWriteAccelerationStructuresPropertiesKHR(cmd CommandBuffer, count uint32, structures *AccelerationStructureKHR, kind vulkan_const.QueryType, pool QueryPool, first uint32) {
	fn := dispatchFor(cmd).required(vkCmdWriteAccelerationStructuresPropertiesKHR)
	dynlib.Call6(fn, uintptr(cmd), dynlib.Uint32(count), uintptr(unsafe.Pointer(structures)), uintptr(kind), uintptr(pool), dynlib.Uint32(first))
}

func CmdCopyAccelerationStructureKHR(cmd CommandBuffer, info *CopyAccelerationStructureInfoKHR) {
	fn := dispatchFor(cmd).required(vkCmdCopyAccelerationStructureKHR)
	dynlib.Call2(fn, uintptr(cmd), uintptr(unsafe.Pointer(info)))
}
