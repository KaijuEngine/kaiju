package editor_stage_manager

import (
	"context"
	"errors"
	"slices"
	"time"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

// StageImport decodes in the background and queues bounded GPU work on the
// editor thread. Preparation does not publish any Stage edits.
type StageImport struct {
	reader    kaiju_mesh.MeshReader
	loaded    map[string]stageMesh
	failed    map[string]error
	pending   []string
	textures  []string
	decoded   chan decodedMesh
	ready     map[string]stageMesh
	additions []*stages.EntityDescription
	entities  map[string]*StageEntity
	draws     []func()
}

const drawsPerFrame = 16

type stageMesh struct {
	mesh *rendering.Mesh
	snap []matrix.Vec3
}

// A stage often interleaves parts of several large models. Keep entity and
// draw order intact, but decode each file once with the single-model reader.
func stageMeshGroups(entities []stages.EntityDescription) [][]string {
	var groups [][]string
	index := make(map[string]int)
	seen := make(map[string]bool)
	var visit func([]stages.EntityDescription)
	visit = func(list []stages.EntityDescription) {
		for i := range list {
			e := &list[i]
			if key := e.Mesh; key != "" && !seen[key] {
				seen[key] = true
				asset := kaiju_mesh.ParseMeshRef(key).Asset
				n, ok := index[asset]
				if !ok {
					n = len(groups)
					index[asset] = n
					groups = append(groups, nil)
				}
				groups[n] = append(groups[n], key)
			}
			visit(e.Children)
		}
	}
	visit(entities)
	return groups
}

func (task *StageImport) loadStageMeshes(host *engine.Host, entities []stages.EntityDescription) {
	task.loaded = make(map[string]stageMesh)
	task.failed = make(map[string]error)
	for _, group := range stageMeshGroups(entities) {
		var reader kaiju_mesh.MeshReader
		for _, key := range group {
			data := decodeStageMesh(key, host, &reader)
			if data.err != nil {
				// Preserve the normal per-entity missing mesh policy.
				task.failed[key] = data.err
				continue
			}
			task.loaded[key] = data.upload(host)
		}
	}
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
			if collect && old[e.Id] == nil {
				task.additions = append(task.additions, e)
			}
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
	if drawCount < drawsPerFrame && len(task.additions) < entitiesPerFrame {
		return &StageImport{}
	}
	task.ready = make(map[string]stageMesh)
	task.entities = make(map[string]*StageEntity, len(task.additions))
	return &task
}

const entitiesPerFrame = 32

// PrepareEntities constructs new entities in cancellable batches. All live
// registrations, parent changes and edits to existing entities stay in the
// final history transaction, after the caller's conflict check.
func (task *StageImport) PrepareEntities(ctx context.Context, m *StageManager, p *project.Project) (bool, error) {
	deadline := time.Now().Add(4 * time.Millisecond)
	for n := 0; len(task.additions) > 0; n++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if n >= entitiesPerFrame || (n > 0 && time.Now().After(deadline)) {
			return false, nil
		}
		desc := task.additions[0]
		task.additions = task.additions[1:]
		e := m.newStageEntity(desc.Id, desc.Name, matrix.Vec3Zero())
		task.entities[desc.Id] = e
		e.StageData.Description = *desc
		e.StageData.Description.Children = nil
		e.loadDataBindings(p, desc.DataBinding)
		if desc.Mesh != "" {
			if err := m.spawnLoadedEntity(e, m.host, task); err != nil {
				return false, err
			}
			if err := stages.ApplyShaderData(e.StageData.ShaderData, desc.ShaderData); err != nil {
				return false, err
			}
		}
	}
	return true, ctx.Err()
}

type decodedMesh struct {
	key  string
	mesh kaiju_mesh.KaijuMesh
	snap []matrix.Vec3
	err  error
}

const uploadsPerFrame = 12

// Keep one reader for adjacent parts and a bounded buffer for backpressure.
// Never hold a render cache lock while reading, decoding or deduplicating.
func decodeStageAssets(ctx context.Context, host *engine.Host, images, meshes []string, out chan<- decodedMesh) {
	defer close(out)
	send := func(result decodedMesh) bool {
		select {
		case out <- result:
			return result.err == nil
		case <-ctx.Done():
			return false
		}
	}
	for _, key := range images {
		if ctx.Err() != nil {
			return
		}
		// TextureCache coalesces concurrent loads with the content shelf.
		if _, err := host.TextureCache().Texture(key, textures.TextureFilterLinear); err != nil {
			send(decodedMesh{err: err})
			return
		}
	}
	var reader kaiju_mesh.MeshReader
	for _, key := range meshes {
		if ctx.Err() != nil {
			return
		}
		if !send(decodeStageMesh(key, host, &reader)) {
			return
		}
	}
}

// Prepare polls without waiting for I/O. The caller must cancel ctx if it
// stops polling, including on a project switch or a conflicting edit.
func (task *StageImport) Prepare(ctx context.Context, host *engine.Host) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if task.ready == nil {
		return true, nil
	}
	if task.decoded == nil {
		task.decoded = make(chan decodedMesh, uploadsPerFrame)
		go decodeStageAssets(ctx, host, task.textures, task.pending, task.decoded)
	}
	deadline := time.Now().Add(6 * time.Millisecond)
	for n := 0; n < uploadsPerFrame; n++ {
		select {
		case result, ok := <-task.decoded:
			if !ok {
				return true, ctx.Err()
			}
			if result.err != nil {
				return false, result.err
			}
			task.ready[result.key] = result.upload(host)
		default:
			return false, ctx.Err()
		}
		if time.Now().After(deadline) {
			break
		}
	}
	return false, ctx.Err()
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
	if task.loaded != nil {
		// Immutable snap positions are shared only within this load.
		return task.loaded[key], task.failed[key]
	}
	if data, ok := task.ready[key]; ok {
		if mesh, _ := host.MeshCache().FindMesh(key); mesh != data.mesh {
			return stageMesh{}, errors.New("mesh changed during Stage import")
		}
		return data, nil
	}
	result := decodeStageMesh(key, host, &task.reader)
	if result.err != nil {
		return stageMesh{}, result.err
	}
	return result.upload(host), nil
}

func decodeStageMesh(key string, host *engine.Host, reader *kaiju_mesh.MeshReader) decodedMesh {
	var km kaiju_mesh.KaijuMesh
	var builtin bool
	if kaiju_mesh.ParseMeshRef(key).Key == "" {
		km.Verts, km.Indexes, builtin = rendering.BuiltInMeshData(key)
	}
	if !builtin {
		var err error
		km, err = reader.Read(key, host)
		if err != nil {
			return decodedMesh{err: err}
		}
	}
	return decodedMesh{key: key, mesh: km, snap: snapVerticesFromMesh(km.Verts)}
}

func (data decodedMesh) upload(host *engine.Host) stageMesh {
	km := &data.mesh
	mesh := host.MeshCache().MeshWithGeometry(data.key, km.Verts, km.Indexes, km.VirtualizedGeometry)
	return stageMesh{mesh, data.snap}
}
