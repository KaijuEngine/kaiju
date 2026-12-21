// Copyright (c) 2015-present Brent Farris. MIT License.

package automation

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"slices"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

const (
	probeMaterial    = "__kaiju_studio_probe.material"
	probePass        = "studio-probe.renderpass"
	probePipeline    = "studio-probe.shaderpipeline"
	probeAttachments = 7
)

// StudioFrame is a value snapshot of the view. Never pass live render resources
// or project code to the worker. X and Y increase from the top left.
type StudioFrame struct {
	Palette              *authoring.StudioPalette `json:",omitempty"`
	Revision, Mesh       string
	Model                matrix.Mat4
	Eye, At, Up          matrix.Vec3
	FOV, Near, Far, Time matrix.Float
	Width, Height        int
	Sky                  rendering.SkyEnvironment
	Lighting             lighting.Profile
	Board, Fit, Frozen   bool
	Playing              bool `json:"-"`
}

type studioReplay struct {
	Inputs                  map[string]matrix.Float `json:",omitempty"`
	Timing                  bool
	Frame                   StudioFrame
	Points                  []image.Point
	Coverage, Masked, Scene bool
	Diagnostic              []byte
}

// Derive this temporary pass from the same camera-depth and renderer input
// contracts as editor picking and transparency. None of this enters a game.
func (a *previewAssets) probeResource(k string) ([]byte, error) {
	r := a.studio.Replay
	count := probeAttachments
	if r.Coverage {
		count = 3
	}
	read := func(key string, v any) error {
		raw, err := a.EditorContent.Read(key)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, v)
	}
	if k == probePipeline {
		var p rendering.ShaderPipelineData
		if err := read("basic.shaderpipeline", &p); err != nil {
			return nil, err
		}
		p.Name = "studio-probe"
		if r.Masked {
			p.Rasterization.CullMode = "None"
		}
		blend := p.ColorBlendAttachments[1]
		if r.Coverage {
			p.DepthStencil.DepthTestEnable = false
			p.DepthStencil.DepthWriteEnable = false
			blend.BlendEnable = true
			blend.DstColorBlendFactor = "One"
			blend.DstAlphaBlendFactor = "One"
		}
		p.ColorBlendAttachments = slices.Repeat([]rendering.ShaderPipelineColorBlendAttachments{blend}, count)
		return json.Marshal(p)
	}
	var pass rendering.RenderPassData
	if err := read("editor_picking.renderpass", &pass); err != nil {
		return nil, err
	}
	pass.Name = "studio-probe"
	color, depth := pass.AttachmentDescriptions[0], pass.AttachmentDescriptions[1]
	color.Format = "R32g32b32a32Sfloat"
	if r.Coverage {
		color.Format = "R16g16b16a16Sfloat"
	}
	pass.AttachmentDescriptions = nil
	sub := &pass.SubpassDescriptions[0]
	sub.ColorAttachmentReferences = nil
	for i := range count {
		color.Image.Name = fmt.Sprintf("studio-probe.%d", i)
		pass.AttachmentDescriptions = append(pass.AttachmentDescriptions, color)
		sub.ColorAttachmentReferences = append(sub.ColorAttachmentReferences, rendering.RenderPassAttachmentReference{Attachment: uint32(i), Layout: "ColorAttachmentOptimal"})
	}
	depth.Image.Name = "studio-probe.depth"
	sub.DepthStencilAttachment[0].Attachment = uint32(count)
	pass.AttachmentDescriptions = append(pass.AttachmentDescriptions, depth)
	if r.Scene {
		var transparent rendering.RenderPassData
		if err := read("transparent.renderpass", &transparent); err != nil {
			return nil, err
		}
		pass.SubpassDependencies = transparent.SubpassDependencies[:1]
		for _, input := range transparent.SubpassDescriptions[0].InputAttachmentReferences {
			src := transparent.AttachmentDescriptions[input.Attachment]
			input.Attachment = uint32(len(pass.AttachmentDescriptions))
			sub.InputAttachmentReferences = append(sub.InputAttachmentReferences, input)
			pass.AttachmentDescriptions = append(pass.AttachmentDescriptions, src)
		}
	}
	return json.Marshal(pass)
}

func setupStudioReplay(h *engine.Host, cam *cameras.StandardCamera, r *studioReplay) error {
	f := r.Frame
	if f.Width < 64 || f.Height < 64 || f.Width > 4096 || f.Height > 4096 || (r.Diagnostic != nil && f.Width*f.Height > 4200000) {
		return errors.New("invalid probe surface dimensions")
	}
	cam.SetProperties(float32(f.FOV), float32(f.Near), float32(f.Far), float32(f.Width), float32(f.Height))
	cam.SetPositionAndLookAtWithUp(f.Eye, f.At, f.Up)
	mesh, _, err := authoring.StudioMesh(h, f.Mesh)
	if err != nil {
		return err
	}
	if f.Fit {
		bounds := mesh.Bounds()
		scale := min(1, matrix.Float(f.Width)/matrix.Float(f.Height)) / max(1e-7, bounds.Extent[0], bounds.Extent[1], bounds.Extent[2])
		f.Model.Scale(matrix.Vec3One().Scale(scale))
		f.Model.SetTranslation(bounds.Center.Scale(-scale))
	}
	if f.Board {
		if _, err := authoring.StudioGround(h, 0, f.Lighting.Enabled); err != nil {
			return err
		}
	}
	if r.Diagnostic != nil && h.Window.GpuInstance.PrimaryDevice().PhysicalDevice.Properties.Limits.MaxColorAttachments < probeAttachments && !r.Coverage {
		return errors.New("pixel probes need seven color attachments on this device")
	}
	for _, key := range []string{studioPreviewAsset, probeMaterial} {
		if key == probeMaterial && r.Diagnostic == nil {
			break
		}
		mat, err := h.MaterialCache().Material(key)
		if err != nil {
			return err
		}
		data, err := mat.NewInstance()
		if err != nil {
			return err
		}
		for id, value := range r.Inputs {
			handle, err := data.Response(id)
			if err != nil {
				return err
			}
			if err := handle.Set(value); err != nil {
				return err
			}
		}
		data.SetModel(f.Model)
		if f.Palette != nil {
			if err := authoring.StudioBindPose(data.SkinningHeader(), f.Palette.Joints, f.Model); err != nil {
				return err
			}
		}
		h.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Material: mat, ShaderData: data, SkipShadows: key == probeMaterial || !f.Lighting.Enabled})
	}
	return nil
}

func summarizeGPU(samples []rendering.GPUFrameTiming) ms.GPUProfile {
	report := ms.GPUProfile{Passes: map[string]ms.PassTimings{}, Requested: len(samples)}
	passes := map[string][]float64{}
	var times []float64
	var seq uint64
	for _, s := range samples {
		if !s.Supported || s.Sequence <= seq {
			continue
		}
		if seq != 0 {
			report.Skipped += int(s.Sequence - seq - 1)
		}
		seq = s.Sequence
		times = append(times, float64(s.Duration)/1e6)
		report.DroppedPasses += s.Dropped
		for _, p := range s.Passes[:s.Count] {
			passes[p.Name] = append(passes[p.Name], float64(p.Duration)/1e6)
		}
	}
	report.Frames = len(times)
	report.Supported = len(times) > 0
	if !report.Supported {
		report.Reason = "No completed Vulkan timestamp samples on this device"
		return report
	}
	median := func(t []float64) float64 {
		n := len(t)
		return (t[n/2] + t[(n-1)/2]) / 2
	}
	summary := func(t []float64) ms.PassTimings {
		slices.Sort(t)
		n := len(t)
		p := ms.PassTimings{Samples: n, MedianMS: median(t), P95MS: t[(n*95-1)/100]}
		for i, v := range t {
			t[i] = math.Abs(v - p.MedianMS)
		}
		slices.Sort(t)
		p.MADMS = median(t)
		return p
	}
	s := summary(times)
	report.MedianMS, report.P95MS, report.MADMS = s.MedianMS, s.P95MS, s.MADMS
	for name, t := range passes {
		report.Passes[name] = summary(t)
	}
	return report
}

func finishStudioReplay(h *engine.Host, r *studioReplay, samples []rendering.GPUFrameTiming, out Args, buf *bytes.Buffer) error {
	if r.Diagnostic == nil {
		report := summarizeGPU(samples)
		if !report.Supported && h.Window.GpuInstance.PrimaryDevice().Backend() == rendering.BackendD3D12 {
			report.Reason = "D3D12 GPU timestamps are unavailable"
		}
		props := &h.Window.GpuInstance.PrimaryDevice().PhysicalDevice.Properties
		report.Device, report.Driver = props.DeviceName, props.DriverVersion
		report.Mesh, report.Time = r.Frame.Mesh, r.Frame.Time
		report.Shadows, report.Ground = r.Frame.Lighting.Enabled, r.Frame.Board
		if p := r.Frame.Palette; p != nil {
			report.Clip, report.PoseTime, report.StagePose = p.Pose.Clip, p.Pose.Time, p.Pose.Stage
		}
		report.Width, report.Height = r.Frame.Width, r.Frame.Height
		out["gpu"] = report
		return nil
	}
	mat, ok := h.MaterialCache().FindMaterial(probeMaterial)
	if !ok {
		return errors.New("diagnostic pass was not built")
	}
	pass := mat.RenderPass()
	gpu := h.Window.GpuInstance.PrimaryDevice()
	if r.Coverage {
		w, height := r.Frame.Width, r.Frame.Height
		raw, err := gpu.TextureReadRegion(pass.Texture(0), matrix.Vec4i{0, 0, int32(w), int32(height)})
		if err != nil {
			return err
		}
		if len(raw) != w*height*8 {
			return errors.New("bad coverage readback")
		}
		img := image.NewRGBA(image.Rect(0, 0, w, height))
		maximum, covered, total := 0, 0, 0
		for i := range w * height {
			n := decodeCount(binary.LittleEndian.Uint16(raw[8*i:]))
			if n > 0 {
				covered++
			}
			total += n
			maximum = max(maximum, n)
			shade := coverageColors[min(n, len(coverageColors)-1)]
			copy(img.Pix[4*i:], shade[:])
		}
		out["coveredPixels"], out["maxCoverage"], out["fragmentCoverage"] = covered, maximum, total
		buf.Reset()
		return png.Encode(buf, img)
	}
	points := r.Points
	if len(points) == 0 {
		return errors.New("missing diagnostic points")
	}
	if len(points) > 1024 {
		return errors.New("too many diagnostic points")
	}
	var area image.Rectangle
	for _, p := range points {
		if !p.In(image.Rect(0, 0, r.Frame.Width, r.Frame.Height)) {
			return errors.New("point outside the preview")
		}
		area = area.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
	}
	columns := make([][probeAttachments]matrix.Vec4, len(points))
	for i := range probeAttachments {
		raw, err := gpu.TextureReadRegion(pass.Texture(i), matrix.Vec4i{int32(area.Min.X), int32(area.Min.Y), int32(area.Dx()), int32(area.Dy())})
		if err != nil {
			return err
		}
		if len(raw) != 16*area.Dx()*area.Dy() {
			return errors.New("bad float attachment size")
		}
		for k, p := range points {
			offset := 16 * ((p.Y-area.Min.Y)*area.Dx() + p.X - area.Min.X)
			for j := range columns[k][i] {
				f := math.Float32frombits(binary.LittleEndian.Uint32(raw[offset+4*j:]))
				if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
					return fmt.Errorf("non-finite material value in attachment %d", i)
				}
				columns[k][i][j] = matrix.Float(f)
			}
		}
	}
	results := make([]ms.ProbeResult, len(points))
	for i := range columns {
		results[i] = decodeProbe(columns[i], r.Frame.Eye)
	}
	out["probes"] = results
	return nil
}

var coverageColors = [...][4]byte{{13, 16, 23, 255}, {39, 156, 186, 255}, {139, 211, 129, 255}, {252, 204, 91, 255}, {243, 115, 61, 255}, {213, 54, 78, 255}}

// The source is a non-negative, integral FP16 sum, exact up to 2048.
func decodeCount(v uint16) int {
	if v < 0x3c00 {
		return 0
	}
	return int(1024+(v&1023)) << ((v >> 10) - 15) >> 10
}

func decodeProbe(c [probeAttachments]matrix.Vec4, eye matrix.Vec3) ms.ProbeResult {
	v3 := func(v matrix.Vec4) matrix.Vec3 { return matrix.Vec3{v[0], v[1], v[2]} }
	if c[6][3] == 0 {
		return ms.ProbeResult{}
	}
	p := ms.ProbeResult{Hit: true, HDR: c[0], Position: v3(c[1]), UV: matrix.Vec2{c[1][3], c[2][3]}, Normal: v3(c[2]), Roughness: c[3][0], Metallic: c[3][1], Occlusion: c[3][2], Transmission: c[3][3], Tangent: v3(c[4]), Handedness: c[4][3], Value: c[5][:], Light: v3(c[6])}
	p.View = eye.Subtract(p.Position).Normal()
	p.Rim = 1 - matrix.Clamp(p.Normal.Dot(p.View), 0, 1)
	p.Diffuse = matrix.Clamp(p.Normal.Dot(p.Light), 0, 1)
	reflected := p.Normal.Scale(2 * p.Normal.Dot(p.Light)).Subtract(p.Light)
	p.Highlight = matrix.Clamp(p.View.Dot(reflected), 0, 1)
	return p
}
