"""Reproduce an observed GI-off capture difference from saved visibility logs.

Generate a separate diagnostic overlay only. Never use this as a benchmark,
optimization, build default or phone deployment. The project supplies the
affected capture indices and keys. The normal comparison log stays pre-fault.
"""
import argparse
import json
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('observed', type=Path)
parser.add_argument('out', type=Path)
parser.add_argument('reference', type=Path)
parser.add_argument('--index', type=int, action='append', default=[])
parser.add_argument('--slot', type=int, action='append', default=[])
parser.add_argument('--target', nargs=2, type=int, action='append', default=[],
                    metavar=('INDEX', 'SLOT'))
args = parser.parse_args()
if bool(args.index) != bool(args.slot):
    parser.error('Supply --index and --slot together')
targets = {}
for i, j in args.target + [(i, j) for i in args.index for j in args.slot]:
    targets.setdefault(i, set()).add(j)
if not targets or min(targets)<0:
    parser.error('Need nonnegative indices')
report = json.loads((args.reference/'report.json').read_text())
assert report['Run']['Mode'] == 'off' and report['Run']['Action'] == 'capture'
logs = (args.reference/'visibility.jsonl').read_text().splitlines()
assert len(logs) == len(report['Samples'])
schedule = []
for index, slots in targets.items():
    [batch] = json.loads(logs[index])
    keys = []
    for slot in sorted(slots):
        if slot<0:
            raise ValueError(slot)
        q = batch[slot]
        if not (q['Ready'] and q['Count'] and sum(p['Mesh']==q['Mesh'] for p in batch)==1):
            raise ValueError((index, slot))
        keys.append(json.dumps(q['Mesh'])+':true')
    schedule.append(f'case {index}: rendering.VisibilityFault = map[string]bool{{'+','.join(keys)+'}')
args.out.mkdir(parents=True)
cfg = json.loads(args.observed.read_text())
files = cfg['Replace']


def write(name, changes):
    [key] = [item for item in files if Path(item).name == name]
    code = Path(files[key]).read_text()
    for old, new in changes:
        if code.count(old) != 1:
            raise ValueError(old)
        code = code.replace(old, new)
    path = (args.out/name).resolve()
    path.write_bytes(subprocess.check_output(['gofmt'], input=code.encode()))
    files[key] = str(path)


write('material_visibility_vulkan.go', [
    ('var visibilityLog [][]visibilityObservation',
     'var VisibilityFault map[string]bool\nvar visibilityLog [][]visibilityObservation'),
    ('if n == 0 {', '''if VisibilityFault[list[i].group.Mesh.Key()] {
        if n==0 { panic("target already hidden before diagnostic") }
        fmt.Printf("DIAGNOSTIC_ONLY suppress slot %d\\n",i)
        delete(VisibilityFault,list[i].group.Mesh.Key())
        n=0
    }
    if n == 0 {''')])
write('report.go', [('rendering.SaveVisibilityLog(run.Output, n-warmup-1, frames)', '''
    rendering.SaveVisibilityLog(run.Output, n-warmup-1, frames)
    if len(rendering.VisibilityFault)>0 {panic("target missing")}
    if run.Mode!="off" || run.Action!="capture" {panic("diagnostic only")}
    switch n-warmup {
    '''+'\n'.join(schedule)+'''
    default: rendering.VisibilityFault=nil
    }''')])
(args.out/'diagnostic.json').write_text(json.dumps(cfg, indent=2))
