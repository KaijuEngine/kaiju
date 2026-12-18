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
	"kaijuengine.com/engine"
	engineassets "kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/engine/stages"
	audioData "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	cameraData "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	effectData "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	spriteData "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

type productionRequest struct {
	CapabilitiesOnly              bool         `json:",omitempty"`
	Shots                         []renderShot `json:",omitempty"`
	Budgets                       Args         `json:",omitempty"`
	Display                       *rendering.ViewportDisplay
	Root                          string
	Stage                         stages.Stage
	StageThumbnail                string `json:",omitempty"`
	Profile                       lighting.Profile
	Bake                          *lighting.Bake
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

// The production renderer owns thread-affine native state. Keep it out of
// the long-running MCP server, and send the private stage over stdin.
func productionPreview(ctx context.Context, d *Document, a Args, cfg lighting.Config, display *rendering.ViewportDisplay) (mcp.Result, error) {
	var empty mcp.Result
	o := struct {
		previewOptions
		Frames, Settle int
	}{previewOptions: previewOptions{Width: 960, Height: 540}, Frames: 1, Settle: 12}
	data, err := json.Marshal(a)
	if err != nil {
		return empty, err
	}
	if err = json.Unmarshal(data, &o); err != nil {
		return empty, err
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
		Camera: o.Camera, OverridePose: o.Eye != nil || o.LookAt != nil,
		Eye: scene.eye, At: scene.at, Up: scene.up, FOV: scene.fov,
		Width: o.Width, Height: o.Height, Frames: o.Frames, Settle: o.Settle,
	}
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

func runProduction(ctx context.Context, req productionRequest) (mcp.Result, error) {
	var empty mcp.Result
	data, err := json.Marshal(req)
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
	cmd.Stdin = bytes.NewReader(data)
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
	editor_embedded_content.EditorContent
	config lighting.Config
	studio *studioShot
}

func (a *previewAssets) Read(k string) ([]byte, error) {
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
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 128<<20)).Decode(&r); err != nil {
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
	assets.Pfs = d.Files
	assets.SetProjectContentIndex(d.Cache.List())
	host := engine.NewHost("Kaiju lighting capture", nil, assets)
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
		far = r.Display.ViewDistance
	}
	cam.SetProperties(r.FOV, .05, far, float32(r.Width), float32(r.Height))
	cam.SetPositionAndLookAtWithUp(r.Eye, r.At, r.Up)
	if r.Studio != nil && r.Studio.Replay != nil {
		if err := setupStudioReplay(host, cam, r.Studio.Replay); err != nil {
			return err
		}
	}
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
			light2d.BindingKey():    markers.Light,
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
			if err := d.AttachLights2D(host.Lights2D(), s, &e.Transform); err != nil {
				return fmt.Errorf("2D lighting %s: %w", s.Name, err)
			}
			if s.Mesh != "" {
				if _, err := stages.SetupEntityFromDescription(e, host, s); err != nil {
					return fmt.Errorf("%s: %w", s.Name, err)
				}
				if r.StageThumbnail != "" && r.Camera == "" {
					mesh, ok := host.MeshCache().FindMesh(s.Mesh)
					if !ok {
						return fmt.Errorf("missing bounds for %s", s.Name)
					}
					box := mesh.Bounds().Transform(e.Transform.WorldMatrix())
					if haveBounds {
						box = geometry.AABBUnion(overview, box)
					}
					overview, haveBounds = box, true
				}
			}
			for _, b := range s.DataBinding {
				if b.RegistraionKey == effectData.BindingKey() {
					settings, err := d.EffectSettings(b)
					if err != nil {
						return err
					}
					if settings.Ordered2D {
						if err := settings.Attach(e, host, string(s.Id)); err != nil {
							return fmt.Errorf("effect %s: %w", s.Name, err)
						}
					}
				}
				if b.RegistraionKey == grid.GridBindingKey() {
					g, err := d.GridSettings(b)
					if err != nil {
						return fmt.Errorf("grid %s: %w", s.Name, err)
					}
					g.Init(e, host)
				}
				if b.RegistraionKey == grid.LayerBindingKey() {
					settings, err := d.LayerSettings(b)
					if err != nil {
						return fmt.Errorf("tile layer %s: %w", s.Name, err)
					}
					if !settings.Visible {
						continue
					}
					g := grid.GridFor(parent)
					if g == nil {
						return fmt.Errorf("tile layer %s requires a grid parent", s.Name)
					}
					layer := grid.NewLayer(host, e, s.Id)
					if err := layer.Refresh(*g, settings); err != nil {
						return fmt.Errorf("tile layer %s: %w", s.Name, err)
					}
					e.OnDestroy.Add(layer.Close)
					if r.StageThumbnail != "" && r.Camera == "" {
						for _, draw := range layer.Drawings() {
							box := draw.Mesh.Bounds().Transform(e.Transform.WorldMatrix())
							if haveBounds {
								box = geometry.AABBUnion(overview, box)
							}
							overview, haveBounds = box, true
						}
					}
				}
				if b.RegistraionKey == spriteData.BindingKey() {
					settings, err := d.SpriteSettings(b)
					if err != nil {
						return fmt.Errorf("sprite %s: %w", s.Name, err)
					}
					draws, _, err := settings.Drawings(e, host, s.Id)
					if err != nil {
						return fmt.Errorf("sprite %s: %w", s.Name, err)
					}
					host.Drawings.AddDrawings(draws)
					if r.StageThumbnail != "" && r.Camera == "" {
						for _, draw := range draws {
							box := draw.Mesh.Bounds().Transform(e.Transform.WorldMatrix())
							if haveBounds {
								box = geometry.AABBUnion(overview, box)
							}
							overview, haveBounds = box, true
						}
					}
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
						stageCameras[key] = settings.NewCamera(&e.Transform, float32(r.Width), float32(r.Height))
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
	if err = add(r.Stage.Entities, nil); err != nil {
		return err
	}
	if haveBounds {
		frameStageOverview(cam, overview)
	}
	for key, c := range stageCameras {
		if c == nil {
			return fmt.Errorf("camera %s not found", key)
		}
	}
	if c := stageCameras[r.Camera]; c != nil {
		if r.OverridePose {
			c.SetPositionAndLookAt(r.Eye, r.At)
			c.SetLookAtWithUp(r.At, r.Up)
		}
		host.Cameras.Primary.ChangeCamera(c)
	}
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	var samples []rendering.GPUFrameTiming
	var rays []rendering.RayTracingStats
	if len(r.Shots) > 0 {
		// Submit without intermediate readbacks so cuts preserve in-flight
		// history. Drain the timestamp ring only after the last measured pose.
		samples = make([]rendering.GPUFrameTiming, r.Frames)
		rays = make([]rendering.RayTracingStats, r.Frames)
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
					cam.SetProperties(shot.FOV, .05, max(1000, r.Profile.Distance*2), float32(r.Width), float32(r.Height))
					cam.SetPositionAndLookAtWithUp(shot.Eye, shot.At, shot.Up)
					host.Cameras.Primary.ChangeCamera(cam)
				}
			}
			for range shot.Hold {
				host.Update(1.0 / 60)
				host.Render()
				rays[index] = device.RayTracingStats()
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
		return fmt.Errorf("unexpected Vulkan output %dx%d (%d bytes)", w, h, len(pixels))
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
	if r.Studio == nil {
		c := host.PrimaryCamera()
		data["camera"] = Args{"view": c.View(), "projection": c.Projection()}
	}
	data["rayTracing"] = latest
	data["capabilities"] = caps
	if len(r.Shots) > 0 {
		report, err := renderdiag.Report(samples, rays, r.Budgets)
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
	data["target"], data["renderer"], data["width"], data["height"], data["lights"], data["profile"] = "production", "Vulkan", w, h, count, renderdiag.Settings(r.Profile)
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
