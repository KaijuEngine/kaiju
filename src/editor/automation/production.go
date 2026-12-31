package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	displayproject "kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/compression"
	"kaijuengine.com/engine"
	engineassets "kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
	audioData "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	cameraData "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	effectData "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	materialData "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	skinData "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type productionRequest struct {
	Compression                   *compression.Preview `json:",omitempty"`
	CapabilitiesOnly              bool                 `json:",omitempty"`
	Shots                         []renderShot         `json:",omitempty"`
	Budgets                       Args                 `json:",omitempty"`
	Display                       *rendering.ViewportDisplay
	Root                          string
	Stage                         stages.Stage
	StageThumbnail                string `json:",omitempty"`
	Profile                       lighting.Profile
	Bake                          *lighting.Bake
	GI                            *lighting.GIBake `json:",omitempty"`
	GIPayload                     bool             `json:",omitempty"`
	Camera                        string
	OverridePose                  bool
	Eye, At, Up                   matrix.Vec3
	FOV                           matrix.Float
	Width, Height, Frames, Settle int
	Studio                        *studioShot `json:",omitempty"`
	UI                            *uiShot     `json:",omitempty"`
}
type productionReply struct {
	Data Args
	PNG  []byte
}

func productionRenderer(device *rendering.GPUDevice) string {
	if device.Backend() == rendering.BackendD3D12 {
		return "D3D12"
	}
	return "Vulkan"
}

// The production renderer owns thread-affine native state. Keep it out of
// the long-running MCP server, and send the private stage over stdin.
func productionPreview(ctx context.Context, d *Document, a Args, cfg lighting.Config, display *rendering.ViewportDisplay) (mcp.Result, error) {
	var empty mcp.Result
	o := struct {
		previewOptions
		Preset         string
		Frames, Settle int
	}{previewOptions: previewOptions{Width: 960, Height: 540}, Frames: 1, Settle: 12}
	data, err := json.Marshal(a)
	if err != nil {
		return empty, err
	}
	if err = json.Unmarshal(data, &o); err != nil {
		return empty, err
	}
	if _, width := a["width"]; !width && a["height"] == nil && d.Files != nil {
		o.Width, o.Height, err = displayproject.SavedPreview(d.Files.Root, o.Preset, o.Width, o.Height)
		if err != nil {
			return empty, err
		}
	}
	if o.Width < 64 || o.Height < 64 || o.Width > 4096 || o.Height > 4096 || o.Frames < 1 || o.Frames > 240 || o.Settle < 0 || o.Settle > 240 {
		return empty, errors.New("expected 64..4096 pixels, 1..240 frames and 0..240 settle frames")
	}
	if o.Time != nil {
		d, err = d.AtTime(ctx, *o.Time)
		if err != nil {
			return empty, err
		}
	}
	scene, err := productionCamera(ctx, d, o.previewOptions)
	if err != nil {
		return empty, err
	}
	req := productionRequest{
		Display: display, Root: d.Files.Root.Name(), Stage: d.Stage,
		Profile: cfg.Resolve(d.Stage.Id, runtime.GOOS), Bake: cfg.BakeFor(d.Stage.Id, runtime.GOOS),
		GI:     cfg.GIFor(d.Stage.Id, runtime.GOOS),
		Camera: o.Camera, OverridePose: o.Eye != nil || o.LookAt != nil,
		Eye: scene.eye, At: scene.at, Up: scene.up, FOV: scene.fov,
		Width: o.Width, Height: o.Height, Frames: o.Frames, Settle: o.Settle,
	}
	applyTextureOverride(ctx, &req)
	return runProduction(ctx, req)
}

func productionCamera(ctx context.Context, d *Document, o previewOptions) (previewScene, error) {
	scene := previewScene{meshes: map[string]meshData{}, up: matrix.Vec3Up(), fov: 55}
	if o.Camera != "" {
		scene.meshes = nil
	}
	if o.Camera != "" || o.Eye == nil || o.LookAt == nil {
		if err := scene.collect(ctx, d, d.Stage.Entities, matrix.Mat4Identity(), o.Camera); err != nil {
			return scene, err
		}
	}
	if err := scene.frameCamera(o); err != nil {
		return scene, err
	}
	return scene, nil
}

// A private draft has no disk asset. Keep its binary archive separate from
// the size-limited control JSON so a large field never needs a base64 copy.
func productionInput(req productionRequest) (io.Reader, error) {
	var payload []byte
	if req.Profile.BakedGI.Enabled && req.GI != nil && req.GI.Field != nil {
		var err error
		payload, err = req.GI.Field.MarshalBinary()
		if err != nil {
			return nil, err
		}
	}
	req.GIPayload = len(payload) > 0
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	return io.MultiReader(bytes.NewReader(data), bytes.NewReader(payload)), nil
}

func readProductionInput(in io.Reader, maxJSON int64, r *productionRequest) error {
	dec := json.NewDecoder(io.LimitReader(in, maxJSON))
	if err := dec.Decode(r); err != nil {
		return err
	}
	if !r.GIPayload {
		return nil
	}
	if r.GI == nil || !r.Profile.BakedGI.Enabled {
		return errors.New("unexpected production GI data")
	}
	// Validate against the production format without marking a temporary
	// preview as publishable. The original manifest keeps its preview flag.
	header := *r.GI
	header.Preview = false
	if err := header.Validate(); err != nil {
		return err
	}
	raw := make([]byte, header.Bytes)
	if _, err := io.ReadFull(io.MultiReader(dec.Buffered(), in), raw); err != nil {
		return fmt.Errorf("read production GI: %w", err)
	}
	field, err := header.Decode(raw)
	if err != nil {
		return err
	}
	r.GI.Field = field
	return nil
}

func runProduction(ctx context.Context, req productionRequest) (mcp.Result, error) {
	var empty mcp.Result
	input, err := productionInput(req)
	if err != nil {
		return empty, err
	}
	exe, err := os.Executable()
	if err != nil {
		return empty, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "production-worker")
	if req.UI != nil {
		// UI scale is initialized before main. Pin only the isolated worker.
		cmd.Env = append(os.Environ(), "KAIJU_UI_SCALE="+strconv.FormatFloat(req.UI.DPR, 'g', -1, 64))
	}
	cmd.Stdin = input
	var logs bytes.Buffer
	cmd.Stderr = &logs
	out, err := cmd.Output()
	if err != nil {
		msg := logs.String()
		return empty, fmt.Errorf("production preview: %w: %s", err, msg[max(0, len(msg)-1600):])
	}
	if idx := strings.Index(logs.String(), "Validation Error"); idx >= 0 {
		return empty, fmt.Errorf("production validation: %s", logs.String()[idx:min(logs.Len(), idx+1600)])
	}
	var result productionReply
	if err = json.Unmarshal(out, &result); err != nil {
		return empty, fmt.Errorf("production result: %w", err)
	}
	return mcp.Result{Data: result.Data, PNG: result.PNG}, nil
}

// Production capture runs built-in meshes, materials and lights only. Never
// build or execute project code or resolve absolute workstation paths.
type previewAssets struct {
	textureID string
	candidate []byte
	editor_embedded_content.EditorContent
	config lighting.Config
	studio *studioShot
}

func (a *previewAssets) Read(k string) ([]byte, error) {
	if len(a.candidate) > 0 && k == a.textureID {
		return a.candidate, nil
	}
	if a.studio != nil && a.studio.Replay != nil && a.studio.Replay.Diagnostic != nil {
		switch k {
		case probeMaterial:
			return a.studio.Replay.Diagnostic, nil
		case probePass, probePipeline:
			return a.probeResource(k)
		}
	}
	if k == studioPreviewAsset && a.studio != nil {
		return a.studio.Material, nil
	}
	if k == lighting.AssetKey {
		return json.Marshal(a.config)
	}
	if !filepath.IsLocal(k) {
		return nil, fmt.Errorf("invalid asset key %q", k)
	}
	return a.EditorContent.Read(k)
}
func (a *previewAssets) ReadText(k string) (string, error) { b, e := a.Read(k); return string(b), e }
func (a *previewAssets) Exists(k string) bool {
	if a.studio != nil && a.studio.Replay != nil && a.studio.Replay.Diagnostic != nil && (k == probePass || k == probePipeline || k == probeMaterial) {
		return true
	}
	return k == studioPreviewAsset && a.studio != nil || k == lighting.AssetKey || filepath.IsLocal(k) && a.EditorContent.Exists(k)
}

func RunProductionWorker() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	writer := os.Stdout
	os.Stdout = os.Stderr
	var r productionRequest
	if err := readProductionInput(os.Stdin, 128<<20, &r); err != nil {
		return err
	}
	if r.UI != nil {
		return renderUIWorker(r, writer)
	}
	if len(r.Shots) > 0 && (r.Frames < len(r.Shots) || r.Frames > 240 || r.Settle < 0 || r.Settle > 240) {
		return errors.New("invalid traversal profiling window")
	}
	d, err := authoring.Open(r.Root, r.StageThumbnail)
	if err != nil {
		return err
	}
	defer d.Close()
	if r.StageThumbnail != "" {
		r.Stage = d.Stage
		r.Camera, err = stageThumbnailCamera(d.Stage.Entities)
		if err != nil {
			return err
		}
	}
	if err = r.Profile.Validate(); err != nil {
		return err
	}
	cfg := lighting.Config{Default: r.Profile}
	if r.Profile.Skylight.Mode == "baked" {
		if r.Stage.Id == "" || !r.Bake.Matches(r.Profile.Skylight) {
			return errors.New("missing or outdated visibility bake, run render.bake")
		}
		cfg.Default.Skylight.Mode = "off"
		cfg = cfg.With(r.Stage.Id, "", r.Profile, false).WithBake(r.Stage.Id, "", r.Bake)
	}
	assets := &previewAssets{config: cfg, studio: r.Studio}
	if err := d.Cache.UsePreviewMeshes(d.Files); err != nil {
		return err
	}
	assets.Pfs = d.Files
	assets.SetProjectContentIndex(d.Cache.List())
	if r.Compression != nil {
		_, _, candidate, err := r.Compression.Candidate(context.Background(), d.Files, d.Cache)
		if err != nil {
			return err
		}
		assets.textureID, assets.candidate = r.Compression.ID, candidate
	}
	host := engine.NewHost("Kaiju lighting capture", nil, assets)
	host.SetPixelsPerUnit(d.PixelsPerUnit())
	host.HiddenWindow = true
	if err = host.Initialize(r.Width, r.Height, 0, 0, nil); err != nil {
		return err
	}
	if err = host.InitializeRenderer(); err != nil {
		return err
	}
	defer host.Teardown()
	if r.CapabilitiesOnly {
		caps := host.Window.GpuInstance.PrimaryDevice().RayTracingCapabilities()
		if !caps.Forced {
			caps.RequestedBackend = r.Profile.RayTracing.Backend.String()
		}
		return json.NewEncoder(writer).Encode(struct {
			Data rendering.RayTracingCapabilities
		}{caps})
	}
	v, _ := host.RenderViews.Default()
	if r.Profile.BakedGI.Enabled && r.GI != nil {
		r.GI.Field, err = r.GI.ReadField(d.Files)
		if err != nil {
			return fmt.Errorf("production GI: %w", err)
		}
		host.LightingProfiles = host.LightingProfiles.WithGI(r.Stage.Id, runtime.GOOS, r.GI)
	}
	host.ApplyStageLighting(r.Stage.Id)
	if r.Studio != nil {
		v.SetIsolatedSky(host.Window.GpuInstance.PrimaryDevice(), r.Studio.Sky)
		if r.Studio.Time != nil {
			v.SetShaderTime(*r.Studio.Time)
		}
	}
	if v.Lighting() != r.Profile {
		return errors.New("renderer did not load the requested lighting profile")
	}
	if r.Studio != nil && r.Studio.Camera != nil {
		if err := rendering.ValidateCameraProgram(r.Studio.Camera); err != nil {
			return err
		}
		if err := v.SetLighting(r.Studio.Camera.PreviewProfile(r.Profile)); err != nil {
			return err
		}
	}
	if r.Display != nil {
		if err := v.SetViewportDisplay(*r.Display, rendering.GridXZ, 1); err != nil {
			return err
		}
	}
	// The sky and viewport grid still need a color and depth attachment
	// when the stage is empty or contains only light and camera entities.
	base, err := host.MaterialCache().Material(engineassets.MaterialDefinitionBasic)
	if err != nil {
		return err
	}
	host.Drawings.RequireWorldPass(base)
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	far := max(1000, r.Profile.Distance*2)
	if r.Display != nil {
		far = matrix.Float(r.Display.ViewDistance)
	}
	cam.SetProperties(float32(r.FOV), .05, float32(far), float32(r.Width), float32(r.Height))
	cam.SetPositionAndLookAtWithUp(r.Eye, r.At, r.Up)
	if r.Studio != nil && r.Studio.Replay != nil {
		if err := setupStudioReplay(host, cam, r.Studio.Replay); err != nil {
			return err
		}
	}
	stageCameras, count, err := r.loadStage(host, cam)
	if err != nil {
		return err
	}
	return r.renderStage(host, cam, stageCameras, count, writer)
}

// Keep the model reader local to this traversal. A later capture may see
// reimported geometry under the same asset ID.
func (r *productionRequest) loadStage(host *engine.Host, cam *cameras.StandardCamera) (map[string]cameras.Camera, int, error) {
	var models kaiju_mesh.MeshReader
	var add func([]stages.EntityDescription, *engine.Entity) error
	var overview geometry.AABB
	haveBounds := false
	count := 0
	// Rebuild only the requested camera bindings on the same transform tree
	// as the meshes. The runtime resolves projection, viewport fit and pose.
	stageCameras := map[string]cameras.Camera{}
	for _, shot := range r.Shots {
		stageCameras[shot.Camera] = nil
	}
	stageCameras[r.Camera] = nil
	delete(stageCameras, "")
	var markerKinds map[string]markers.Kind
	if r.Display != nil && r.Display.Helpers && r.Display.Markers.Enabled {
		markerKinds = map[string]markers.Kind{lights.BindingKey(): markers.Light,
			cameraData.BindingKey(): markers.Camera, effectData.BindingKey(): markers.Effect,
			audioData.SoundBindingKey(): markers.Sound, audioData.MusicBindingKey(): markers.Music}
	}
	add = func(list []stages.EntityDescription, parent *engine.Entity) error {
		for i := range list {
			s := &list[i]
			e := host.NewEntity()
			if parent != nil {
				e.SetParent(parent)
			}
			e.Transform.SetPosition(s.Position)
			e.Transform.SetRotation(s.Rotation)
			e.Transform.SetScale(s.Scale)
			for _, b := range s.DataBinding {
				if b.RegistraionKey != materialData.RVTVolumeKey() {
					continue
				}
				volume := materialData.DefaultRVTVolume()
				raw, err := json.Marshal(b.Fields)
				if err != nil {
					return err
				}
				if err = json.Unmarshal(raw, &volume); err != nil {
					return fmt.Errorf("RVT volume %s: %w", s.Name, err)
				}
				if _, err := materialData.AttachRVTVolume(host, e, volume); err != nil {
					return fmt.Errorf("RVT volume %s: %w", s.Name, err)
				}
			}
			if s.Mesh != "" {
				var vt materialData.TerrainVT
				for _, b := range s.DataBinding {
					if b.RegistraionKey != materialData.TerrainVTKey() {
						continue
					}
					vt = materialData.DefaultTerrainVT()
					raw, err := json.Marshal(b.Fields)
					if err != nil {
						return err
					}
					if err = json.Unmarshal(raw, &vt); err != nil {
						return fmt.Errorf("terrain texture %s: %w", s.Name, err)
					}
					break
				}
				if vt.WritesTerrainVT() {
					e.AddNamedData(engine.TextureWriterMeshKey, s.Mesh)
				}
				if _, err := stages.SetupMeshWithTextures(e, host, s, &models, vt.UsesDynamicTextures()); err != nil {
					return fmt.Errorf("%s: %w", s.Name, err)
				}
				for _, b := range s.DataBinding {
					if b.RegistraionKey != skinData.BindingKey() {
						continue
					}
					var cfg skinData.SkinAnimationEntityData
					raw, err := json.Marshal(b.Fields)
					if err != nil {
						return err
					}
					if err = json.Unmarshal(raw, &cfg); err != nil {
						return fmt.Errorf("animation %s: %w", s.Name, err)
					}
					if cfg.MeshId == "" {
						cfg.MeshId = content_id.Mesh(s.Mesh)
					}
					if err = cfg.ApplyInitialPose(e, host); err != nil {
						return fmt.Errorf("pose %s: %w", s.Name, err)
					}
				}
				if vt.Enabled {
					if err := materialData.BindTerrainVT(host, e, vt); err != nil {
						return fmt.Errorf("terrain texture %s: %w", s.Name, err)
					}
				}
				if r.StageThumbnail != "" && r.Camera == "" {
					mesh, ok := host.MeshCache().FindMesh(s.Mesh)
					if !ok {
						return fmt.Errorf("missing bounds for %s", s.Name)
					}
					for _, v := range e.NamedData(kaiju_mesh.MorphMeshKey) {
						if instance, ok := v.(*rendering.Mesh); ok {
							mesh = instance
							break
						}
					}
					box := mesh.Bounds().Transform(e.Transform.WorldMatrix())
					if haveBounds {
						box = geometry.AABBUnion(overview, box)
					}
					overview, haveBounds = box, true
				}
			}
			for _, b := range s.DataBinding {
				if b.RegistraionKey == lights.GIContributionKey() {
					mode, _ := b.Fields["Mode"].(string)
					lights.GIContribution{Mode: mode}.Init(e, host)
				}
				if b.RegistraionKey == engine_entity_data_sprite.BindingKey() {
					var cfg engine_entity_data_sprite.SpriteEntityData
					raw, err := json.Marshal(b.Fields)
					if err != nil {
						return err
					}
					if err = json.Unmarshal(raw, &cfg); err != nil {
						return fmt.Errorf("sprite %s: %w", s.Name, err)
					}
					cfg.AutoPlay = false // deterministic first frame, as measured by stage.bounds
					cfg.Init(e, host)
				}
				if b.RegistraionKey == cameraData.BindingKey() {
					if r.StageThumbnail != "" && (s.Id != r.Camera || b.Fields["IsMainCamera"] != true) {
						continue
					}
					for _, key := range []string{s.Id, s.Name} {
						if _, requested := stageCameras[key]; !requested {
							continue
						}
						settings := cameraData.NewCameraDataBinding()
						raw, err := json.Marshal(b.Fields)
						if err != nil {
							return err
						}
						if err := json.Unmarshal(raw, &settings); err != nil {
							return fmt.Errorf("camera %s: %w", key, err)
						}
						stageCameras[key] = settings.NewPreviewCameraForPPU(&e.Transform, float32(r.Width), float32(r.Height), host.PixelsPerUnit())
					}
				}
				if kind, ok := markerKinds[b.RegistraionKey]; ok && markers.Enabled(kind, r.Display.Markers) {
					m := markers.AttachEditor(host, e, kind, 0)
					if m == nil {
						return fmt.Errorf("failed to attach viewport marker to %s", s.Name)
					}
					m.SetDisplay(r.Display.Markers)
				}
				if b.RegistraionKey != lights.BindingKey() {
					continue
				}
				l := lights.LightEntityData{Intensity: 5, Diffuse: matrix.Vec3One(), Specular: matrix.Vec3One(), Ambient: matrix.Vec3{.1, .1, .1}, Constant: 1, Linear: .0014, Quadratic: .000007, Cutoff: .8433914, OuterCutoff: .6360782}
				raw, err := json.Marshal(b.Fields)
				if err != nil {
					return err
				}
				if err = json.Unmarshal(raw, &l); err != nil {
					return err
				}
				l.Init(e, host)
				count++
			}
			if err := add(s.Children, e); err != nil {
				return err
			}
		}
		return nil
	}
	if err := add(r.Stage.Entities, nil); err != nil {
		return nil, 0, err
	}
	if haveBounds {
		frameStageOverview(cam, overview)
	}
	for key, c := range stageCameras {
		if c == nil {
			return nil, 0, fmt.Errorf("camera %s not found", key)
		}
	}
	if c := stageCameras[r.Camera]; c != nil {
		if r.OverridePose {
			c.SetPositionAndLookAt(r.Eye, r.At)
			c.SetLookAtWithUp(r.At, r.Up)
		}
		host.Cameras.Primary.ChangeCamera(c)
	}
	return stageCameras, count, nil
}

func (r *productionRequest) renderStage(host *engine.Host, cam *cameras.StandardCamera, stageCameras map[string]cameras.Camera, count int, writer io.Writer) error {
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	var samples []rendering.GPUFrameTiming
	var rays []rendering.RayTracingStats
	var local []rendering.LocalShadowStats
	if len(r.Shots) > 0 {
		// Submit without intermediate readbacks so cuts preserve in-flight
		// history. Drain the timestamp ring only after the last measured pose.
		samples = make([]rendering.GPUFrameTiming, r.Frames)
		rays = make([]rendering.RayTracingStats, r.Frames)
		local = make([]rendering.LocalShadowStats, r.Frames)
		view, _ := host.RenderViews.Default()
		for range r.Settle + 4 {
			host.Update(1.0 / 60)
			host.Render()
		}
		device.CaptureGPUTimings(samples)
		index := 0
		for pose, shot := range r.Shots {
			if shot.Hold < 1 || shot.Hold > len(samples)-index {
				return errors.New("invalid camera hold")
			}
			if pose > 0 {
				if c := stageCameras[shot.Camera]; c != nil {
					host.Cameras.Primary.ChangeCamera(c)
				} else {
					cam.SetProperties(float32(shot.FOV), .05, float32(max(1000, r.Profile.Distance*2)), float32(r.Width), float32(r.Height))
					cam.SetPositionAndLookAtWithUp(shot.Eye, shot.At, shot.Up)
					host.Cameras.Primary.ChangeCamera(cam)
				}
			}
			for range shot.Hold {
				host.Update(1.0 / 60)
				host.Render()
				rays[index] = device.RayTracingStats()
				if view != nil {
					local[index] = view.LocalShadowStats()
				}
				index++
			}
		}
		device.CaptureGPUTimings(nil)
		if index != len(samples) {
			return errors.New("incomplete camera traversal")
		}
	} else if r.Studio != nil && r.Studio.Replay != nil && r.Studio.Replay.Timing {
		if r.Frames < 1 || r.Frames > 240 || r.Settle < 0 || r.Settle > 240 {
			return errors.New("invalid Studio profiling window")
		}
		// This worker renders synchronously. Capture only submissions after
		// warmup and recycle each fence before reading the timestamp slots.
		// Polling GPUTiming here can count the tail of warmup as samples.
		for range r.Settle + 4 {
			host.Update(1.0 / 60)
			host.Render()
		}
		samples = make([]rendering.GPUFrameTiming, r.Frames)
		device.CaptureGPUTimings(samples)
		for range r.Frames + len(device.LogicalDevice.SwapChain.Images) {
			host.Update(1.0 / 60)
			host.Render()
		}
		device.CaptureGPUTimings(nil)
	} else {
		for i := 0; i < r.Settle+4+r.Frames; i++ {
			host.Update(1.0 / 60)
			host.Render()
			if i >= r.Settle+4 {
				samples = append(samples, device.GPUTiming())
			}
		}
	}
	pixels, err := device.ScreenshotRGBA()
	if err != nil {
		return err
	}
	size := device.LogicalDevice.SwapChain.Extent
	w, h := int(size.X()), int(size.Y())
	if w != r.Width || h != r.Height || len(pixels) != 4*w*h {
		return fmt.Errorf("unexpected %s output %dx%d (%d bytes)", device.Backend(), w, h, len(pixels))
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, &image.RGBA{Pix: pixels, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}); err != nil {
		return err
	}
	latest := RayTracingReport(device)
	caps := device.RayTracingCapabilities()
	if len(r.Shots) > 0 {
		for range len(device.LogicalDevice.SwapChain.Images) {
			host.Update(1.0 / 60)
			host.Render()
		}
	}
	data := LightingTimings(samples)
	if v, ok := host.RenderViews.Default(); ok {
		data["bakedGI"] = v.ProbeStats()
	}
	if r.Studio == nil {
		c := host.PrimaryCamera()
		data["camera"] = Args{"view": c.View(), "projection": c.Projection()}
	}
	data["rayTracing"] = latest
	data["capabilities"] = caps
	if len(r.Shots) > 0 {
		report, err := renderdiag.LightingReport(samples, rays, local, r.Budgets)
		if err != nil {
			return err
		}
		frames := report["samples"].([]any)
		index := 0
		for pose, shot := range r.Shots {
			for range shot.Hold {
				frames[index].(Args)["pose"] = pose + 1
				index++
			}
		}
		for k, v := range report {
			data[k] = v
		}
	}
	if r.Studio != nil && r.Studio.Replay != nil {
		if err := finishStudioReplay(host, r.Studio.Replay, samples, data, &buf); err != nil {
			return err
		}
	}
	data["target"], data["renderer"], data["width"], data["height"], data["lights"], data["profile"] = "production", productionRenderer(device), w, h, count, renderdiag.Settings(r.Profile)
	if r.Display != nil {
		data["target"], data["display"] = "viewport", *r.Display
	}
	return json.NewEncoder(writer).Encode(productionReply{data, buf.Bytes()})
}

// RayTracingReport describes the latest primary view recording. Its counters
// are independent of the sampled GPU timing window.
func RayTracingReport(device *rendering.GPUDevice) Args {
	return renderdiag.Rays(device)
}

func LightingTimings(samples []rendering.GPUFrameTiming) Args {
	var total, shadow, sky time.Duration
	passes := make(map[string]float64)
	var updated, upload, bytes int
	var pages, full, n, cached, deferred int
	var last uint64
	for _, s := range samples {
		if !s.Supported || s.Sequence == last {
			continue
		}
		last = s.Sequence
		n++
		total += s.Duration
		updated += s.Skylight.Updated
		upload += s.Skylight.UploadedBytes
		bytes = max(bytes, s.Skylight.BufferBytes)
		pages += s.ShadowPagesUpdated
		full += s.FullCascades
		for _, c := range s.ShadowCache {
			cached += int(c.Cached)
			deferred += int(c.Deferred)
		}
		for _, p := range s.Passes[:s.Count] {
			passes[p.Name] += float64(p.Duration) / float64(time.Millisecond)
			if p.Name == "sky_visibility" {
				sky += p.Duration
			}
			if len(p.Name) >= 15 && p.Name[:15] == "light_offscreen" {
				shadow += p.Duration
			}
		}
	}
	result := Args{"frames": n, "timestamps": n > 0, "pages": pages, "fullCascades": full, "cachedCascades": cached, "deferredCascades": deferred}
	if n > 0 {
		for name := range passes {
			passes[name] /= float64(n)
		}
		result["passMeanMS"] = passes
		result["skyMeanMS"] = float64(sky) / 1e6 / float64(n)
		result["skyUpdated"], result["skyUploadBytes"], result["skyBufferBytes"] = updated, upload, bytes
		result["gpuMeanMS"] = float64(total) / float64(time.Millisecond) / float64(n)
		result["shadowMeanMS"] = float64(shadow) / float64(time.Millisecond) / float64(n)
	}
	return result
}
