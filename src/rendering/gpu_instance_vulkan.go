/******************************************************************************/
/* gpu_instance_vulkan.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"log/slog"
	"os"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUInstance) setupImpl(window RenderingContainer, app *GPUApplication) error {
	if err := vk.Init(); err != nil {
		return err
	}
	extensions := gatherInstanceExtensions(window)
	appName := append([]byte(app.Name), 0)
	appVersion := vk.MakeVersion(app.ApplicationVersion())
	engineVersion := vk.MakeVersion(app.EngineVersion())
	info := vk.ApplicationInfo{
		SType:              vulkan_const.StructureTypeApplicationInfo,
		PApplicationName:   &appName[0],
		ApplicationVersion: appVersion,
		PEngineName:        &[]byte("Kaiju\x00")[0],
		EngineVersion:      engineVersion,
		ApiVersion:         vulkan_const.ApiVersion11,
	}
	settings := rayTracingSettings()
	profiles := os.Getenv("KAIJU_RAY_TRACING") == ""
	request := settings.active() || (app.RequestRayQueries && profiles)
	g.requestRayQueries = request && vk.LoaderSupports12()
	g.rayRequested, g.rayForced = request, !profiles
	wantsPipeline := g.requestRayQueries && (settings.indirect() || (profiles && app.requestIndirect))
	g.pipelineBlocked = wantsPipeline && os.Getenv("KAIJU_RAY_PIPELINE") == "0"
	g.requestRayPipeline = wantsPipeline && !g.pipelineBlocked
	if g.requestRayQueries {
		info.ApiVersion = vulkan_const.ApiVersion12
	}
	createInfo := vk.InstanceCreateInfo{
		SType:            vulkan_const.StructureTypeInstanceCreateInfo,
		PApplicationInfo: &info,
		Flags:            vkInstanceFlags,
	}
	defer createInfo.Free()
	createInfo.SetEnabledExtensionNames(extensions)
	validationLayers := validationLayers()
	validationEnabled := false
	if len(validationLayers) > 0 {
		if !checkValidationLayerSupport(validationLayers) {
			slog.Warn("Expected to have validation layers for debugging, but didn't find them; " +
				"see docs/engine/vulkan_validation_layers.md to enable them on macOS")
		} else {
			slog.Info("enabling the validation layers")
			createInfo.SetEnabledLayerNames(validationLayers)
			validationEnabled = true
		}
	}
	var instance vk.Instance
	result := vk.CreateInstance(&createInfo, nil, &instance)
	if g.requestRayQueries && result == vulkan_const.ErrorIncompatibleDriver {
		g.requestRayQueries = false
		g.requestRayPipeline = false
		info.ApiVersion = vulkan_const.ApiVersion11
		result = vk.CreateInstance(&createInfo, nil, &instance)
	}
	if result != vulkan_const.Success {
		slog.Error("Failed to get the VK instance", slog.Int("code", int(result)))
		return fmt.Errorf("failed to get the VK instance, code: %d", int(result))
	}
	if err := vk.InitInstanceWithRayTracing(instance, g.requestRayQueries, g.requestRayPipeline); err != nil {
		vk.DestroyInstance(instance, nil)
		return err
	}
	g.handle = unsafe.Pointer(instance)
	g.validationEnabled = validationEnabled
	return nil
}

func gatherInstanceExtensions(window RenderingContainer) []string {
	defer tracing.NewRegion("rendering.gatherInstanceExtensions").End()
	windowExtensions := window.GetInstanceExtensions()
	added := make([]string, 0, 3)
	if useValidationLayers {
		added = append(added, vulkan_const.ExtDebugReportExtensionName+"\x00")
	}
	extensions := make([]string, 0, len(windowExtensions)+len(added))
	extensions = append(extensions, windowExtensions...)
	extensions = append(extensions, added...)
	extensions = append(extensions, vkInstanceExtensions()...)
	return extensions
}

func (g *GPUInstance) destroyImpl() {
	vk.DestroyInstance(vk.Instance(g.handle), nil)
}
