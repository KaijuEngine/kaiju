/******************************************************************************/
/* gpu_application_instance.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
)

type GPUApplicationInstance struct {
	GPUInstance
	Surface            GPUSurface
	Devices            []GPUDevice
	primaryDeviceIndex int
	dbg                *memoryDebugger
}

func (g *GPUApplicationInstance) SetupLogicalDevice(index int) error {
	defer tracing.NewRegion("GPUApplicationInstance.SetupLogicalDevice").End()
	if index < 0 || index >= len(g.Devices) {
		return errors.New("index out of bounds")
	}
	device := &g.Devices[index]
	return device.LogicalDevice.Setup(g, &device.PhysicalDevice)
}

func (g *GPUApplicationInstance) PrimaryDevice() *GPUDevice {
	return &g.Devices[g.primaryDeviceIndex]
}

func (g *GPUApplicationInstance) PhysicalDevice() *GPUPhysicalDevice {
	return &g.PrimaryDevice().PhysicalDevice
}

func (g *GPUApplicationInstance) initializeVulkan(window RenderingContainer, app *GPUApplication, assets assets.Database) error {
	g.dbg = &memoryDebugger{}
	if err := g.Setup(window, app); err != nil {
		return err
	}
	g.dbg.track(uint64(uintptr(g.handle)))
	if err := g.Surface.Create(&g.GPUInstance, window); err != nil {
		return err
	}
	if err := g.SelectPhysicalDevice(nil); err != nil {
		// No logical device owns the instance or its surface on this path.
		g.Destroy()
		g.handle = nil
		return err
	}
	if err := g.SetupLogicalDevice(g.primaryDeviceIndex); err != nil {
		return err
	}
	g.FinalizeLogicalDeviceSetup()
	device := g.PrimaryDevice()
	device.reversedZ = cameraReversedZ(device.PhysicalDevice.FormatProperties(gpu_types.FormatD32Sfloat).OptimalTilingFeatures)
	device.presentation.init(app.InitialPresentMode)
	if err := device.CreateSwapChain(window, g); err != nil {
		return err
	}
	swapChain := &device.LogicalDevice.SwapChain
	if err := swapChain.SetupImageViews(device); err != nil {
		return err
	}
	if err := swapChain.SetupRenderPass(device, assets); err != nil {
		return err
	}
	if err := swapChain.CreateColor(device); err != nil {
		return err
	}
	if err := swapChain.CreateDepth(device); err != nil {
		return err
	}
	if err := swapChain.CreateFrameBuffer(device); err != nil {
		return err
	}
	if err := device.createGlobalUniforms(); err != nil {
		return err
	}
	if err := device.createDescriptorPool(false); err != nil {
		return err
	}
	if err := swapChain.SetupSyncObjects(device); err != nil {
		return err
	}
	var err error
	for i := range len(device.Painter.combineCmds) {
		if device.Painter.combineCmds[i], err = NewCommandRecorder(device); err != nil {
			return err
		}
	}
	for i := range len(device.Painter.blitCmds) {
		if device.Painter.blitCmds[i], err = NewCommandRecorder(device); err != nil {
			return err
		}
	}
	device.presentation.finish(swapChain.requested, swapChain.policy(), nil)
	return nil
}

func (g *GPUApplicationInstance) SetupCaches(caches RenderCaches, width, height int32) error {
	defer tracing.NewRegion("GPUApplicationInstance.SetupCaches").End()
	device := g.PrimaryDevice()
	device.Painter.caches = caches
	if device.LogicalDevice.backend != nil {
		return nil
	}
	var err error
	device.Painter.fallbackShadowMap, err = caches.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		return err
	}
	device.Painter.fallbackCubeShadowMap, err = caches.TextureCache().Texture(assets.TextureCube, textures.TextureFilterLinear)
	if err != nil {
		return err
	}
	device.Painter.fallbackCubeShadowMap.SetPendingDataDimensions(textures.TextureDimensionsCube)
	caches.TextureCache().ProcessPending()
	return err
}

func (g *GPUApplicationInstance) Destroy() {
	defer tracing.NewRegion("GPUApplicationInstance.Destroy").End()
	if len(g.Devices) > 0 && g.PrimaryDevice().LogicalDevice.backend != nil {
		g.PrimaryDevice().LogicalDevice.backend.Close()
		g.Devices = nil
		return
	}
	if g.dbg == nil {
		return
	}
	g.dbg.remove(uint64(uintptr(g.handle)))
	for i := range g.Devices {
		device := &g.Devices[i]
		if !device.LogicalDevice.IsValid() {
			continue
		}
		device.LogicalDevice.WaitForRender(device)
		device.destroyGPUTiming()
		device.Painter.combinedTargets.Destroy(device)
		device.LogicalDevice.bufferTrash.Purge()
		device.LogicalDevice.vfxArena.blocks.destroy(device)
		device.LogicalDevice.instanceArena.destroy(device)
		for _, shader := range device.vfx.shaders {
			if shader != nil {
				device.destroyShaderHandleImpl(shader.RenderId)
			}
		}
		device.vfx = vfxCompute{}
		for k := range device.LogicalDevice.renderPassCache {
			device.LogicalDevice.renderPassCache[k].Destroy(device)
		}
		device.LogicalDevice.renderPassCache = make(map[string]*RenderPass)
		for _, preRun := range device.Painter.closePreRuns() {
			if preRun != nil {
				preRun()
			}
		}
		device.Painter.caches = nil
		for i := range device.Painter.combineCmds {
			device.Painter.combineCmds[i].Destroy(device)
		}
		for i := range device.Painter.blitCmds {
			device.Painter.blitCmds[i].Destroy(device)
		}
		device.Painter.destroyTargetBlitCommands(device)
		device.destroyImageWriteRing()
		device.destroyVirtualFeedback()
		device.rvtRaster.destroy(device)
		device.deformUploads.destroy(device)
		device.singleTimeCommandPool.All(func(elm *CommandRecorder) {
			if elm.buffer != vk.NullCommandBuffer {
				elm.Destroy(device)
			}
		})
		device.destroyGlobalUniforms()
		swapRenderPass := device.LogicalDevice.SwapChain.renderPass
		device.LogicalDevice.SwapChain.Destroy(device)
		if swapRenderPass != nil {
			swapRenderPass.Destroy(device)
		}
		device.LogicalDevice.bufferTrash.Purge()
		device.Painter.DestroyDescriptorPools(device)
		device.LogicalDevice.Destroy()
	}
	g.Surface.Destroy(g)
	g.GPUInstance.Destroy()
	g.dbg.print()
}

func (g *GPUApplicationInstance) SelectPhysicalDevice(method func(options []GPUPhysicalDevice) int) error {
	defer tracing.NewRegion("GPUApplicationInstance.SelectPhysicalDevice").End()
	devices, err := ListPhysicalGpuDevices(g)
	if err != nil {
		return err
	}
	if method != nil {
		g.primaryDeviceIndex = method(devices)
	} else {
		g.primaryDeviceIndex, err = selectVulkanDevice(devices)
		if err != nil {
			return err
		}
	}
	if g.primaryDeviceIndex < 0 {
		return errors.New("invalid primary physical device index: negative")
	} else if g.primaryDeviceIndex >= len(devices) {
		return errors.New("invalid primary physical device index: out of range")
	}
	g.Devices = make([]GPUDevice, len(devices))
	for i := range devices {
		g.Devices[i].PhysicalDevice = devices[i]
	}
	return nil
}

func (g *GPUApplicationInstance) FinalizeLogicalDeviceSetup() {
	for i := range g.Devices {
		if g.Devices[i].LogicalDevice.IsValid() {
			g.Devices[i].LogicalDevice.SetupBufferDestroyer(g.PrimaryDevice())
		}
	}
}
