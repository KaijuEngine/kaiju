package rendering

import (
	"fmt"
	"syscall/js"

	"kaijuengine.com/engine/assets"
)

func webCompute(s *Shader, db assets.Database) ([]byte, error) {
	if _, err := s.data.readStage(db, "Compute", s.data.Compute); err != nil {
		return nil, err
	}
	if s.data.WGSL == "" {
		return nil, fmt.Errorf("%s has no WebGPU compute companion, rebuild for web", s.data.Name)
	}
	return []byte(s.data.WGSL), nil
}

// Dispatch uses the same single writable storage binding as the desktop
// frame queue. Wait outside JS callbacks and finish the captured revision
// before the next dispatch consumes it.
func (b *webGPU) Dispatch(code, data []byte, groups [3]uint32) error {
	if len(data) == 0 || len(data)%4 != 0 || len(code) == 0 {
		return fmt.Errorf("invalid WebGPU compute dispatch")
	}
	d := b.device
	if len(data) > d.Get("limits").Get("maxStorageBufferBindingSize").Int() {
		return fmt.Errorf("compute storage exceeds WebGPU device limit")
	}
	for _, n := range groups {
		if n == 0 || n > uint32(d.Get("limits").Get("maxComputeWorkgroupsPerDimension").Int()) {
			return fmt.Errorf("invalid compute workgroup count %d", n)
		}
	}
	shader := d.Call("createShaderModule", webDict{"code": string(code)})
	pipe, err := webAwait(d.Call("createComputePipelineAsync", webDict{"layout": "auto", "compute": webDict{"module": shader, "entryPoint": "main"}}))
	if err != nil {
		return err
	}
	work := b.buffer(data, 128|4) // STORAGE | COPY_SRC
	defer work.Call("destroy")
	staging := d.Call("createBuffer", webDict{"size": len(data), "usage": 1 | 8}) // MAP_READ | COPY_DST
	defer staging.Call("destroy")
	bind := d.Call("createBindGroup", webDict{"layout": pipe.Call("getBindGroupLayout", 0), "entries": []any{webDict{"binding": 0, "resource": webDict{"buffer": work}}}})
	enc := d.Call("createCommandEncoder")
	pass := enc.Call("beginComputePass")
	pass.Call("setPipeline", pipe)
	pass.Call("setBindGroup", 0, bind)
	pass.Call("dispatchWorkgroups", groups[0], groups[1], groups[2])
	pass.Call("end")
	enc.Call("copyBufferToBuffer", work, 0, staging, 0, len(data))
	b.queue.Call("submit", []any{enc.Call("finish")})
	if _, err = webAwait(staging.Call("mapAsync", 1)); err != nil {
		return err
	}
	defer staging.Call("unmap")
	if js.CopyBytesToGo(data, js.Global().Get("Uint8Array").New(staging.Call("getMappedRange"))) != len(data) {
		return fmt.Errorf("incomplete WebGPU compute readback")
	}
	return nil
}
