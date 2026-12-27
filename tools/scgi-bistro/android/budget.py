"""Generate a mobile-only source overlay for an already built Shared project."""
import json
from pathlib import Path
import sys

# Only the packaged benchmark treats all its material PNGs as immutable.

if "--reserve" in sys.argv and not {"--share", "--residency"}.issubset(sys.argv):
    raise SystemExit("--reserve requires --share and --residency")

src=Path(sys.argv[1]).resolve()/"src/gameplay"
out=Path(sys.argv[2]).resolve()
out.mkdir(exist_ok=True)
report=(src/"report.go").read_text()
hook="func savePNG(g *rendering.GPUDevice, i int) {"
assert report.count(hook)==1
(out/"report.go").write_text(report.replace(hook,hook+"\n\tsampleHeap(i)"))
(out/"memory_android.go").write_text(Path(__file__).with_name("memory_android.go.txt").read_text())
files=["report.go","memory_android.go"]
if "--share" in sys.argv:
    route=(src/"route.go").read_text()
    prepare="func Prepare(host *engine.Host) {"
    assert route.count(prepare)==1
    mode="StreamRigidMaterialImages" if "--residency" in sys.argv else "ShareImmutableMaterialImages"
    setup = prepare+f"\n\thost.TextureCache().{mode}()"
    if "--reserve" in sys.argv:
        setup += "\n\thost.TextureCache().SetRasterImageReserve(256 << 20)"
    (out/"route.go").write_text(route.replace(prepare,setup))
    files.append("route.go")
if "--settle" in sys.argv:
    sequence=(src/"sequence.go").read_text()
    hook="c.start = ctx.Host.Frame()"
    assert sequence.count(hook)==1
    schedule="ctx.Host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) { releaseLoadMemory() })"
    (out/"sequence.go").write_text(sequence.replace(hook,hook+"\n\t\t"+schedule))
    files.append("sequence.go")
    with (out/"memory_android.go").open("a") as f:
        f.write("""
// The stage, all its uploads and the first BVH are ready. Release decode
// scratch before replay on the constrained device. Keep one policy for
// interactive play and both measured arms. No forced GC in the timed loop.
func releaseLoadMemory() {
    sampleHeap(-2)
    debug.SetMemoryLimit(192 << 20)
    debug.FreeOSMemory()
    sampleHeap(-3)
}
""")
(out/"memory.json").write_text(json.dumps({"Replace":{str(src/f):str(out/f) for f in files}},indent=2))
