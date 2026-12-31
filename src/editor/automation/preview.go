package automation

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	skinData "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/framework"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"math"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	cam "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/offscreen"
)

//go:generate glslc -O preview.comp -o preview.spv
//go:embed preview.spv
var previewShader []byte

type previewOptions struct {
	Width, Height             int
	Target, Camera, Variation string
	Eye, LookAt               *matrix.Vec3
	Time                      *float64
}
type surface struct {
	material  previewMaterial
	texOffset uint32
	source    []rendering.Vertex
	vertices  []matrix.Vec3
	indices   []uint32
	topology  string
	id, name  string
	color     matrix.Vec3
}
type meshData = kaiju_mesh.KaijuMesh

// Use the same initial shape for CPU diagnostics and automatic camera
// framing as the production draw, including per-instance overrides.
func previewVertices(mesh meshData, e *stages.EntityDescription) ([]rendering.Vertex, error) {
	if len(mesh.MorphTargets) == 0 {
		return mesh.Verts, nil
	}
	for _, b := range e.DataBinding {
		if b.RegistraionKey != skinData.BindingKey() {
			continue
		}
		var cfg skinData.SkinAnimationEntityData
		raw, err := json.Marshal(b.Fields)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
		if cfg.AnimName != "" {
			for i, name := range kaiju_mesh.ClipNames(mesh.Animations) {
				if strings.EqualFold(name, cfg.AnimName) {
					a := framework.NewSkinAnimation(mesh.Animations[i])
					if w := a.SampleWeights(nil); len(w) > 0 {
						return mesh.MorphedVertices(w)
					}
					break
				}
			}
		}
		return mesh.MorphedVertices(framework.RestMorphWeights(mesh.MorphTargets, cfg.MorphWeights))
	}
	return mesh.MorphedVertices(nil)
}

type previewScene struct {
	materials         map[string]previewMaterial
	atlas             []uint32
	meshes            map[string]meshData
	vertices, indices int
	surfaces          []surface
	lo, hi            matrix.Vec3
	eye, at, up       matrix.Vec3
	cameraFound       bool
	fov               matrix.Float
}

func (s *previewScene) collect(ctx context.Context, d *Document, entities []stages.EntityDescription, parent matrix.Mat4, camera string) error {
	for _, e := range entities {
		if err := ctx.Err(); err != nil {
			return err
		}
		model := matrix.Mat4Identity()
		model.Scale(e.Scale)
		model.Rotate(e.Rotation)
		model.MultiplyAssign(parent)
		// Stage positions are offsets along world axes, as in Transform.SetPosition.
		model.SetTranslation(parent.ExtractPosition().Add(e.Position))
		if camera != "" && (e.Name == camera || e.Id == camera) {
			if s.cameraFound {
				return errors.New("multiple cameras match, provide an ID")
			}
			s.eye = model.TransformPoint(matrix.Vec3Zero())
			s.at = model.TransformPoint(matrix.Vec3Forward())
			s.up = model.TransformPoint(matrix.Vec3Up()).Subtract(s.eye).Normal()

			for _, b := range e.DataBinding {
				if b.RegistraionKey != pod.QualifiedNameForLayout(cam.CameraEntityData{}) {
					continue
				}
				s.cameraFound = true
				if v, ok := b.Fields["FOV"]; ok {
					raw, _ := json.Marshal(v)
					_ = json.Unmarshal(raw, &s.fov)
				}
			}
		}
		if e.Mesh != "" && s.meshes != nil {
			data, ok := s.meshes[e.Mesh]
			if !ok {
				var err error
				data, err = d.PreviewGeometry(e.Mesh)
				if err != nil {
					return fmt.Errorf("%s: %w", e.Name, err)
				}
				s.meshes[e.Mesh] = data
			}
			verts, err := previewVertices(data, &e)
			if err != nil {
				return fmt.Errorf("%s: %w", e.Name, err)
			}
			ids := data.Indexes
			s.vertices += len(verts)
			s.indices += len(ids)
			if s.vertices > 2000000 || s.indices > 3000000 {
				return errors.New("preview mesh budget exceeded")
			}
			obj := surface{vertices: make([]matrix.Vec3, len(verts)), indices: ids, topology: data.Topology, id: e.Id, name: e.Name, color: matrix.Vec3{.86, .87, .89}}
			if s.materials != nil {
				material, err := s.material(d, &e)
				if err != nil {
					return fmt.Errorf("material for %s: %w", e.Name, err)
				}
				obj.material = material
				obj.source = verts
				obj.color = matrix.Vec3One()
			}
			for _, f := range e.ShaderData {
				if f.Name == "Color" || f.Name == "VertColors" {
					var rgba matrix.Color
					raw, _ := json.Marshal(f.Value)
					if json.Unmarshal(raw, &rgba) == nil {
						obj.color = matrix.NewVec3(rgba[0], rgba[1], rgba[2])
					}
				}
			}
			for j, v := range verts {
				p := model.TransformPoint(v.Position)
				if j == 0 && len(s.surfaces) == 0 {
					s.lo, s.hi = p, p
				}
				s.lo = matrix.Vec3Min(s.lo, p)
				s.hi = matrix.Vec3Max(s.hi, p)
				obj.vertices[j] = p
			}
			s.surfaces = append(s.surfaces, obj)
		}
		if err := s.collect(ctx, d, e.Children, model, camera); err != nil {
			return err
		}
	}
	return nil
}

// The diagnostic tile shader only consumes triangles. Split a one-pixel
// screen-space point or line into two, retaining each endpoint's depth and UV.
func previewStroke(a, b matrix.Vec3, ai, bi uint32, second bool) (matrix.Vec3, matrix.Vec3, matrix.Vec3, [3]uint32) {
	offset := matrix.Vec3{a[1] - b[1], b[0] - a[0], 0}
	if offset.LengthSquared() == 0 {
		a[0], a[1] = matrix.Floor(a[0]), matrix.Floor(a[1])+.5
		b = a
		b[0]++
		offset = matrix.Vec3{0, 1, 0}
	}
	offset = offset.Normal().Scale(.5)
	if second {
		return a.Add(offset), b.Subtract(offset), b.Add(offset), [3]uint32{ai, bi, bi}
	}
	return a.Add(offset), a.Subtract(offset), b.Subtract(offset), [3]uint32{ai, ai, bi}
}

func bits(f matrix.Float) uint32 { return math.Float32bits(float32(f)) }

// Project geometry once and bin it into 16px tiles. The GPU evaluates
// barycentric coverage and resolves visibility independently per pixel.
func (s *previewScene) frameCamera(o previewOptions) error {
	width, height := o.Width, o.Height
	if o.Camera != "" && !s.cameraFound {
		return errors.New("camera not found")
	}
	if !s.cameraFound {
		s.at = s.lo.Add(s.hi).Scale(.5)
		s.eye = s.at.Add(matrix.Vec3{1, .7, 1.5}.Normal().Scale(max(1, s.hi.Distance(s.lo)) * 1.25 * max(1, matrix.Float(height)/matrix.Float(width))))
	}
	if o.Eye != nil {
		s.eye = *o.Eye
	}
	if o.LookAt != nil {
		s.at = *o.LookAt
	}
	if s.fov < 1 || s.fov >= 179 || s.eye.Subtract(s.at).Cross(s.up).Length() < .00001 {
		return errors.New("invalid camera orientation or field of view")
	}
	return nil
}
func (s *previewScene) render(ctx context.Context, o previewOptions, mode uint32) (mcp.Result, error) {
	width, height := o.Width, o.Height
	nx, ny := (width+15)/16, (height+15)/16
	if err := s.frameCamera(o); err != nil {
		return mcp.Result{}, err
	}
	view := matrix.Mat4LookAt(s.eye, s.at, s.up)
	focal := matrix.Float(height) * .5 / matrix.Tan(matrix.Deg2Rad(s.fov)*.5)
	words := make([]uint32, 5+nx*ny)
	atlasOffset := uint32(len(words))
	words = append(words, s.atlas...)
	words[0], words[1], words[2], words[3] = uint32(width), uint32(height), mode, bits(1/s.eye.Distance(s.at))
	tiles := make([][]uint32, nx*ny)
	var entries int
	for i, obj := range s.surfaces {
		projected := make([]matrix.Vec3, len(obj.vertices))
		for idx, v := range obj.vertices {
			p := view.TransformPoint(v)
			if p[2] >= -.001 {
				continue
			}
			z := -1 / p[2]
			projected[idx] = matrix.Vec3{matrix.Float(width)*.5 + focal*p[0]*z, matrix.Float(height)*.5 - focal*p[1]*z, z}
		}
		step := 3
		switch obj.topology {
		case "Points":
			step = 1
		case "Lines":
			step = 2
		}
		if len(obj.indices)%step != 0 {
			return mcp.Result{}, errors.New("invalid primitive index count")
		}
		triangles := len(obj.indices) / step
		if step < 3 {
			triangles *= 2
		}
		for j := range triangles {
			if j%1024 == 0 && ctx.Err() != nil {
				return mcp.Result{}, ctx.Err()
			}
			var ids [3]uint32
			if step == 3 {
				ids = [3]uint32(obj.indices[j*3 : j*3+3])
			} else {
				k := j / 2 * step
				ids = [3]uint32{obj.indices[k], obj.indices[k+step-1], obj.indices[k]}
			}
			ai, bi, ci := ids[0], ids[1], ids[2]
			if uint64(max(ai, bi, ci)) >= uint64(len(projected)) {
				return mcp.Result{}, errors.New("invalid mesh index")
			}
			a, b, c := projected[ai], projected[bi], projected[ci]
			if min(a[2], b[2], c[2]) == 0 {
				continue
			}
			if step < 3 {
				a, b, c, ids = previewStroke(a, b, ai, bi, j%2 != 0)
			}
			lo, hi := matrix.Vec3Min(a, b, c), matrix.Vec3Max(a, b, c)
			left, right := max(0, int(lo[0]/16)), min(nx-1, int(hi[0]/16))
			top, bottom := max(0, int(lo[1]/16)), min(ny-1, int(hi[1]/16))
			if left > right || top > bottom {
				continue
			}
			normal := s.eye.Subtract(obj.vertices[ai]).Normal()
			if step == 3 {
				normal = obj.vertices[bi].Subtract(obj.vertices[ai]).Cross(obj.vertices[ci].Subtract(obj.vertices[ai])).Normal()
			}
			if normal.Dot(s.eye.Subtract(obj.vertices[ai])) < 0 {
				normal = normal.Negative()
			}
			entries += (right - left + 1) * (bottom - top + 1)
			if entries > 4000000 || len(words) > 16000000 {
				return mcp.Result{}, errors.New("preview geometry exceeds GPU budget")
			}
			for y := top; y <= bottom; y++ {
				for x := left; x <= right; x++ {
					k := y*nx + x
					tiles[k] = append(tiles[k], uint32(len(words)))
				}
			}
			words = append(words, bits(a[0]), bits(a[1]), bits(a[2]), bits(b[0]), bits(b[1]), bits(b[2]), bits(c[0]), bits(c[1]), bits(c[2]), uint32(i+1), bits(normal[0]), bits(normal[1]), bits(normal[2]), bits(obj.color[0]), bits(obj.color[1]), bits(obj.color[2]))
			if s.materials != nil {
				var addr, lit uint32
				if obj.material.texture != "" {
					addr = atlasOffset + obj.texOffset
				}
				if obj.material.lit {
					lit = 1
				}
				words = append(words, addr, lit)
				if addr != 0 {
					for _, index := range ids {
						uv := obj.source[index].UV0
						words = append(words, bits(uv[0]), bits(uv[1]))
					}
				}
			}
		}
	}
	for i, tile := range tiles {
		words[4+i] = uint32(len(words))
		words = append(words, tile...)
	}
	dst := len(words)
	words[4+len(tiles)] = uint32(dst)
	words = append(words, make([]uint32, 2*width*height)...)
	if err := offscreen.Run(previewShader, words, uint32(nx), uint32(ny)); err != nil {
		return mcp.Result{}, err
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bounds := make([]image.Rectangle, len(s.surfaces)+1)
	for i := 0; i < width*height; i++ {
		binary.LittleEndian.PutUint32(img.Pix[i*4:], words[dst+i*2])
		if id := words[dst+i*2+1]; id > 0 && int(id) < len(bounds) {
			x, y := i%width, i/width
			bounds[id] = bounds[id].Union(image.Rect(x, y, x+1, y+1))
		}
	}
	objects := []Args{}
	for i, r := range bounds {
		if r.Empty() {
			continue
		}
		obj := s.surfaces[i-1]
		objects = append(objects, Args{"id": obj.id, "name": obj.name, "index": i, "bounds": []int{r.Min.X, r.Min.Y, r.Max.X, r.Max.Y}})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Data: Args{"width": width, "height": height, "target": o.Target, "eye": s.eye, "lookAt": s.at, "objects": objects, "renderer": "Vulkan geometry preview"}, PNG: buf.Bytes()}, nil
}

func (w *workspace) capture(ctx context.Context, args Args) (mcp.Result, error) {
	if args["target"] == "studio" {
		return w.captureStudio(ctx, args)
	}
	if args["target"] == "production" || args["target"] == "viewport" {
		d, err := w.a.Snapshot(ctx)
		if err != nil {
			return mcp.Result{}, err
		}
		if variation, ok := args["variation"].(string); ok && variation != "" {
			v, found := w.variants[variation]
			if !found {
				return mcp.Result{}, errors.New("unknown variation")
			}
			d = v.doc
		}
		return w.renderStage(ctx, d, args)
	}
	if args["target"] == "vfx" {
		return w.captureEffect(ctx, args)
	}
	o := previewOptions{Width: 960, Height: 540, Target: "geometry"}
	data, err := json.Marshal(args)
	if err != nil {
		return mcp.Result{}, err
	}
	if err = json.Unmarshal(data, &o); err != nil {
		return mcp.Result{}, err
	}
	if o.Width < 1 || o.Height < 1 || o.Width > 2048 || o.Height > 2048 {
		return mcp.Result{}, errors.New("capture dimensions must be 1 to 2048")
	}
	modes := map[string]uint32{"geometry": 0, "object_ids": 1, "depth": 2, "normals": 3, "wireframe": 4, "lighting": 5, "material": 6}
	mode, ok := modes[o.Target]
	if !ok {
		return mcp.Result{}, errors.New("choose viewport, production, geometry, material, object_ids, depth, normals, wireframe or lighting")
	}
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return mcp.Result{}, err
	}
	if o.Variation != "" {
		v, ok := w.variants[o.Variation]
		if !ok {
			return mcp.Result{}, errors.New("unknown variation")
		}
		d = v.doc
	}
	if o.Time != nil {
		d, err = d.AtTime(ctx, *o.Time)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	s := previewScene{meshes: map[string]meshData{}, up: matrix.Vec3Up(), fov: 55}
	if o.Target == "material" {
		s.materials = make(map[string]previewMaterial)
	}
	if err = s.collect(ctx, d, d.Stage.Entities, matrix.Mat4Identity(), o.Camera); err != nil {
		return mcp.Result{}, err
	}
	if s.materials != nil {
		s.atlas, err = s.textures(ctx, d)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	result, err := s.render(ctx, o, mode)
	if err == nil && o.Time != nil {
		result.Data.(Args)["time"] = *o.Time
	}
	return result, err
}

func (w *workspace) renderStage(ctx context.Context, d *Document, args Args) (mcp.Result, error) {
	if d.Files == nil {
		return mcp.Result{}, errors.New("scene capture requires a project")
	}
	var cfg lighting.Config
	if d.Lighting.Default.MemoryMiB > 0 {
		cfg = d.Lighting
	} else if w.previewLights != nil {
		cfg = w.previewLights.forPreview(d.Stage.Id)
	} else {
		var err error
		cfg, err = lighting.ReadProject(d.Files)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	return productionPreview(ctx, d, args, cfg, w.captureDisplay(args))
}
