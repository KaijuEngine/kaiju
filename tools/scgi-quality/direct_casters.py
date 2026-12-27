"""Overlay a DepthGuard desktop build with the direct-caster experiment.

Run from the repo root. Only the reviewed rigid Studio shadow vertex
modules and standard rigid depth records qualify. Keep the original
depth settings, raster order, light projection and page update policy.
"""
import argparse
import json
from pathlib import Path
import subprocess


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("base", type=Path)
parser.add_argument("out", type=Path)
args = parser.parse_args()
out = args.out.resolve()
out.mkdir(parents=True)
mapping = json.loads(args.base.read_text())["Replace"]
renderer = Path("src/rendering").resolve()


def patch(name, old, new, suffix=""):
    key = str(renderer / name)
    source = Path(mapping.get(key, key)).read_text(encoding="utf8")
    if source.count(old) != 1:
        raise ValueError((name, old))
    source = source.replace(old, new)
    if suffix:
        source += "\n" + Path(__file__).with_name(suffix).read_text(encoding="utf8")
    target = out / name
    target.write_bytes(subprocess.check_output(["gofmt"], input=source.encode()))
    mapping[key] = str(target)


patch("gpu_draw_scratch_vulkan.go", "type vulkanDrawScratch struct {",
      "type vulkanDrawScratch struct {\n casterClip directCasterClip")
patch("shadow_recording_vulkan.go", "job.scratch.cascade = cascade",
      "job.scratch.cascade = cascade\n job.scratch.casterClip = src.casterClip")
patch("shader.go", "type Shader struct {", "type Shader struct {\n rigidCaster bool")
patch("gpu_device_shader_vulkan.go",
      "shader.RenderId.stockSelection = proveStockSelection",
      """shader.rigidCaster = rigidCasterModule(vMem) && len(stages) <= 2
      shader.RenderId.stockSelection = proveStockSelection""")
patch("static_shadow_cache.go",
      """s.shadowFailed = false
\tg.DrawView(pass.renderPass, pass.draws, lights, s.shadows[:], view, view.LayerMask())""",
      """s.shadowFailed = false
      clip := &g.Painter.drawScratch.casterClip
      if ok && key.direct && key.ring && key.paged && view.Options.shadowReceivers {
          area := s.shadowUpdate
          if area.w == 0 { area = s.shadowCoverage }
          *clip = newDirectCasterClip(key.matrix,area)
      }
      g.DrawView(pass.renderPass, pass.draws, lights, s.shadows[:], view, view.LayerMask())
      *clip = directCasterClip{}""")
patch("gpu_device_drawing_vulkan.go",
      """if state.geometry.culled && count == 0 {
\t\t\tcontinue
\t\t}""",
      """if state.geometry.culled && count == 0 {
          continue
      }
      if scratch.casterClip.active && (group.shadowCaster || s.rigidCaster) && scratch.casterClip.excludes(group,state) {continue}""")
patch("shadow_casters.go", "import (", 'import (\n "crypto/sha256"', "direct_casters.go.txt")
patch("shadow_damage_test.go", "package rendering", "package rendering", "direct_casters_test.go.txt")
(out / "overlay.json").write_text(json.dumps({"Replace": mapping}, indent=2))
