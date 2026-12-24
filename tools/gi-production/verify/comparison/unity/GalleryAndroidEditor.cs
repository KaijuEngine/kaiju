// Copyright (c) 2015-present Brent Farris. MIT License.
#if UNITY_ANDROID
using System;
using System.IO;
using System.Linq;
using UnityEditor;
using UnityEditor.Build;
using UnityEditor.Build.Reporting;
using UnityEditor.Compilation;
using UnityEditor.Rendering;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.Rendering.Universal;

namespace Afterlight
{
    // A separate Android project. Never switch the live desktop project to build this APK.
    public static class GalleryAndroidEditor
    {
        const string Package = "org.kaiju.afterlight.urp";
        const BuildTarget Platform = BuildTarget.Android;

        static void RequireAndroid(bool checkPlayer)
        {
            if (EditorUserBuildSettings.activeBuildTarget != Platform || Application.unityVersion != "6000.7.1f1" ||
                !File.Exists("Assets/Afterlight/link.xml"))
                throw new InvalidOperationException("Use the prepared Unity 6000.7.1f1 project with -buildTarget Android");
            // Create switches the template's backend to IL2CPP. Inspect the
            // resulting player definitions only after reopening the project.
            if (checkPlayer)
            {
                var assemblies = CompilationPipeline.GetAssemblies(AssembliesType.Player);
                bool Included(string name, string key) => assemblies.Any(a => a.name == name && a.defines.Contains(key));
                if (!Included("Unity.RenderPipelines.Universal.Runtime", "SURFACE_CACHE_SUPPORTED") ||
                    !Included("Unity.RenderPipelines.Core.Runtime", "INCLUDE_UNIFIED_RAYTRACING_COMPUTE_BACKEND"))
                    throw new NotSupportedException("Android build lacks Surface Cache or Unified Ray tracing compute support");
            }
            var pc = AssetDatabase.LoadAssetAtPath<UniversalRenderPipelineAsset>("Assets/Settings/PC_RPAsset.asset");
            var renderer = AssetDatabase.LoadAssetAtPath<UniversalRendererData>("Assets/Settings/PC_Renderer.asset");
            if (!pc || !renderer || QualitySettings.renderPipeline != pc || GraphicsSettings.currentRenderPipeline != pc ||
                pc.rendererDataList.Length != 1 || pc.rendererDataList[0] != renderer ||
                renderer.renderingMode != RenderingMode.ForwardPlus)
                throw new InvalidOperationException("Expected PC_RPAsset and PC_Renderer for the Android quality level");
        }

        public static void Create()
        {
            RequireAndroid(false);
            PlayerSettings.SetScriptingBackend(NamedBuildTarget.Android, ScriptingImplementation.IL2CPP);
            PlayerSettings.SetManagedStrippingLevel(NamedBuildTarget.Android, ManagedStrippingLevel.Minimal);
            PlayerSettings.SetApplicationIdentifier(NamedBuildTarget.Android, Package);
            PlayerSettings.Android.targetArchitectures = AndroidArchitecture.ARM64;
            PlayerSettings.Android.applicationEntry = AndroidApplicationEntry.Activity;
            PlayerSettings.Android.preferredDataLocation = AndroidPreferredDataLocation.PreferExternal;
            PlayerSettings.Android.minSdkVersion = AndroidSdkVersions.AndroidApiLevel26;
            PlayerSettings.Android.targetSdkVersion = AndroidSdkVersions.AndroidApiLevel36;
            PlayerSettings.Android.optimizedFramePacing = false;
            PlayerSettings.Android.buildApkPerCpuArchitecture = false;
            PlayerSettings.defaultInterfaceOrientation = UIOrientation.LandscapeLeft;
            PlayerSettings.companyName = "Kaiju Research";
            PlayerSettings.productName = "Afterlight URP";
            PlayerSettings.SplashScreen.show = false;
            PlayerSettings.enableFrameTimingStats = true;
            GalleryEditor.Create();
            GalleryEditor.EnsureProbe();
            AssetDatabase.SaveAssets();
            Debug.Log("Afterlight Android saved PC_RPAsset, ARM64, Vulkan, raw mesh access");
        }

        public static void Build()
        {
            RequireAndroid(true);
            GalleryEditor.Verify();
            var pipeline = (UniversalRenderPipelineAsset)GraphicsSettings.currentRenderPipeline;
            var features = pipeline.rendererDataList[0].rendererFeatures;
            var volume = AssetDatabase.LoadAssetAtPath<VolumeProfile>("Assets/Gallery/Lighting.asset");
            if (pipeline.renderScale != 1 || pipeline.msaaSampleCount != 1 || !pipeline.supportsHDR ||
                features.Count(f => f.isActive) != 2 ||
                !features.OfType<SurfaceCacheGIRendererFeature>().Any(f => f.isActive) ||
                !features.OfType<GalleryProbe>().Any(f => f.isActive) ||
                !volume.TryGet<SurfaceCacheGIVolumeOverride>(out var gi) || !gi.active || !gi.enabled.value ||
                gi.GetPresetQuality() != SurfaceCacheGIVolumeOverride.PresetQuality.Medium ||
                !gi.lightTransportBouncePatchAllocation.value || !gi.patchFilteringPostTemporalEnabled.value)
                throw new InvalidDataException("Unexpected Android Gallery pipeline or volume");
            if (!PlayerSettings.GetGraphicsAPIs(Platform).SequenceEqual(new[] { GraphicsDeviceType.Vulkan }) ||
                PlayerSettings.GetUseDefaultGraphicsAPIs(Platform) || PlayerSettings.GetStaticBatchingForPlatform(Platform) ||
                EditorGraphicsSettings.defaultMeshBufferTarget != DefaultMeshBufferTarget.Raw ||
                PlayerSettings.GetApplicationIdentifier(NamedBuildTarget.Android) != Package ||
                PlayerSettings.GetScriptingBackend(NamedBuildTarget.Android) != ScriptingImplementation.IL2CPP ||
                PlayerSettings.Android.targetArchitectures != AndroidArchitecture.ARM64 ||
                PlayerSettings.Android.applicationEntry != AndroidApplicationEntry.Activity ||
                PlayerSettings.colorSpace != ColorSpace.Linear || PlayerSettings.SplashScreen.show ||
                !PlayerSettings.enableFrameTimingStats)
                throw new InvalidDataException("Unexpected Android player settings");
            const string apk = "Android/Afterlight.apk";
            if (File.Exists(apk)) throw new IOException("Preserve the previous APK");
            EditorUserBuildSettings.buildAppBundle = false;
            EditorUserBuildSettings.exportAsGoogleAndroidProject = false;
            var report = BuildPipeline.BuildPlayer(new[] { "Assets/Gallery/Afterlight.unity" }, apk,
                                                   Platform, BuildOptions.StrictMode);
            if (report.summary.result != BuildResult.Succeeded || !File.Exists(apk))
                throw new IOException("Android player build failed");
            Debug.Log("Afterlight Android verified Medium with bounce patches, Forward+, Vulkan, ARM64");
        }
    }
}
#endif
