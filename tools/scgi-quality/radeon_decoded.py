"""Build the isolated immutable PNG experiment over DepthSun or its timing overlay.

Run from the repository root. The game chooses the host budget. No archive
or shader edits. Original GPU image allocation and eviction still apply.
"""
import argparse
import json
from pathlib import Path
import subprocess

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("overlay", type=Path)
p.add_argument("out", type=Path)
args = p.parse_args()
out = args.out.resolve()
out.mkdir(parents=True)
mapping = json.loads(args.overlay.read_text())["Replace"]


def patch(name, *changes, extra=""):
    key = next((k for k in mapping if Path(k).name == name),
               str(Path("src/rendering", name).resolve()))
    src = Path(mapping.get(key, key)).read_text(encoding="utf8")
    for a, b in changes:
        if src.count(a) != 1:
            raise ValueError((name, a))
        src = src.replace(a, b)
    target = out / name
    target.write_bytes(subprocess.check_output(["gofmt"], input=(src + extra).encode()))
    mapping[key] = str(target)


patch("gpu_device.go", ("type GPUDevice struct {", """type GPUDevice struct {
    decodedLimit, decodedReserved, decodedHits, decodedMisses atomic.Uint64"""))

patch("texture.go", ("t.stream.format = data.Format", """t.stream.format = data.Format
        device.retainRasterSource(t.stream, data)"""))

patch("material_stream_vulkan.go",
      ("type streamedImage struct {", """type streamedImage struct {
          decoded textures.TextureData"""),
      ("""d, err := TexturePixelsFromAsset(s.source, t.Key)
	if err != nil {
		return nil, err
	}""", """d := s.decoded
    if d.Mem == nil {
        g.decodedMisses.Add(1)
        var err error
        d,err = TexturePixelsFromAsset(s.source,t.Key)
        if err!=nil {return nil,err}
    } else {
        g.decodedHits.Add(1)
    }"""),
      extra="""
// SetDecodedMaterialBudget is an opt-in lifetime admission limit for
// immutable PNG sources, set once before loading a packaged scene.
// The texture owns its pixels. Evicting a GPU image does not retire
// the source. Reservations are conservative even after a texture dies.
func (t *TextureCache) SetDecodedMaterialBudget(n uint64) {
    t.device.decodedLimit.Store(n)
}

func (g *GPUDevice) DecodedMaterialStats() (bytes,hits,misses uint64) {
    return g.decodedReserved.Load(),g.decodedHits.Load(),g.decodedMisses.Load()
}

// Called under the pending data lock before draw publication. Ownership
// moves from pendingData. Uploads use a value copy and a read-only slice.
func (g *GPUDevice) retainRasterSource(s *streamedImage, d *textures.TextureData) {
    s.decoded=textures.TextureData{}
    limit:=g.decodedLimit.Load()
    if limit==0 || len(d.Mem)==0 || d.InternalFormat!=textures.TextureInputTypeRgba8 ||
       d.Dimensions!=textures.TextureDimensions2 || d.Width<=0 || d.Height<=0 ||
       len(d.Mem)!=d.Width*d.Height*4 {return}
    n:=uint64(cap(d.Mem))
    for {
        used:=g.decodedReserved.Load()
        if used>limit || n>limit-used {return}
        if g.decodedReserved.CompareAndSwap(used,used+n) {
            s.decoded=*d
            return
        }
    }
}
""")

patch("route.go", ("host.TextureCache().SetRasterImageReserve(256 << 20)",
                   """host.TextureCache().SetRasterImageReserve(256 << 20)
    if runtime.GOOS=="windows" { host.TextureCache().SetDecodedMaterialBudget(1024<<20) }"""))
patch("report.go", ("type report struct {", """type report struct {
    DecodedBytes,DecodedHits,DecodedMisses,StartHits,StartMisses uint64"""),
      ("if n == warmup && timed {", """if n==warmup { _,r.StartHits,r.StartMisses=g.DecodedMaterialStats() }
      if n == warmup && timed {"""),
      ("last = now", """if n==warmup+frames { r.DecodedBytes,r.DecodedHits,r.DecodedMisses=g.DecodedMaterialStats() }
      last = now"""))
patch("material_stream_test.go", extra="""
func TestRasterImageReserveHost(t *testing.T) {
    g:=new(GPUDevice)
    cache:=NewTextureCache(g,&countingTextureDatabase{})
    src:=textures.TextureData{Width:1,Height:1,Dimensions:textures.TextureDimensions2,
        InternalFormat:textures.TextureInputTypeRgba8,Mem:make([]byte,4,8)}
    var a,b streamedImage
    g.retainRasterSource(&a,&src)
    if a.decoded.Mem!=nil {t.Fatal("default enabled")}
    cache.SetDecodedMaterialBudget(8)
    g.retainRasterSource(&a,&src)
    g.retainRasterSource(&b,&src)
    if !reflect.DeepEqual(a.decoded,src) || b.decoded.Mem!=nil || g.decodedReserved.Load()!=8 {t.Fatal("admission or byte accounting")}
    g.retainRasterSource(&a,&src)
    if a.decoded.Mem!=nil {t.Fatal("stale pixels on failed readmission")}
}
""")
(out/"overlay.json").write_text(json.dumps({"Replace":mapping},indent=2))
