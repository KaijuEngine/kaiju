//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"unsafe"
)

// ExecuteIndirect can change the vertex and index views for each resident
// page. Keep slot one (the complete captured instance stream) bound across
// the cut. Commands preserve the same instance and cluster order as direct draws.
type geometryCommand struct {
	vertexAddress                           uint64
	vertexBytes, stride                     uint32
	indexAddress                            uint64
	indexBytes, format                      uint32
	count, instances, first, base, instance uint32
}

// GeometryDraw holds only CPU argument bytes. Its owner pins the referenced
// pages through submission and invalidates the commands on any eviction.
type GeometryDraw struct {
	commands    []geometryCommand
	first, last *Mesh
	maxInstance uint32
	previous    int
}

func (g *GeometryDraw) Reset() {
	*g = GeometryDraw{commands: g.commands[:0]}
}
func (g *GeometryDraw) Len() int { return len(g.commands) }

// A single range covering the entire instance stream uses DrawIndexedInstanced.
func (g *GeometryDraw) Indirect(instanceCount int) bool {
	return g.Len() > 1 || g.Len() == 1 && (g.commands[0].instance != 0 || int(g.commands[0].instances) != instanceCount)
}

func (g *GeometryDraw) Add(mesh *Mesh, first, count, instance uint32) error {
	if mesh == nil || mesh.buffer == 0 || count == 0 || first > mesh.indexCount || count > mesh.indexCount-first {
		return errors.New("invalid D3D12 geometry page range")
	}
	var cmd geometryCommand
	if mesh == g.last {
		last := &g.commands[len(g.commands)-1]
		if last.instance == instance && last.first+last.count == first {
			last.count += count
			return nil
		}
		cmd = *last
	} else {
		cmd.vertexAddress = uint64(mesh.address)
		cmd.stride = uint32(unsafe.Sizeof(Vertex{}))
		cmd.vertexBytes = mesh.vertexCount * cmd.stride
		cmd.indexAddress = cmd.vertexAddress + uint64(cmd.vertexBytes)
		cmd.indexBytes, cmd.format = mesh.indexCount*4, formatR32Uint
		g.last = mesh
		if g.first == nil {
			g.first = mesh
		}
	}
	cmd.first, cmd.count, cmd.instance = first, count, instance
	cmd.instances = 1
	g.commands = append(g.commands, cmd)
	g.maxInstance = max(instance, g.maxInstance)
	return nil
}

// AddInstances appends one complete mesh to an ordered material batch.
func (g *GeometryDraw) AddInstances(mesh *Mesh, first, count uint32) error {
	if mesh == nil || count == 0 || count-1 > math.MaxUint32-first {
		return errors.New("invalid D3D12 mesh instances")
	}
	if err := g.Add(mesh, 0, mesh.indexCount, first); err != nil {
		return err
	}
	g.commands[len(g.commands)-1].instances = count
	g.maxInstance = max(g.maxInstance, first+count-1)
	return nil
}

// EndInstance combines adjacent identical opaque cuts into instanced draws.
// Include empty cuts so a culled placement breaks an otherwise identical run.
func (g *GeometryDraw) EndInstance(start int) {
	previous, current := g.commands[g.previous:start], g.commands[start:]
	if len(previous) != len(current) || len(current) == 0 {
		g.previous = start
		return
	}
	for i, c := range previous {
		c.instance += c.instances
		c.instances = 1
		if c != current[i] {
			g.previous = start
			return
		}
	}
	for i := range previous {
		previous[i].instances++
	}
	g.commands = g.commands[:start]
}

// DrawGeometry uploads the commands to a fenced frame page. One graphics
// setup and instance upload serve the entire material, regardless of page count.
func (d *Device) DrawGeometry(p *Program, g *GeometryDraw, instances []byte, stride uint32, b Bindings) error {
	if g.Len() == 0 {
		return nil
	}
	if stride == 0 || len(instances)/int(stride) <= int(g.maxInstance) || g.Len() > math.MaxUint32 || b.InstanceCount != 0 {
		return errors.New("invalid D3D12 geometry instances")
	}
	if !g.Indirect(len(instances) / int(stride)) {
		b.FirstIndex, b.IndexCount = g.commands[0].first, g.commands[0].count
	} else {
		b.FirstIndex, b.IndexCount = 0, 0
		b.geometry = g
	}
	return d.DrawProgram(p, g.first, instances, stride, b)
}

func (d *Device) executeIndirectGeometry(g *GeometryDraw) error {
	const stride = unsafe.Sizeof(geometryCommand{})
	sig := &d.graphics.geometrySignature
	if *sig == 0 {
		// VERTEX_BUFFER_VIEW (slot 0), INDEX_BUFFER_VIEW, DRAW_INDEXED.
		args := [3][4]uint32{{3, 0}, {4}, {1}}
		desc := struct {
			stride, count uint32
			args          *[3][4]uint32
			mask          uint32
		}{stride: uint32(stride), count: uint32(len(args)), args: &args}
		hr := call(d.device, 41, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(iidCommandSignature)), uintptr(unsafe.Pointer(sig)))
		if err := check(hr, "CreateCommandSignature (geometry)"); err != nil {
			return err
		}
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&g.commands[0])), g.Len()*int(stride))
	page, off, err := d.stageRange(raw)
	if err != nil {
		return err
	}
	scalarCall(d.list, 59, *sig, uintptr(g.Len()), page.resource, uintptr(off), 0, 0)
	return nil
}
