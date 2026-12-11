//go:build darwin && !ios

/******************************************************************************/
/* vulkan_darwin.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

const (
	// UsePlatformMacos means enabled support of MoltenVK.
	UsePlatformMacos = 1
	// MvkMacosSurface means that VK_MVK_macos_surface is available.
	MvkMacosSurface = 1
	// MvkMacosSurfaceSpecVersion
	MvkMacosSurfaceSpecVersion = 1
	// MvkMacosSurfaceExtensionName
	MvkMacosSurfaceExtensionName = "VK_MVK_macos_surface"
)

type macosInfo struct {
	SType vulkan_const.StructureType
	PNext unsafe.Pointer
	Flags uint32
	View  unsafe.Pointer
}

func CreateSurfaceFromNSView(instance Instance, nsView unsafe.Pointer, surface *Surface) vulkan_const.Result {
	info := macosInfo{SType: vulkan_const.StructureTypeMacosSurfaceCreateInfoMvk, View: nsView}
	return createSurface(instance, vkCreateMacOSSurfaceMVK, unsafe.Pointer(&info), nil, surface)
}
