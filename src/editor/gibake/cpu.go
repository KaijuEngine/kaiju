// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	"errors"
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type Ray = tinybvh.Ray
type Hit = tinybvh.Hit

// Tracer returns the nearest geometric hit per ray, or NoPrimitive on a miss.
// Instance indexes the immutable snapshot, Prim the local triangle. Shared
// transport handles cutout retries so GPU and CPU paths use identical masks.
type Tracer interface {
	Trace(context.Context, []Ray, []Hit) error
	Close()
	Adapter() string
	Backend() string
}

type cpuTracer struct{ tree *tinybvh.BVH }

// NewCPU needs no renderer, graphics driver or shader compiler. Solve can
// trace independent receiver batches concurrently against this immutable tree.
func NewCPU(ctx context.Context, scene *Scene) (Tracer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if scene == nil {
		return nil, errors.New("GI: missing scene")
	}
	if len(scene.Instances) == 0 {
		return &cpuTracer{tree: new(tinybvh.BVH)}, nil
	}
	trees := make(map[string]*tinybvh.BVH)
	placements := make([]tinybvh.Instance, len(scene.Instances))
	for i := range scene.Instances {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		obj := &scene.Instances[i]
		tree := trees[obj.Mesh]
		if tree == nil {
			vertices := make([]matrix.Vec3, len(obj.Vertices))
			for j := range vertices {
				vertices[j] = obj.Vertices[j].Position
			}
			var err error
			tree, err = tinybvh.New(vertices, obj.Indices, tinybvh.Options{})
			if err != nil {
				return nil, fmt.Errorf("GI entity %q mesh %q: %w", obj.ID, obj.Mesh, err)
			}
			if obj.Mesh != "" {
				trees[obj.Mesh] = tree
			}
		}
		placements[i] = tinybvh.Instance{BLAS: tree, Transform: obj.Model}
	}
	tree, err := tinybvh.NewTLAS(placements, tinybvh.Options{})
	if err != nil {
		return nil, fmt.Errorf("GI scene: %w", err)
	}
	return &cpuTracer{tree: tree}, ctx.Err()
}

func (t *cpuTracer) Adapter() string { return "CPU" }
func (t *cpuTracer) Backend() string { return "cpu" }
func (t *cpuTracer) Close()          {}

func (t *cpuTracer) Trace(ctx context.Context, rays []Ray, hits []Hit) error {
	if len(hits) != len(rays) {
		return errors.New("GI: ray and hit counts differ")
	}
	for i := range rays {
		if i%256 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		h, ok := t.tree.Intersect(rays[i])
		if !ok {
			h.Prim = tinybvh.NoPrimitive
		}
		hits[i] = h
	}
	return ctx.Err()
}
