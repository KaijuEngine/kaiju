// Copyright (c) 2015-present Brent Farris. MIT License.
using System;
using System.Collections;
using System.Reflection;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.Rendering.RenderGraphModule;
using UnityEngine.Rendering.Universal;

namespace Afterlight
{
    // This diagnostic is pinned to the 17.7 RenderGraph. Require both world
    // and screen work to be recorded. The off path binds a black texture.
    public sealed class GalleryProbe : ScriptableRendererFeature
    {
        public static bool Enabled, Active;
        public static int Last = -1;
        private Observer observer;
        public override void Create()
        {
            Debug.Log("Afterlight created Gallery pass observer");
            observer = new Observer { renderPassEvent = RenderPassEvent.AfterRenderingPrePasses + 2 };
        }

        public override void AddRenderPasses(ScriptableRenderer renderer, ref RenderingData data)
        {
            if (Enabled && data.cameraData.cameraType == CameraType.Game) renderer.EnqueuePass(observer);
        }

        sealed class Observer : ScriptableRenderPass
        {
            const BindingFlags Flags = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
            public override void RecordRenderGraph(RenderGraph graph, ContextContainer frame)
            {
                bool world = false, screen = false;
                var passes = (IEnumerable)typeof(RenderGraph).GetField("m_RenderPasses", Flags).GetValue(graph);
                foreach (object pass in passes)
                {
                    string name = (string)pass.GetType().GetProperty("name", Flags).GetValue(pass);
                    world |= name == "Surface Cache World Update";
                    screen |= name == "Surface Cache Screen Lookup";
                }
                if (world != screen) throw new InvalidOperationException("Incomplete Surface Cache graph");
#if UNITY_ANDROID && !UNITY_EDITOR
                // Both branches produce an irradiance binding. The disabled
                // branch must be URP's explicit zero pass, not a missing feature.
                var resources = frame.Get<UniversalResourceData>();
                var binding = typeof(UniversalResourceData).GetProperty("irradianceTexture", Flags);
                var irradiance = (TextureHandle)binding.GetValue(resources);
                bool black = irradiance == graph.defaultResources.blackTexture ||
                             irradiance == graph.defaultResources.blackTextureXR;
                var desc = frame.Get<UniversalCameraData>().cameraTargetDescriptor;
                var gi = VolumeManager.instance.stack.GetComponent<SurfaceCacheGIVolumeOverride>();
                if (!irradiance.IsValid() || black == screen || gi.enabled.value != screen ||
                    !gi.HasPresetQualityValues(SurfaceCacheGIVolumeOverride.PresetQuality.Medium) ||
                    !gi.lightTransportBouncePatchAllocation.value || !gi.patchFilteringPostTemporalEnabled.value ||
                    desc.width != 1280 || desc.height != 720 || desc.msaaSamples != 1)
                    throw new InvalidOperationException("Invalid Android camera, Surface Cache volume or irradiance binding");
#endif
                Last = Time.frameCount;
                Active = screen;
            }
        }
    }
}
