// Copyright (c) 2015-present Brent Farris. MIT License.
using System;
using System.Collections;
using System.IO;
using System.Globalization;
using System.Text;
using Stopwatch = System.Diagnostics.Stopwatch;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.Rendering.Universal;

namespace Afterlight
{
    [Serializable] public class Vertex { public float[] p, n, uv; }
    [Serializable] public class Part
    {
        public string name, finish;
        public float[] position;
        public Vertex[] vertices;
        public int[] indices;
    }
    [Serializable] public class Finish
    {
        public string name;
        public float[] tint;
        public float roughness, metallic;
    }
    [Serializable] public class Pose
    {
        public int tick;
        public float[] position, rotation, lamp;
        public float power;
    }
    [Serializable] public class Gallery
    {
        public Part[] objects;
        public Finish[] finishes;
        public Pose[] frames;

        public static Gallery Read(TextAsset source)
        {
            var scene = JsonUtility.FromJson<Gallery>(source.text);
            if (scene.objects.Length != 23 || scene.finishes.Length != 4 || scene.frames.Length != 360)
                throw new InvalidOperationException("Unexpected Gallery inputs");
            for (int i = 0; i < scene.frames.Length; ++i)
            {
                var f = scene.frames[i];
                if (f.tick != i || f.power != (i < 324 ? 12 : 0) || f.rotation[2] != 0)
                    throw new InvalidOperationException("Unexpected tour pose " + i);
            }
            return scene;
        }

        public static Vector3 ReflectZ(float[] p) => new Vector3(p[0], p[1], -p[2]);

        // Kaiju composes pitch before yaw and looks down local -Z using
        // world up. Negating two Unity Euler angles changes the turn.
        public static Quaternion View(float[] r)
        {
            float pitch = Mathf.Deg2Rad * r[0], yaw = Mathf.Deg2Rad * r[1];
            return Quaternion.LookRotation(new Vector3(-Mathf.Sin(yaw),
                Mathf.Sin(pitch) * Mathf.Cos(yaw), Mathf.Cos(pitch) * Mathf.Cos(yaw)), Vector3.up);
        }
    }

    [DisallowMultipleComponent, RequireComponent(typeof(Camera))]
    public sealed partial class GalleryReplay : MonoBehaviour
    {
        public TextAsset source;
        public Light lamp;
        public Transform partition;
        public Volume lighting;
        public enum Route { Tour, Idle, Door }
        public Route route;
        public float lift = 10;
        [Min(1)] public int switchEvery = 40;
        public bool fixedStep;
        private Gallery gallery;
        private Vector3 closed;
        private int frame;
        private double elapsed;
        private string capture;
        private bool shared;
        private RenderTexture target;
        private bool calibration;
        private string measure;
        private const int First = 34, Count = 120;
        private readonly long[] clocks = new long[Count + 1];
        private readonly FrameTiming[] timings = new FrameTiming[Count];
        private readonly FrameTiming[] latest = new FrameTiming[1];
        private int origin;

        void Awake()
        {
            gallery = Gallery.Read(source);
            closed = partition.localPosition;
#if UNITY_ANDROID && !UNITY_EDITOR
            StartAndroid();
#else
            var args = Environment.GetCommandLineArgs();
            int i = Array.IndexOf(args, "-galleryRoute");
            if (i >= 0)
            {
                route = (Route)Enum.Parse(typeof(Route), args[i + 1], true);
                if (!Enum.IsDefined(typeof(Route), route)) throw new ArgumentException("Invalid Gallery route");
            }
            fixedStep |= Array.IndexOf(args, "-galleryFixed") >= 0;
            if (!lighting.profile.TryGet<SurfaceCacheGIVolumeOverride>(out var gi))
                throw new InvalidOperationException("Missing Surface Cache GI volume");
            shared = Array.IndexOf(args, "-galleryOff") < 0;
            gi.enabled.Override(shared);
            i = Array.IndexOf(args, "-galleryCapture");
            int timing = Array.IndexOf(args, "-galleryMeasure");
            if (timing >= 0)
            {
                if (i >= 0) throw new ArgumentException("Readback during measurement");
                measure = Path.GetFullPath(args[timing + 1]);
                fixedStep = true;
            }
            if (i >= 0)
            {
                capture = Path.GetFullPath(args[i + 1]);
                if (Directory.Exists(capture)) throw new IOException("Capture destination already exists");
                Directory.CreateDirectory(capture);
                fixedStep = true;
                GalleryProbe.Enabled = true;
                calibration = Array.IndexOf(args, "-galleryLinear") >= 0;
                if (calibration || Array.IndexOf(args, "-galleryTexture") >= 0)
                {
                    target = calibration
                        ? new RenderTexture(1280, 720, 24, RenderTextureFormat.ARGBHalf, RenderTextureReadWrite.Linear)
                        : new RenderTexture(1280, 720, 24, RenderTextureFormat.ARGB32);
                    if (!target.Create()) throw new InvalidOperationException("Gallery texture unavailable");
                    GetComponent<Camera>().targetTexture = target;
                }
                if (calibration)
                {
                    lamp.range = 100;
                    Debug.Log($"Afterlight linear {target.graphicsFormat} range={lamp.range} scale={1 / Mathf.PI:R}");
                }
                Debug.Log($"Afterlight camera enabled={GetComponent<Camera>().isActiveAndEnabled} " +
                          $"target={(target ? "texture" : "window")} graphics={SystemInfo.graphicsDeviceName}");
                StartCoroutine(Record());
            }
            Debug.Log($"Afterlight {route} {SystemInfo.graphicsDeviceType} {Screen.width}x{Screen.height} " +
                      $"GI={gi.enabled.value} multi={gi.lightTransportMultiBounce.value} patches={gi.lightTransportBouncePatchAllocation.value}");
            QualitySettings.vSyncCount = 0;
            Application.targetFrameRate = -1;
            Application.runInBackground = true;
#endif
        }

        void Update()
        {
#if UNITY_ANDROID && !UNITY_EDITOR
            if (!androidRunning) return;
#endif
            if (measure != null)
            {
                int tickNumber = frame + 1;
                if (frame == 0) origin = Time.frameCount;
                if (origin + frame != Time.frameCount || !MeasurementSizeOK())
                    throw new InvalidOperationException("Discontinuous Unity run");
                int index = tickNumber - First;
                if (index >= 0 && index <= Count)
                {
                    clocks[index] = Stopwatch.GetTimestamp();
                    if (index > 0 && FrameTimingManager.GetLatestTimings(1, latest) == 1)
                        timings[index - 1] = latest[0];
                }
                if (index == Count + 16)
                {
                    WriteMeasurement();
#if UNITY_ANDROID && !UNITY_EDITOR
                    FinishAndroid();
                    return;
#else
                    Application.Quit(0);
#endif
                }
                FrameTimingManager.CaptureFrameTimings();
            }
            int tick = fixedStep ? frame : (int)(elapsed * 30);
            var pose = gallery.frames[route == Route.Tour ? tick % gallery.frames.Length : 0];
            Vector3 eye = route == Route.Door ? new Vector3(5.7f, 1.55f, -2.6f) : Gallery.ReflectZ(pose.position);
            transform.SetPositionAndRotation(eye, Gallery.View(pose.rotation));
            lamp.transform.position = Gallery.ReflectZ(pose.lamp);
            lamp.intensity = calibration ? pose.power / Mathf.PI : pose.power;
            lamp.enabled = pose.power > 0;
            if (route == Route.Door)
                partition.localPosition = closed + Vector3.up * (lift * (tick / Mathf.Max(1, switchEvery) % 2));
            ++frame;
            elapsed += Time.unscaledDeltaTime;
        }

        bool MeasurementSizeOK()
        {
#if UNITY_ANDROID && !UNITY_EDITOR
            return AndroidCameraOK();
#else
            return Screen.width == 1280 && Screen.height == 720;
#endif
        }

        // The latest OS timing can lag the simulation. Preserve it as a
        // separate witness and never invent a matching GPU sequence.
        void WriteMeasurement()
        {
            var csv = new StringBuilder();
            int width = target ? target.width : Screen.width;
            int height = target ? target.height : Screen.height;
            csv.AppendLine($"# route={route} shared={shared} graphics={SystemInfo.graphicsDeviceType} " +
                           $"size={width}x{height} version={Application.unityVersion} " +
                           $"frequency={Stopwatch.Frequency} timings={FrameTimingManager.IsFeatureEnabled()}");
            csv.AppendLine("tick,host_ticks,latest_start,latest_cpu_ms,latest_gpu_ms");
            for (int i = 0; i < Count; ++i)
            {
                var t = timings[i];
                csv.AppendFormat(CultureInfo.InvariantCulture, "{0},{1},{2},{3:R},{4:R}\n",
                                 First + i, clocks[i + 1] - clocks[i], t.frameStartTimestamp, t.cpuFrameTime, t.gpuFrameTime);
            }
            using (var stream = new FileStream(measure, FileMode.CreateNew))
            using (var writer = new StreamWriter(stream)) writer.Write(csv.ToString());
            Debug.Log("Afterlight timing complete");
        }

        // This readback path must never be used for timings.
        IEnumerator Record()
        {
            var end = new WaitForEndOfFrame();
            int limit = route == Route.Tour ? 372 : route == Route.Door ? 160 : 90;
            var image = calibration ? new Texture2D(1280, 720, TextureFormat.RGBAHalf, false, true)
                                    : new Texture2D(1280, 720, TextureFormat.RGB24, false);
            for (int i = 1; i <= limit; ++i)
            {
                yield return end;
                if (i < 10)
                    Debug.Log($"Afterlight warmup tick={i} observer={GalleryProbe.Last} active={GalleryProbe.Active} " +
                              $"pipeline={GraphicsSettings.currentRenderPipeline?.name} quality={QualitySettings.GetQualityLevel()}");
                if (frame != i || Screen.width != 1280 || Screen.height != 720 ||
                    i >= 10 && (GalleryProbe.Last != Time.frameCount || GalleryProbe.Active != shared))
                {
                    Debug.LogError($"Afterlight invalid tick={i} update={frame} size={Screen.width}x{Screen.height} " +
                                   $"graphTick={GalleryProbe.Last}/{Time.frameCount} active={GalleryProbe.Active}");
                    Application.Quit(2);
                    yield break;
                }
                if (target) Graphics.Blit(target, (RenderTexture)null);
                if (i < 10 || (calibration && !ProbeTick(i))) continue;
                var previous = RenderTexture.active;
                if (target) RenderTexture.active = target;
                image.ReadPixels(new Rect(0, 0, 1280, 720), 0, 0, false);
                if (target) RenderTexture.active = previous;
                if (calibration)
                    File.WriteAllBytes(Path.Combine(capture, $"{i:D3}.rgba16"), image.GetRawTextureData());
                else
                    File.WriteAllBytes(Path.Combine(capture, $"{i:D3}.png"), image.EncodeToPNG());
            }
            Destroy(image);
            Debug.Log($"Afterlight capture complete ticks={limit} GI={shared} route={route}");
            Application.Quit(0);
        }

        static bool ProbeTick(int i)
        {
            switch (i)
            {
                case 10: case 40: case 41: case 44: case 60: case 80: case 81: case 84:
                case 120: case 121: case 160: case 221: case 325: case 328: case 360: case 361: case 372:
                    return true;
                default:
                    return false;
            }
        }

        void OnDestroy()
        {
            if (!target) return;
            GetComponent<Camera>().targetTexture = null;
            target.Release();
            Destroy(target);
        }
    }
}
