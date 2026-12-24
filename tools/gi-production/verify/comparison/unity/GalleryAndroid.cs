// Copyright (c) 2015-present Brent Farris. MIT License.
#if UNITY_ANDROID && !UNITY_EDITOR
using System;
using System.Collections;
using System.Globalization;
using System.IO;
using System.Text;
using Stopwatch = System.Diagnostics.Stopwatch;
using UnityEngine;
using UnityEngine.Android;
using UnityEngine.Rendering;
using UnityEngine.Rendering.UnifiedRayTracing;
using UnityEngine.Rendering.Universal;
using GraphicsFormat = UnityEngine.Experimental.Rendering.GraphicsFormat;

namespace Afterlight
{
    // The PC and Android players use the same Update, pose and clock boundaries.
    // Only capture runs inspect RenderGraph, log poses or read the camera texture.
    public sealed partial class GalleryReplay
    {
        [Serializable] sealed class AndroidRun
        {
            public string token, action, route, mode, player, version, build, device, gpu, driver;
            public string pipeline, backend, format, graphics, quality;
            public int width, height, windowWidth, windowHeight, targetRate, firstFrame, presented;
            public long frequency;
            public bool multi, patches, observer;
        }

        private AndroidRun run;
        private string output;
        private Camera visitor;
        private bool androidRunning;

        void StartAndroid()
        {
            run = new AndroidRun();
            try
            {
                using var intent = AndroidApplication.currentActivity.Call<AndroidJavaObject>("getIntent");
                string request = intent.Call<string>("getStringExtra", "gallery");
                var parts = (request ?? "").Split(':');
                if (parts.Length != 4 || parts[3].Length != 16 ||
                    Array.Exists(parts[3].ToCharArray(), c => "0123456789abcdef".IndexOf(c) < 0))
                    throw new ArgumentException("Missing or invalid Gallery session");
                run.token = parts[3];
                run.action = parts[0];
                run.route = parts[1];
                run.mode = parts[2];
                route = run.route switch
                {
                    "tour" => Route.Tour, "idle" => Route.Idle, "door" => Route.Door,
                    _ => throw new ArgumentException("Invalid route")
                };
                if ((run.mode != "on" && run.mode != "off") ||
                    (run.action != "capture" && run.action != "measure" && run.action != "linear") ||
                    (run.action == "measure" && route == Route.Door) ||
                    (run.action == "linear" && route == Route.Idle))
                    throw new ArgumentException("Invalid Android session mode");
                shared = run.mode == "on";
                calibration = run.action == "linear";
                run.observer = run.action != "measure";
                fixedStep = true;
                run.player = Application.identifier;
                run.version = Application.unityVersion;
                run.build = Application.buildGUID;
                run.device = SystemInfo.deviceModel;
                run.gpu = SystemInfo.graphicsDeviceName;
                run.driver = SystemInfo.graphicsDeviceVersion;
                run.graphics = SystemInfo.graphicsDeviceType.ToString();
                run.frequency = Stopwatch.Frequency;
                var hardware = RayTracingContext.GetCapabilities(RayTracingBackend.Hardware);
                var compute = RayTracingContext.GetCapabilities(RayTracingBackend.Compute);
                run.backend = hardware.HasFlag(CapabilityMask.InlineRayTracing) ? "hardware" :
                              compute.HasFlag(CapabilityMask.InlineRayTracing) ? "compute" : "unsupported";
                if (run.player != "org.kaiju.afterlight.urp" || run.version != "6000.7.1f1" ||
                    SystemInfo.graphicsDeviceType != GraphicsDeviceType.Vulkan || run.backend == "unsupported" ||
                    QualitySettings.activeColorSpace != ColorSpace.Linear || !SystemInfo.supportsComputeShaders)
                    throw new NotSupportedException("Expected Unity 6.7, linear Vulkan and Surface Cache support");
                if (!lighting.profile.TryGet<SurfaceCacheGIVolumeOverride>(out var gi) || !gi.active ||
                    gi.GetPresetQuality() != SurfaceCacheGIVolumeOverride.PresetQuality.Medium ||
                    !gi.lightTransportBouncePatchAllocation.value || !gi.lightTransportMultiBounce.value ||
                    !gi.patchFilteringPostTemporalEnabled.value)
                    throw new InvalidOperationException("Unexpected Android volume");
                run.quality = gi.GetPresetQuality().ToString();
                run.multi = gi.lightTransportMultiBounce.value;
                run.patches = gi.lightTransportBouncePatchAllocation.value;
                gi.enabled.Override(shared);
                lamp.range = calibration ? 100 : 40;
                output = Path.Combine(Application.persistentDataPath, "gallery", run.token);
                if (Directory.Exists(output)) throw new IOException("Session already exists");
                Directory.CreateDirectory(output);
                if (run.observer) capture = output;
                else measure = Path.Combine(output, "timing.csv");
                GalleryProbe.Enabled = run.observer;
                visitor = GetComponent<Camera>();
                // Blit to the device backbuffer at end of frame. There must be
                // no tagged main camera that redirects a null destination to itself.
                visitor.tag = "Untagged";
                target = new RenderTexture(1280, 720, 24, calibration ? RenderTextureFormat.ARGBHalf :
                    RenderTextureFormat.ARGB32, calibration ? RenderTextureReadWrite.Linear : RenderTextureReadWrite.sRGB);
                if (!target.Create() || target.sRGB == calibration ||
                    calibration && target.graphicsFormat != GraphicsFormat.R16G16B16A16_SFloat)
                    throw new InvalidOperationException("Android camera target unavailable");
                visitor.targetTexture = target;
                visitor.aspect = 1280f / 720;
                run.format = target.graphicsFormat.ToString();
                run.width = target.width;
                run.height = target.height;
                QualitySettings.vSyncCount = 0;
                Application.runInBackground = false;
                run.targetRate = (int)Math.Ceiling(Screen.currentResolution.refreshRateRatio.value);
                if (run.targetRate <= 0) throw new InvalidOperationException("Missing display refresh rate");
                Application.targetFrameRate = run.targetRate;
                Screen.sleepTimeout = SleepTimeout.NeverSleep;
                Application.logMessageReceived += CheckAndroidLog;
                androidRunning = true;
                StartCoroutine(PresentAndroid());
            }
            catch (Exception e)
            {
                FailAndroid(e.ToString());
            }
        }

        bool AndroidCameraOK() => visitor.isActiveAndEnabled && visitor.targetTexture == target &&
            target.IsCreated() && visitor.scaledPixelWidth == 1280 && visitor.scaledPixelHeight == 720 &&
            !visitor.allowDynamicResolution && visitor.fieldOfView == 60 && visitor.nearClipPlane == .05f &&
            visitor.farClipPlane == 40;

        void CheckAndroidLog(string text, string stack, LogType type)
        {
            if (androidRunning && (type == LogType.Error || type == LogType.Exception || type == LogType.Assert))
                FailAndroid("Unity reported " + type);
        }

        void OnApplicationPause(bool paused)
        {
            if (androidRunning && paused) FailAndroid("Paused");
        }

        void OnApplicationFocus(bool focused)
        {
            if (androidRunning && frame >= 10 && !focused) FailAndroid("Lost focus");
        }

        void FailAndroid(string why)
        {
            androidRunning = false;
            Application.logMessageReceived -= CheckAndroidLog;
            Debug.LogError($"AFTERLIGHT_ANDROID {run.token} failed {why}");
            Application.Quit(2);
        }

        void FinishAndroid()
        {
            if (!androidRunning || run.presented != frame || frame < 10)
                throw new InvalidOperationException("Incomplete Android player run");
            androidRunning = false;
            Application.logMessageReceived -= CheckAndroidLog;
            File.WriteAllText(Path.Combine(output, "done.json"), JsonUtility.ToJson(run, true));
            Debug.Log($"AFTERLIGHT_ANDROID {run.token} complete {run.action} {run.route} {run.mode} " +
                      $"size={run.width}x{run.height} pipeline={run.pipeline} frames={run.presented}");
            Application.Quit(0);
        }

        bool SaveAndroidTick(int i)
        {
            if (calibration) return ProbeTick(i);
            if (route == Route.Idle) return i == 10 || i == 90;
            if (route == Route.Door) return i == 10 || i == 40 || i == 41 || i == 80 ||
                                           i == 81 || i == 120 || i == 121 || i == 160;
            return i == 10 || i == 40 || i == 160 || i == 221 || i == 324 || i == 325 ||
                   i == 360 || i == 361 || i == 370 || i == 372;
        }

        IEnumerator PresentAndroid()
        {
            var end = new WaitForEndOfFrame();
            int limit = route == Route.Tour ? 372 : route == Route.Door ? 160 : 90;
            Texture2D pixels = null;
            StringBuilder rows = null;
            if (run.observer)
            {
                pixels = new Texture2D(1280, 720, calibration ? TextureFormat.RGBAHalf : TextureFormat.RGBA32,
                                      false, calibration);
                rows = new StringBuilder("tick,frame,host_ticks,graph,active,x,y,z,fx,fy,fz,lx,ly,lz,power,partition\n");
            }
            while (androidRunning)
            {
                yield return end;
                if (!androidRunning) yield break;
                int i = ++run.presented;
                if (i == 1) run.firstFrame = Time.frameCount;
                if (i != frame || run.firstFrame + i - 1 != Time.frameCount || !AndroidCameraOK())
                    throw new InvalidOperationException("Discontinuous Android frame or wrong raster");
                if (i == 10)
                {
                    var rp = GraphicsSettings.currentRenderPipeline as UniversalRenderPipelineAsset;
                    if (!rp || rp.name != "PC_RPAsset" || rp.renderScale != 1 || rp.msaaSampleCount != 1 ||
                        !rp.supportsHDR || !Application.isFocused || Screen.width <= 0 || Screen.height <= 0)
                        throw new InvalidOperationException("Invalid Android display or active pipeline");
                    run.pipeline = rp.name;
                    run.windowWidth = Screen.width;
                    run.windowHeight = Screen.height;
                    // The first informational log can be lost on Android.
                    // Persist the original checkpoint before any timed frame.
                    string request = $"{run.action}:{run.route}:{run.mode}:{run.token}";
                    using var process = new AndroidJavaClass("android.os.Process");
                    int pid = process.CallStatic<int>("myPid");
                    using var stream = new FileStream(Path.Combine(output, "started.txt"), FileMode.CreateNew);
                    using var writer = new StreamWriter(stream, new UTF8Encoding(false));
                    writer.Write($"{pid} AFTERLIGHT_ANDROID {run.token} start {request} {run.graphics} {run.gpu} " +
                                 $"backend={run.backend} build={run.build}");
                }
                if (i > 10 && (Screen.width != run.windowWidth || Screen.height != run.windowHeight))
                    throw new InvalidOperationException("Android window size changed");
                Graphics.Blit(target, (RenderTexture)null);
                if (!run.observer) continue;
                if (i >= 10 && (GalleryProbe.Last != Time.frameCount || GalleryProbe.Active != shared))
                    throw new InvalidOperationException("Missing Android Surface Cache control");
                Vector3 p = visitor.transform.position, f = visitor.transform.forward, l = lamp.transform.position;
                rows.AppendFormat(CultureInfo.InvariantCulture,
                    "{0},{1},{2},{3},{4},{5:R},{6:R},{7:R},{8:R},{9:R},{10:R},{11:R},{12:R},{13:R},{14:R},{15:R}\n",
                    i, Time.frameCount, Stopwatch.GetTimestamp(), GalleryProbe.Last, GalleryProbe.Active,
                    p.x, p.y, p.z, f.x, f.y, f.z, l.x, l.y, l.z, lamp.enabled ? lamp.intensity : 0, partition.position.y);
                if (SaveAndroidTick(i))
                {
                    var previous = RenderTexture.active;
                    try
                    {
                        RenderTexture.active = target;
                        pixels.ReadPixels(new Rect(0, 0, 1280, 720), 0, 0, false);
                    }
                    finally { RenderTexture.active = previous; }
                    string extension = calibration ? ".rgba16" : ".rgba8";
                    File.WriteAllBytes(Path.Combine(output, $"{i:D3}" + extension), pixels.GetRawTextureData());
                }
                if (i == limit)
                {
                    File.WriteAllText(Path.Combine(output, "frames.csv"), rows.ToString());
                    Destroy(pixels);
                    FinishAndroid();
                    yield break;
                }
            }
        }
    }
}
#endif
