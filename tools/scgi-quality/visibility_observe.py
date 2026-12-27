"""Record material visibility results for a capture overlay. No shader changes."""
import argparse
import json
import subprocess
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('overlay', type=Path)
parser.add_argument('out', type=Path)
args = parser.parse_args()
args.out.mkdir(parents=True)
cfg = json.loads(args.overlay.read_text())
files = cfg['Replace']


def instrument(name, edits, suffix=''):
    [k] = [k for k in files if Path(k).name == name]
    code = Path(files[k]).read_text()
    for before, after in edits:
        if code.count(before) != 1:
            raise ValueError(before)
        code = code.replace(before, after)
    target = (args.out / name).resolve()
    target.write_bytes(subprocess.check_output(['gofmt'], input=(code+suffix).encode()))
    files[k] = str(target)


instrument('material_visibility_vulkan.go', [
    ('import (', 'import (\n "os"\n "path/filepath"\n "encoding/json"'),
    ('results, missing := visibilityCounts(words)', '''
    observations:=make([]visibilityObservation,0,len(list))
    for i,d := range list {
        m:=d.group.MaterialInstance
        v:=visibilityObservation{Mesh:d.group.Mesh.Key(),Material:m.Id,
            N:int(d.state.visibleCount),Indices:uint32(d.group.Mesh.MeshId.indexCount),
            Count:words[2*i],Ready:words[2*i+1]}
        for _,t:= range m.Textures {
            if t==nil {v.Textures=append(v.Textures,"");continue}
            v.Textures=append(v.Textures,t.Key)
        }
        observations=append(observations,v)
    }
    visibilityLog=append(visibilityLog,observations)
    results, missing := visibilityCounts(words)''')], r'''
type visibilityObservation struct {
    Mesh,Material string
    Textures []string
    N int
    Indices,Count,Ready uint32
}
var visibilityLog [][]visibilityObservation
func SaveVisibilityLog(dir string,index,frames int) {
    defer func(){visibilityLog=visibilityLog[:0]}()
    if index<0 || index>=frames{return}
    file,e:=os.OpenFile(filepath.Join(dir,"visibility.jsonl"),os.O_CREATE|os.O_APPEND|os.O_WRONLY,0644)
    if e!=nil {panic(e)}
    if e=json.NewEncoder(file).Encode(visibilityLog);e!=nil{panic(e)}
    if e=file.Close();e!=nil{panic(e)}
}
''')
instrument('report.go', [('n++\n\t\tstats := v.SurfaceGIStats()',
                          '''n++
        rendering.SaveVisibilityLog(run.Output,n-warmup-1,frames)
        stats := v.SurfaceGIStats()''')])
(args.out / 'observe.json').write_text(json.dumps(cfg, indent=2))
