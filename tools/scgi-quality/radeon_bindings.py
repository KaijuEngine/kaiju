"""Add diagnostic-only resource tracking to a DepthSun or DepthXYZ overlay.

bindings.jsonl has one record per successful present through measured index
455. Warmup indices are negative. Compare logical keys, payload CRCs and
decisions between runs. Handle IDs are local to one process. The visibility
offset intentionally differs in XYZ. Only the two opaque phases are traced
as draws. Queue marks report successful submissions and observed fence waits.
"""
from pathlib import Path
import subprocess


def instrument(replacements: dict[str, str], output: Path):
    def write(key, code):
        path = output.resolve() / Path(key).name
        path.write_bytes(subprocess.check_output(['gofmt'], input=code.encode()))
        replacements[key] = str(path)

    def edit(name, *changes):
        key = next((k for k in replacements if Path(k).name == name),
                   str(Path('src/rendering', name).resolve()))
        code = Path(replacements.get(key, key)).read_text(encoding='utf-8-sig')
        for anchor, replacement in changes:
            if code.count(anchor) != 1:
                raise ValueError((name, anchor))
            code = code.replace(anchor, replacement)
        write(key, code)

    source = Path(__file__).with_suffix('.go.txt').read_text(encoding='utf8')
    write(str(Path('src/rendering/radeon_bindings.go').resolve()), source)
    edit('report.go', ('renderedFrames.Add(1)', '''renderedFrames.Add(1)
        rendering.RadeonBindingFrame(run.Output, n-warmup, frames)'''))
    edit('material_visibility_vulkan.go',
         ('vk.CmdEndQuery(b, v.pool, uint32(i))', '''vk.CmdEndQuery(b, v.pool, uint32(i))
            if radeonTracing { radeonVisibility(d.group, d.state, frame, uintptr(offsets[0])) }'''),
         ('if err := g.endSingleTimeCommands(cmd);', '''
         if radeonTracing { radeonMark("query", unsafe.Pointer(cmd.fence)) }
         if err := g.endSingleTimeCommands(cmd);'''),
         ('results, missing := visibilityCounts(words)', '''if radeonTracing {
             radeonResults(words)
         }
         results, missing := visibilityCounts(words)'''),
         ('// The query fence covers previous graphics submissions.', '''if radeonTracing {
             start := len(radeonTrace.Queries)-len(list)
             for i, d := range list {
                 radeonTrace.Queries[start+i].Hidden = hidden[d.group]
             }
         }
         // The query fence covers previous graphics submissions.'''))
    edit('gpu_device_drawing_vulkan.go',
         ('if !state.descriptorCache.ShouldWrite(frame, signature) {', '''
         writeSet := state.descriptorCache.ShouldWrite(frame, signature)
         if radeonTracing && material.renderPass.construction.Name == "opaque" {
             radeonDescriptors(group, state, frame, drawIndex, i, writeSet,
                 globalBuffer.Handle, giBuffer.Handle, giOffset, giSize)
         }
         if !writeSet {'''),
         ('bindMesh(vk.Buffer(meshId.vertexBuffer.Handle), vk.Buffer(meshId.indexBuffer.Handle))',
          '''bindMesh(vk.Buffer(meshId.vertexBuffer.Handle), vk.Buffer(meshId.indexBuffer.Handle))
          if radeonTracing && scratch == &g.Painter.drawScratch && scratch.depthPhase != 0 {
              radeonDraw(group, state, frame, scratch.depthPhase, unsafe.Pointer(active))
          }'''))
    edit('material_stream_vulkan.go',
         ('g.residentImages[t] = s', '''g.residentImages[t] = s
            if radeonTracing { radeonImageEvent("adopt", t) }'''),
         ('id := s.raster.replacePixels(nil).id', '''if radeonTracing { radeonImageEvent("evict", t) }
            id := s.raster.replacePixels(nil).id'''))
    edit('gpu_device_vulkan.go',
         ('// A busy queue can exceed', '''if radeonTracing { radeonMark("single-submit", unsafe.Pointer(cmd.fence)) }
         // A busy queue can exceed'''),
         ('if res := vk.ResetFences(vkDevice, 1, &cmd.fence);', '''
          if radeonTracing { radeonMark("single-complete", unsafe.Pointer(cmd.fence)) }
          if res := vk.ResetFences(vkDevice, 1, &cmd.fence);'''),
         ('cpu.Fence = t.checkpoint()', '''cpu.Fence = t.checkpoint()
            if radeonTracing { radeonMark("slot-ready", unsafe.Pointer(g.submission.fence)) }'''),
         ('g.geometry.depthPyramid.submitted(g)', '''if radeonTracing { radeonMark("main-submit", unsafe.Pointer(fence)) }
            g.geometry.depthPyramid.submitted(g)'''))
