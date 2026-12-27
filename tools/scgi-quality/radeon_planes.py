"""Build a single-view capture overlay over an existing Radeon control.

Usage: python -B tools/scgi-quality/radeon_planes.py BASE/overlay.json OUT
Set SCGI_REFERENCE to the control capture directory before launching.
"""
import json
from pathlib import Path
import subprocess
import sys

from radeon_bindings import instrument


def generate(base: Path, output: Path):
    output = output.resolve()
    output.mkdir(exist_ok=False)
    overlay = json.loads(base.read_text(encoding='utf-8-sig'))
    replacements = overlay['Replace']

    def write(key, code):
        path = output / Path(key).name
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

    write(str(Path('src/rendering/radeon_planes.go').resolve()),
          Path(__file__).with_suffix('.go.txt').read_text(encoding='utf8'))
    edit('render_pass.go', ('c.depthPyramid = configureOpaqueDepth(device, a)',
                            '''c.depthPyramid = configureOpaqueDepth(device, a)
                            a.Image.Usage |= gpu_types.ImageUsageTransferSrcBit'''))
    edit('vk_render_pass.go', ('vk.CmdEndRenderPass(cmd.buffer)\n\tr.opaqueTiming.end()',
                              '''vk.CmdEndRenderPass(cmd.buffer)
                              r.radeonRecord(cmd.buffer)
                              r.opaqueTiming.end()'''))
    edit('report.go',
         ('"image/png"', '"image/png"\n"strings"'),
         ('last = now', '''if n>=warmup && n<warmup+frames {
              g.RadeonArm(n==warmup,false)
          }
          last = now'''),
         ('savePNG(g, index)', '''savePNG(g, index)
          if index==frames-1 {g.RadeonArm(false,true)}'''),
         ('digest := fmt.Sprintf("%x", sha256.Sum256(rgba))',
          '''digest := fmt.Sprintf("%x", sha256.Sum256(rgba))
          ref,err:=os.ReadFile(filepath.Join(os.Getenv("SCGI_REFERENCE"),"actual.sha256"))
          if err!=nil{panic(err)}
          rows:=strings.Fields(string(ref))
          mismatch:=rows[2*i+1]!=digest
          g.RadeonPlanes(run.Output,i,mismatch)'''))
    instrument(replacements, output)
    (output / 'overlay.json').write_text(json.dumps(overlay, indent=2), encoding='utf8')


if __name__ == '__main__':
    generate(*map(Path, sys.argv[1:]))
