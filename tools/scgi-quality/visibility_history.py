"""Build the isolated rigid visibility query reuse overlay over DepthSun."""
import argparse
import json
from pathlib import Path
import subprocess

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("base", type=Path)
p.add_argument("out", type=Path)
args = p.parse_args()
out = args.out.resolve()
out.mkdir(parents=True)
mapping = json.loads(args.base.read_text())["Replace"]
renderer = Path("src/rendering").resolve()


def patch(name, *edits, suffix=""):
    key = next((p for p in mapping if Path(p).name == name), str(renderer / name))
    source = Path(mapping.get(key, key)).read_text(encoding="utf8")
    for old, new in edits:
        if source.count(old) != 1:
            raise ValueError((name, old))
        source = source.replace(old, new)
    if suffix:
        source += "\n" + Path(__file__).with_name(suffix).read_text()
    dest = out / name
    dest.write_bytes(subprocess.check_output(["gofmt"], input=source.encode()))
    mapping[key] = str(dest)


patch("material_visibility_vulkan.go",
      ("type materialVisibility struct {", """type materialVisibility struct {
        history visibilityHistory
        complete bool"""),
      ("results, missing := visibilityCounts(words)", """results, missing := visibilityCounts(words)
       v.complete = status == vc.Success && missing == 0"""),
      ("""hits, err := g.visibility.query(g, list, key, pass.construction.AttachmentDescriptions[3].Format)
\tif err != nil {
\t\tslog.Error("material visibility unavailable", "error", err)
\t\treturn nil
\t}""", """depth := pass.construction.AttachmentDescriptions[3].Format
       h:=&g.visibility.history
       reuse:=h.stable && h.residents==len(g.residentImages) && h.reserve==g.rasterReserve.Load() &&
         h.matches(list,key,depth,epoch,false)
       hits:=h.hits
       if reuse {
         h.epoch=epoch
         g.visibilityReuses.Add(1)
       } else {
         var err error
         g.visibility.complete=false
         hits,err=g.visibility.query(g, list, key, depth)
         if err!=nil {
             h.reset()
             slog.Error("material visibility unavailable","error",err)
             return nil
         }
         h.observe(list,key,depth,epoch,hits,g.visibility.complete)
       }"""),
      ("// The query fence covers previous graphics submissions.", """// A cache hit does not submit a fence. Never release a raster
       // image here without the matching graphics completion. Any new
       // streamed image or reserve change forces a fresh query.
       if reuse {return hidden}
       // The query fence covers previous graphics submissions."""),
      ("g.releaseRasterImages(keep)", """g.releaseRasterImages(keep)
       h.residents=len(g.residentImages)
       h.reserve=g.rasterReserve.Load()"""),
      suffix="visibility_history.go.txt")
patch("gpu_device.go", ("type GPUDevice struct {", "type GPUDevice struct {\n visibilityReuses atomic.Uint64"))
patch("report.go", ("DepthFrames, PrimaryDraws", "VisibilityReuses, DepthFrames, PrimaryDraws"),
      ("sample{PrimaryDraws:", "sample{VisibilityReuses:g.VisibilityReuses(),PrimaryDraws:"))
patch("shadow_damage_test.go", ('"testing"', '"testing"\n "unsafe"'), suffix="visibility_history_test.go.txt")
(out / "overlay.json").write_text(json.dumps({"Replace": mapping}, indent=2))
