// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

//go:generate glslc --target-env=vulkan1.1 -O gpu.comp -o gpu_compute.spv
//go:generate glslc --target-env=vulkan1.2 -DHARDWARE -O gpu.comp -o gpu_hardware.spv

//go:embed gpu_compute.spv
var traversalSPV []byte

//go:embed gpu_hardware.spv
var querySPV []byte

const gpuRayBatch = 65536

var runDXR func([]float32, offscreen.BatchReplay) error

type gpuPrimitive struct{ instance, triangle uint32 }

type gpuTracer struct {
	backend, adapter string
	primitives       []gpuPrimitive
	mu               sync.Mutex
	work             []uint32
	dispatch         func(uint32) error
	stop, done       chan struct{}
}

func (g *gpuTracer) Backend() string { return g.backend }
func (g *gpuTracer) Adapter() string { return g.adapter }

// NewGPU uploads a single immutable world-space scene. Both backends return
// original instance and primitive IDs to the shared transport sampler. No
// GPU work or driver initialization is needed when using the CPU backend.
func NewGPU(ctx context.Context, scene *Scene, backend string) (Tracer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if backend != "compute" && backend != "hardware" {
		return nil, fmt.Errorf("GI: unknown GPU backend %q", backend)
	}
	if scene == nil || len(scene.Instances) == 0 {
		return nil, errors.New("GI: GPU tracing needs scene geometry")
	}
	var vertices []matrix.Vec3
	g := &gpuTracer{backend: backend, stop: make(chan struct{}), done: make(chan struct{})}
	for i := range scene.Instances {
		inst := &scene.Instances[i]
		count := len(inst.Indices)
		if count == 0 {
			count = len(inst.Vertices)
		}
		if count == 0 || count%3 != 0 {
			return nil, fmt.Errorf("GI entity %q: incomplete triangle list", inst.ID)
		}
		for j := 0; j < count; j++ {
			if j%3072 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			k := uint32(j)
			if len(inst.Indices) > 0 {
				k = inst.Indices[j]
			}
			if uint64(k) >= uint64(len(inst.Vertices)) {
				return nil, fmt.Errorf("GI entity %q: invalid vertex index", inst.ID)
			}
			v := inst.Model.TransformPoint(inst.Vertices[k].Position)
			if v.IsNaN() || v.IsInf(0) {
				return nil, fmt.Errorf("GI entity %q: nonfinite position", inst.ID)
			}
			vertices = append(vertices, v)
			if j%3 == 0 {
				g.primitives = append(g.primitives, gpuPrimitive{uint32(i), uint32(j / 3)})
			}
		}
	}
	shader := traversalSPV
	var tree []uint32
	var positions []float32
	if backend == "hardware" {
		shader = querySPV
		positions = make([]float32, 0, 3*len(vertices))
		for _, v := range vertices {
			positions = append(positions, float32(v[0]), float32(v[1]), float32(v[2]))
		}
	} else {
		var err error
		tree, err = packTree(ctx, vertices)
		if err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Offscreen scopes all native resource lifetimes to its callback.
	// The worker holds this scope open until Close, even if callers use
	// different goroutines for each batch. mu serializes queue access.
	ready := make(chan error)
	go func() {
		defer close(g.done)
		started := false
		run := func(name string, work []uint32, dispatch func(uint32) error) error {
			g.adapter, g.work, g.dispatch = name, work, dispatch
			started = true
			ready <- nil
			<-g.stop
			return nil
		}
		var err error
		if backend == "hardware" && rendering.ConfiguredBackend() == rendering.BackendD3D12 {
			if runDXR == nil {
				err = errors.New("DXR is unavailable on this platform")
			} else {
				err = runDXR(positions, run)
			}
		} else {
			err = offscreen.RunBatches(shader, gpuRayBatch/64, 1+gpuRayBatch*8, tree, positions, run)
		}
		if !started {
			ready <- err
		}
	}()
	if err := <-ready; err != nil {
		return nil, fmt.Errorf("GI %s: %w", backend, err)
	}
	if err := ctx.Err(); err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

// packTree linearizes the CPU hierarchy with escape offsets. This avoids
// a depth-dependent private stack on integrated GPUs. Triangles follow
// their leaf so the shader needs no index or material descriptor.
func packTree(ctx context.Context, vertices []matrix.Vec3) ([]uint32, error) {
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{})
	if err != nil {
		return nil, err
	}
	size := 1 + 8*tree.NodeCount() + 10*tree.ReferenceCount()
	if uint64(size) > uint64(^uint32(0))/4 {
		return nil, errors.New("GI: compute hierarchy exceeds storage limit")
	}
	data := make([]uint32, 1, size)
	xyz := func(v matrix.Vec3) {
		data = append(data, math.Float32bits(float32(v[0])), math.Float32bits(float32(v[1])), math.Float32bits(float32(v[2])))
	}
	var visit func(uint32)
	visit = func(index uint32) {
		if ctx.Err() != nil {
			return
		}
		n := tree.NodeAt(index)
		pos := len(data)
		xyz(n.Min)
		data = append(data, 0)
		xyz(n.Max)
		data = append(data, n.Count)
		if n.Count == 0 {
			visit(n.LeftFirst)
			visit(n.LeftFirst + 1)
		} else {
			for i := range n.Count {
				tri := tree.PrimitiveAt(n.LeftFirst + i)
				xyz(vertices[tri*3])
				xyz(vertices[tri*3+1])
				xyz(vertices[tri*3+2])
				data = append(data, tri)
			}
		}
		data[pos+3] = uint32(len(data))
	}
	visit(0)
	data[0] = uint32(len(data))
	return data, ctx.Err()
}

func (g *gpuTracer) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stop != nil {
		g.work, g.dispatch = nil, nil
		close(g.stop)
		g.stop = nil
		<-g.done
	}
}

func (g *gpuTracer) Trace(ctx context.Context, rays []Ray, hits []Hit) error {
	if len(rays) != len(hits) {
		return errors.New("GI: ray and hit counts differ")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.dispatch == nil {
		return errors.New("GI: GPU tracer closed")
	}
	for len(rays) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(len(rays), gpuRayBatch)
		g.work[0] = uint32(n)
		for i, ray := range rays[:n] {
			offset := 1 + i*8
			for j := range 3 {
				g.work[offset+j] = math.Float32bits(float32(ray.Origin[j]))
				g.work[offset+4+j] = math.Float32bits(float32(ray.Direction[j]))
			}
			g.work[offset+3] = math.Float32bits(float32(ray.Limit))
		}
		if err := g.dispatch(uint32(n+63) / 64); err != nil {
			return err
		}
		for i := range n {
			offset := 1 + i*8
			index := g.work[offset]
			if index == tinybvh.NoPrimitive {
				hits[i] = Hit{Prim: tinybvh.NoPrimitive}
				continue
			}
			if uint64(index) >= uint64(len(g.primitives)) {
				return errors.New("GI: invalid GPU hit index")
			}
			p := g.primitives[index]
			hits[i] = Hit{Instance: p.instance, Prim: p.triangle,
				T: matrix.Float(math.Float32frombits(g.work[offset+1])),
				U: matrix.Float(math.Float32frombits(g.work[offset+2])),
				V: matrix.Float(math.Float32frombits(g.work[offset+3]))}
		}
		rays, hits = rays[n:], hits[n:]
	}
	return ctx.Err()
}
