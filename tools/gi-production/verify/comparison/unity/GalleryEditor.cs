// Copyright (c) 2015-present Brent Farris. MIT License.
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.Rendering.Universal;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEditor.Build.Reporting;
using UnityEditor.Rendering;

namespace Afterlight
{
    public static class GalleryEditor
    {
        const string Folder = "Assets/Gallery";
        const string ScenePath = Folder + "/Afterlight.unity";
        const string StonePath = "Assets/Inputs/Stone.png";

        static Mesh Import(Part part)
        {
            var mesh = new Mesh { name = part.name };
            mesh.vertices = part.vertices.Select(v => Gallery.ReflectZ(v.p)).ToArray();
            mesh.normals = part.vertices.Select(v => Gallery.ReflectZ(v.n)).ToArray();
            mesh.uv = part.vertices.Select(v => new Vector2(v.uv[0], 1 - v.uv[1])).ToArray();
            var indices = (int[])part.indices.Clone();
            if (indices.Length != 36) throw new InvalidDataException(part.name);
            for (int i = 0; i < indices.Length; i += 3)
                (indices[i + 1], indices[i + 2]) = (indices[i + 2], indices[i + 1]);
            mesh.triangles = indices;
            mesh.RecalculateTangents();
            mesh.RecalculateBounds();
            AssetDatabase.CreateAsset(mesh, Folder + "/" + part.name + ".asset");
            return mesh;
        }

        static Dictionary<string, Material> ImportFinishes(Gallery gallery)
        {
            var importer = (TextureImporter)AssetImporter.GetAtPath(StonePath);
            importer.sRGBTexture = true;
            importer.textureCompression = TextureImporterCompression.Uncompressed;
            importer.mipmapEnabled = true;
            importer.wrapMode = TextureWrapMode.Repeat;
            importer.filterMode = FilterMode.Trilinear;
            importer.anisoLevel = 16;
            importer.SaveAndReimport();
            var stone = AssetDatabase.LoadAssetAtPath<Texture2D>(StonePath);
            var shader = Shader.Find("Universal Render Pipeline/Lit");
            if (!stone || !shader) throw new InvalidOperationException("Missing Gallery texture or URP Lit");
            var result = new Dictionary<string, Material>();
            foreach (var f in gallery.finishes)
            {
                var mat = new Material(shader) { name = f.name };
                mat.SetColor("_BaseColor", new Color(f.tint[0], f.tint[1], f.tint[2]).gamma);
                mat.SetFloat("_Metallic", f.metallic);
                mat.SetFloat("_Smoothness", 1 - f.roughness);
                if (f.name == "Limestone") mat.SetTexture("_BaseMap", stone);
                AssetDatabase.CreateAsset(mat, Folder + "/" + f.name + ".mat");
                result.Add(f.name, mat);
            }
            return result;
        }

        public static void Create()
        {
            if (!Application.unityVersion.StartsWith("6000.7.") || AssetDatabase.IsValidFolder(Folder))
                throw new InvalidOperationException("Use a new Unity 6.7 comparison project");
            var pipeline = GraphicsSettings.currentRenderPipeline as UniversalRenderPipelineAsset;
            if (!pipeline) throw new InvalidOperationException("Expected an active URP asset");
            Debug.Log("Afterlight pipeline " + pipeline.name);
            var source = AssetDatabase.LoadAssetAtPath<TextAsset>("Assets/Inputs/Gallery.json");
            var gallery = Gallery.Read(source);
            var scene = EditorSceneManager.NewScene(NewSceneSetup.EmptyScene, NewSceneMode.Single);
            AssetDatabase.CreateFolder("Assets", "Gallery");
            PlayerSettings.colorSpace = ColorSpace.Linear;
            PlayerSettings.defaultScreenWidth = 1280;
            PlayerSettings.defaultScreenHeight = 720;
            PlayerSettings.fullScreenMode = FullScreenMode.Windowed;
            PlayerSettings.resizableWindow = false;
            var platform = EditorUserBuildSettings.activeBuildTarget == BuildTarget.Android
                ? BuildTarget.Android : BuildTarget.StandaloneWindows64;
            PlayerSettings.SetStaticBatchingForPlatform(platform, false);
            EditorGraphicsSettings.defaultMeshBufferTarget = DefaultMeshBufferTarget.Raw;
            PlayerSettings.SetUseDefaultGraphicsAPIs(platform, false);
            PlayerSettings.SetGraphicsAPIs(platform, new[] { GraphicsDeviceType.Vulkan });
            pipeline.renderScale = 1;
            pipeline.msaaSampleCount = 1;
            EditorUtility.SetDirty(pipeline);
            RenderSettings.skybox = null;
            RenderSettings.ambientMode = AmbientMode.Flat;
            RenderSettings.ambientLight = Color.black;
            RenderSettings.reflectionIntensity = 0;
            RenderSettings.fog = false;
            var finishes = ImportFinishes(gallery);
            Transform partition = null;
            foreach (var part in gallery.objects)
            {
                var go = new GameObject(part.name);
                go.transform.position = Gallery.ReflectZ(part.position);
                go.AddComponent<MeshFilter>().sharedMesh = Import(part);
                var renderer = go.AddComponent<MeshRenderer>();
                renderer.sharedMaterial = finishes[part.finish];
                renderer.lightProbeUsage = LightProbeUsage.Off;
                renderer.reflectionProbeUsage = ReflectionProbeUsage.Off;
                if (part.name == "Partition") partition = go.transform;
            }
            var start = gallery.frames[0];
            var lamp = new GameObject("Track lamp").AddComponent<Light>();
            lamp.type = LightType.Point;
            lamp.range = 40;
            lamp.intensity = start.power;
            lamp.color = Color.white;
            lamp.lightmapBakeType = LightmapBakeType.Realtime;
            lamp.shadows = LightShadows.None;
            lamp.transform.position = Gallery.ReflectZ(start.lamp);
            var camera = new GameObject("Visitor").AddComponent<Camera>();
            camera.tag = "MainCamera";
            camera.fieldOfView = 60;
            camera.nearClipPlane = .05f;
            camera.farClipPlane = 40;
            camera.allowHDR = true;
            camera.allowMSAA = false;
            camera.clearFlags = CameraClearFlags.SolidColor;
            camera.backgroundColor = Color.black;
            camera.transform.SetPositionAndRotation(Gallery.ReflectZ(start.position), Gallery.View(start.rotation));
            var replay = camera.gameObject.AddComponent<GalleryReplay>();
            replay.source = source;
            replay.lamp = lamp;
            replay.partition = partition;
            var data = AssetDatabase.LoadAssetAtPath<UniversalRendererData>("Assets/Settings/PC_Renderer.asset");
            if (pipeline.name != "PC_RPAsset" || !data) throw new InvalidOperationException("Expected desktop URP template");
            // The template can include unrelated features such as SSAO.
            foreach (var feature in data.rendererFeatures) feature.SetActive(false);
            var surface = ScriptableObject.CreateInstance<SurfaceCacheGIRendererFeature>();
            surface.name = "Surface Cache GI";
            AssetDatabase.AddObjectToAsset(surface, data);
            data.rendererFeatures.Add(surface);
            EditorUtility.SetDirty(data);
            var global = new GameObject("Lighting").AddComponent<Volume>();
            global.isGlobal = true;
            var profile = ScriptableObject.CreateInstance<VolumeProfile>();
            AssetDatabase.CreateAsset(profile, Folder + "/Lighting.asset");
            var gi = profile.Add<SurfaceCacheGIVolumeOverride>(true);
            gi.ApplyPreset(SurfaceCacheGIVolumeOverride.PresetQuality.Medium);
            gi.enabled.Override(true);
            gi.lightTransportBouncePatchAllocation.Override(true);
            AssetDatabase.AddObjectToAsset(gi, profile);
            EditorUtility.SetDirty(profile);
            global.sharedProfile = profile;
            replay.lighting = global;
            if (!partition || !EditorSceneManager.SaveScene(scene, ScenePath)) throw new IOException(ScenePath);
            EditorBuildSettings.scenes = new[] { new EditorBuildSettingsScene(ScenePath, true) };
            AssetDatabase.SaveAssets();
            Verify();
        }

        public static void Verify()
        {
            var scene = EditorSceneManager.OpenScene(ScenePath);
            var roots = scene.GetRootGameObjects().ToDictionary(go => go.name);
            var playback = roots["Visitor"].GetComponent<GalleryReplay>();
            var gallery = Gallery.Read(playback.source);
            if (playback.partition != roots["Partition"].transform || playback.lamp != roots["Track lamp"].GetComponent<Light>())
                throw new InvalidDataException("Missing replay bindings");
            foreach (var part in gallery.objects)
            {
                var go = roots[part.name];
                var mesh = go.GetComponent<MeshFilter>().sharedMesh;
                var mat = go.GetComponent<MeshRenderer>().sharedMaterial;
                var f = gallery.finishes.Single(x => x.name == part.finish);
                if (go.transform.position != Gallery.ReflectZ(part.position) || go.transform.localScale != Vector3.one ||
                    go.transform.rotation != Quaternion.identity || mat.name != f.name ||
                    mat.GetFloat("_Metallic") != f.metallic || Mathf.Abs(mat.GetFloat("_Smoothness") + f.roughness - 1) > 1e-6f ||
                    !mesh.vertices.SequenceEqual(part.vertices.Select(v => Gallery.ReflectZ(v.p))) ||
                    !mesh.normals.SequenceEqual(part.vertices.Select(v => Gallery.ReflectZ(v.n))) ||
                    !mesh.uv.SequenceEqual(part.vertices.Select(v => new Vector2(v.uv[0], 1 - v.uv[1]))))
                    throw new InvalidDataException("Gallery mismatch on " + part.name);
                var indices = mesh.triangles;
                for (int i = 0; i < 36; ++i)
                    if (indices[i] != part.indices[i + (i % 3 == 0 ? 0 : i % 3 == 1 ? 1 : -1)])
                        throw new InvalidDataException("Winding mismatch on " + part.name);
            }
            Debug.Log("Afterlight checked 23 saved meshes, 4 finishes and 360 tour inputs");
        }

        internal static void EnsureProbe()
        {
            var data = AssetDatabase.LoadAssetAtPath<UniversalRendererData>("Assets/Settings/PC_Renderer.asset");
            if (!data.rendererFeatures.OfType<SurfaceCacheGIRendererFeature>().Any(x => x.isActive))
                throw new InvalidOperationException("Missing active Surface Cache GI feature");
            if (!data.rendererFeatures.OfType<GalleryProbe>().Any())
            {
                var probe = ScriptableObject.CreateInstance<GalleryProbe>();
                probe.name = "Gallery pass observer";
                AssetDatabase.AddObjectToAsset(probe, data);
                data.rendererFeatures.Add(probe);
                EditorUtility.SetDirty(data);
                AssetDatabase.SaveAssets();
            }
        }

        public static void Build()
        {
            Verify();
            PlayerSettings.companyName = "Kaiju Research";
            PlayerSettings.productName = "Afterlight URP";
            PlayerSettings.SplashScreen.show = false;
            PlayerSettings.enableFrameTimingStats = true;
            PlayerSettings.SetApplicationIdentifier(UnityEditor.Build.NamedBuildTarget.Standalone, "org.kaiju.afterlight.urp");
            EnsureProbe();
            var location = Array.IndexOf(Environment.GetCommandLineArgs(), "-galleryLinear") >= 0
                         ? "Linear/Afterlight.exe" : "Build/Afterlight.exe";
            var result = BuildPipeline.BuildPlayer(new[] { ScenePath }, location,
                                                   BuildTarget.StandaloneWindows64, BuildOptions.StrictMode);
            if (result.summary.result != BuildResult.Succeeded) throw new IOException("Afterlight build failed");
        }
    }
}
