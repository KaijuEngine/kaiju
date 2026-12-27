"""Build an isolated one-query visibility hold for an existing desktop overlay.

Only fresh, independently queried positive results refresh the hold. The
availability fallback also reports positive by design. Use the existing
view and group state so that different cameras do not share decisions.
"""
import argparse
import json
from pathlib import Path
import subprocess

p = argparse.ArgumentParser(description=__doc__)
p.add_argument('overlay', type=Path)
p.add_argument('directory', type=Path)
args = p.parse_args()
out = args.directory.resolve()
out.mkdir(parents=True)
cfg = json.loads(args.overlay.read_text())
mapping = cfg['Replace']
directory = Path('src/rendering').resolve()


def patch(filename, changes, suffix=''):
    key = str(directory / filename)
    source = Path(mapping.get(key, key)).read_text(encoding='utf-8')
    for old, new in changes:
        if source.count(old) != 1:
            raise ValueError(old)
        source = source.replace(old, new)
    target = out / filename
    target.write_bytes(subprocess.check_output(['gofmt'], input=(source+suffix).encode()))
    mapping[key] = str(target)


patch('gpu_device.go', [('type globalUniformBufferSet struct {',
                         'type globalUniformBufferSet struct {\n visibilityEpoch uint64')])
patch('draw_instance.go', [('type DrawInstanceViewState struct {',
                            'type DrawInstanceViewState struct {\n visibilityPositive uint64')])
patch('material_visibility_vulkan.go', [
    ('var list []visibilityDraw', '''
    uniforms:=g.globalUniformsForView(view.Key())
    if uniforms==nil { return nil }
    uniforms.visibilityEpoch++
    epoch:=uniforms.visibilityEpoch
    var list []visibilityDraw'''),
    ('if n == 0 {\n\t\t\thidden[list[i].group] = true',
     'if !list[i].state.keepVisibility(epoch,n) {\n\t\t\thidden[list[i].group] = true')
], '''
// A single false zero must not punch a hole in an already visible group.
// Remember only the query, never the decision made using the previous query.
// A skipped batch breaks continuity. Missing results already fail open.
func (s *DrawInstanceViewState) keepVisibility(epoch uint64, samples uint32) bool {
    if samples!=0 {
        s.visibilityPositive=epoch
        return true
    }
    keep:=s.visibilityPositive!=0 && epoch-s.visibilityPositive==1
    s.visibilityPositive=0
    return keep
}
''')
(out / 'hold.json').write_text(json.dumps(cfg, indent=2))
test = Path(__file__).with_name('visibility_hold_test.go.txt').resolve()
mapping[str(directory/'visibility_hold_test.go')] = str(test)
(out / 'hold.test.json').write_text(json.dumps(cfg, indent=2))
