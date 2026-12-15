package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

// Only device builds are supported. The address unions always contain a
// 64-bit GPU address, never a Go pointer.
type DeviceAddress = uint64
type DeviceOrHostAddressKHR struct{ DeviceAddress DeviceAddress }
type DeviceOrHostAddressConstKHR = DeviceOrHostAddressKHR
type AccelerationStructureKHR unsafe.Pointer

type PhysicalDeviceBufferDeviceAddressFeatures struct {
	SType                            vulkan_const.StructureType
	PNext                            unsafe.Pointer
	BufferDeviceAddress              Bool32
	BufferDeviceAddressCaptureReplay Bool32
	BufferDeviceAddressMultiDevice   Bool32
}

type PhysicalDeviceRayQueryFeaturesKHR struct {
	SType    vulkan_const.StructureType
	PNext    unsafe.Pointer
	RayQuery Bool32
}

type PhysicalDeviceAccelerationStructureFeaturesKHR struct {
	SType                                                 vulkan_const.StructureType
	PNext                                                 unsafe.Pointer
	AccelerationStructure                                 Bool32
	AccelerationStructureCaptureReplay                    Bool32
	AccelerationStructureIndirectBuild                    Bool32
	AccelerationStructureHostCommands                     Bool32
	DescriptorBindingAccelerationStructureUpdateAfterBind Bool32
}

type PhysicalDeviceAccelerationStructurePropertiesKHR struct {
	SType                                                      vulkan_const.StructureType
	PNext                                                      unsafe.Pointer
	MaxGeometryCount                                           uint64
	MaxInstanceCount                                           uint64
	MaxPrimitiveCount                                          uint64
	MaxPerStageDescriptorAccelerationStructures                uint32
	MaxPerStageDescriptorUpdateAfterBindAccelerationStructures uint32
	MaxDescriptorSetAccelerationStructures                     uint32
	MaxDescriptorSetUpdateAfterBindAccelerationStructures      uint32
	MinAccelerationStructureScratchOffsetAlignment             uint32
}

type BufferDeviceAddressInfo struct {
	SType  vulkan_const.StructureType
	PNext  unsafe.Pointer
	Buffer Buffer
}

type WriteDescriptorSetAccelerationStructureKHR struct {
	SType                      vulkan_const.StructureType
	PNext                      unsafe.Pointer
	AccelerationStructureCount uint32
	PAccelerationStructures    *AccelerationStructureKHR
}

type AccelerationStructureCreateInfoKHR struct {
	SType         vulkan_const.StructureType
	PNext         unsafe.Pointer
	CreateFlags   uint32
	Buffer        Buffer
	Offset        DeviceSize
	Size          DeviceSize
	Type          int32
	DeviceAddress DeviceAddress
}

type AccelerationStructureDeviceAddressInfoKHR struct {
	SType                 vulkan_const.StructureType
	PNext                 unsafe.Pointer
	AccelerationStructure AccelerationStructureKHR
}

type AccelerationStructureGeometryTrianglesDataKHR struct {
	SType         vulkan_const.StructureType
	PNext         unsafe.Pointer
	VertexFormat  vulkan_const.Format
	VertexData    DeviceOrHostAddressConstKHR
	VertexStride  DeviceSize
	MaxVertex     uint32
	IndexType     vulkan_const.IndexType
	IndexData     DeviceOrHostAddressConstKHR
	TransformData DeviceOrHostAddressConstKHR
}

type AccelerationStructureGeometryInstancesDataKHR struct {
	SType           vulkan_const.StructureType
	PNext           unsafe.Pointer
	ArrayOfPointers Bool32
	Data            DeviceOrHostAddressConstKHR
}

// The Vulkan union's largest member is triangles. All supported variants
// share the same leading sType/pNext and pointer layout.
type AccelerationStructureGeometryDataKHR struct {
	Triangles AccelerationStructureGeometryTrianglesDataKHR
}

func InstancesGeometryData(instances AccelerationStructureGeometryInstancesDataKHR) (data AccelerationStructureGeometryDataKHR) {
	*(*AccelerationStructureGeometryInstancesDataKHR)(unsafe.Pointer(&data)) = instances
	return
}

type AccelerationStructureGeometryKHR struct {
	SType        vulkan_const.StructureType
	PNext        unsafe.Pointer
	GeometryType int32
	Geometry     AccelerationStructureGeometryDataKHR
	Flags        uint32
}

type AccelerationStructureInstanceKHR struct {
	Transform                                      [3][4]float32
	InstanceCustomIndexAndMask                     uint32
	InstanceShaderBindingTableRecordOffsetAndFlags uint32
	AccelerationStructureReference                 uint64
}

type AccelerationStructureBuildGeometryInfoKHR struct {
	SType                    vulkan_const.StructureType
	PNext                    unsafe.Pointer
	Type                     int32
	Flags                    uint32
	Mode                     int32
	SrcAccelerationStructure AccelerationStructureKHR
	DstAccelerationStructure AccelerationStructureKHR
	GeometryCount            uint32
	PGeometries              *AccelerationStructureGeometryKHR
	PPGeometries             **AccelerationStructureGeometryKHR
	ScratchData              DeviceOrHostAddressKHR
}

type AccelerationStructureBuildRangeInfoKHR struct {
	PrimitiveCount  uint32
	PrimitiveOffset uint32
	FirstVertex     uint32
	TransformOffset uint32
}

type AccelerationStructureBuildSizesInfoKHR struct {
	SType                     vulkan_const.StructureType
	PNext                     unsafe.Pointer
	AccelerationStructureSize DeviceSize
	UpdateScratchSize         DeviceSize
	BuildScratchSize          DeviceSize
}
