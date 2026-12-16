package editor_stage_manager

import (
	"context"
	"errors"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

// StageImport prepares the mesh cache on the editor thread before opening
// the history transaction. No Stage entities or drawings exist between steps.
type StageImport struct {
	reader   kaiju_mesh.MeshReader
	pending  []string
	textures []string
	ready    map[string]stageMesh
	draws    []func()
}

const drawsPerFrame = 16

type stageMesh struct {
	mesh *rendering.Mesh
	snap []matrix.Vec3
}

func NewStageImport(before, after stages.Stage) *StageImport {
	var task StageImport
	seenMesh, seenTexture := map[string]bool{}, map[string]bool{}
	drawCount := 0
	old := make(map[string]*stages.EntityDescription)
	var visit func([]stages.EntityDescription, bool)
	visit = func(list []stages.EntityDescription, collect bool) {
		for i := range list {
			e := &list[i]
			if !collect {
				old[e.Id] = e
			} else if prev := old[e.Id]; e.Mesh != "" && (prev == nil || prev.Mesh != e.Mesh ||
				prev.Material != e.Material || !slices.Equal(prev.Textures, e.Textures)) {
				drawCount++
				if !seenMesh[e.Mesh] {
					seenMesh[e.Mesh] = true
					task.pending = append(task.pending, e.Mesh)
				}
				for _, tex := range e.Textures {
					if !seenTexture[tex] {
						seenTexture[tex] = true
						task.textures = append(task.textures, tex)
					}
				}
			}
			visit(e.Children, collect)
		}
	}
	visit(before.Entities, false)
	visit(after.Entities, true)
	if drawCount < drawsPerFrame {
		return &StageImport{}
	}
	task.ready = make(map[string]stageMesh)
	return &task
}

// Prepare advances one frame's worth of work. Bound both CPU time and
// uploads, since even small meshes can take time on the render thread.
func (task *StageImport) Prepare(ctx context.Context, host *engine.Host) (bool, error) {
	deadline := time.Now().Add(6 * time.Millisecond)
	for n := 0; len(task.pending) > 0 || len(task.textures) > 0; n++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if n >= 12 || (n > 0 && time.Now().After(deadline)) {
			return false, nil
		}
		if len(task.textures) > 0 {
			if _, err := host.TextureCache().Texture(task.textures[0], textures.TextureFilterLinear); err != nil {
				return false, err
			}
			task.textures = task.textures[1:]
			return false, ctx.Err()
		}
		key := task.pending[0]
		task.pending = task.pending[1:]
		mesh, err := task.load(key, host)
		if err != nil {
			return false, err
		}
		task.ready[key] = mesh
	}
	return true, ctx.Err()
}

// Registering a new drawing also allocates per-frame GPU buffers. Spread
// that work across frames for a bulk edit. The Stage itself commits once.
func (task *StageImport) queueDraw(host *engine.Host, draw func()) {
	if task.ready == nil {
		host.RunOnMainThread(draw)
		return
	}
	task.draws = append(task.draws, draw)
}

// SubmitDraws starts GPU registration only after the transaction commits.
// Discard rolled back imports without scheduling any callbacks. The channel
// is nil if no deferred draws need to be awaited before capture.
func (task *StageImport) SubmitDraws(host *engine.Host) <-chan struct{} {
	if len(task.draws) == 0 {
		return nil
	}
	draws := task.draws
	task.draws = nil
	finished := make(chan struct{})
	var submit func()
	submit = func() {
		n := min(drawsPerFrame, len(draws))
		for _, add := range draws[:n] {
			add()
		}
		clear(draws[:n])
		draws = draws[n:]
		if len(draws) > 0 {
			host.RunNextFrame(submit)
		} else {
			close(finished)
		}
	}
	host.RunNextFrame(submit)
	return finished
}

func (task *StageImport) load(key string, host *engine.Host) (stageMesh, error) {
	if data, ok := task.ready[key]; ok {
		if mesh, _ := host.MeshCache().FindMesh(key); mesh != data.mesh {
			return stageMesh{}, errors.New("mesh changed during Stage import")
		}
		return data, nil
	}
	var km kaiju_mesh.KaijuMesh
	var builtin bool
	if kaiju_mesh.ParseMeshRef(key).Key == "" {
		km.Verts, km.Indexes, builtin = rendering.BuiltInMeshData(key)
	}
	if !builtin {
		var err error
		km, err = task.reader.Read(key, host)
		if err != nil {
			return stageMesh{}, err
		}
	}
	return stageMesh{host.MeshCache().MeshWithGeometry(key, km.Verts, km.Indexes, km.VirtualizedGeometry), snapVerticesFromMesh(km.Verts)}, nil
}
