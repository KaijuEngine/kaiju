"""Prepare an isolated nonblocking visibility read after the submission fence.

Run from the repository root on a fresh copy of the benchmark overlay.
"""
import argparse
import json
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('overlay', type=Path)
parser.add_argument('output', type=Path)
args = parser.parse_args()
cfg = json.loads(args.overlay.read_text())
source = Path('src/rendering/material_visibility_vulkan.go').resolve()
target = args.output.resolve().with_name(source.name)
if str(source) in cfg['Replace'] or args.output.exists() or target.exists():
    raise SystemExit('Use a fresh visibility overlay')
text = source.read_text()
start = text.index('results := make([]uint32, len(list))')
end = text.index('return results, nil', start)
if text[start:end].count('vc.QueryResultWaitBit') != 1:
    raise SystemExit('Recheck the visibility query')
text = text[:start] + """// endSingleTimeCommands already waited for this submission's fence.
    // A query with no result must never hide a potentially visible group.
    words := make([]uint32, 2*len(list))
    status := vk.GetQueryPoolResults(vk.Device(g.LogicalDevice.Handle), v.pool, 0,
        uint32(len(list)), uint(len(words)*4), unsafe.Pointer(&words[0]), 8,
        vk.QueryResultFlags(vc.QueryResultWithAvailabilityBit))
    if status != vc.Success && status != vc.NotReady {
        return nil, fmt.Errorf("visibility results %d", status)
    }
    results, missing := visibilityCounts(words)
    if missing != 0 || status == vc.NotReady {
        fmt.Printf("SCGI_VISIBILITY queries=%d missing=%d result=%d\\n", len(results),missing,status)
    }
    """ + text[end:]
text += """
// Each query is a pair of 32-bit words. Compact forward in place so reads
// never alias a count already written. Unavailable counts are undefined.
func visibilityCounts(words []uint32) ([]uint32, int) {
    counts := words[:len(words)/2]
    missing := 0
    for i := range counts {
        if words[2*i+1] == 0 {
            counts[i] = 1
            missing++
        } else {
            counts[i] = words[2*i]
        }
    }
    return counts,missing
}
"""
target.parent.mkdir(parents=True, exist_ok=True)
target.write_bytes(subprocess.check_output(['gofmt'],input=text.encode()))
cfg['Replace'][str(source)] = str(target)
args.output.write_text(json.dumps(cfg,indent=2))
test = Path(__file__).with_name('visibility_readback_test.go.txt').resolve()
cfg['Replace'][str(source.with_name('visibility_readback_test.go'))] = str(test)
args.output.with_suffix('.test.json').write_text(json.dumps(cfg, indent=2))
