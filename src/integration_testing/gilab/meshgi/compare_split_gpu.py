"""Check, summarize and export the split offscreen Vulkan trials. Python 3.10+."""
import math
import statistics as stats
import sys
from pathlib import Path

import compare27 as base

FIELDS = {
    'STAGEFRAME': 'solver length trial frame ms',
    'STAGE': 'solver length trial mean p95 p99 max',
    'GPUBVH': 'bytes ms',
    'GPUBUILD': 'solver retained fresh ms',
    'GPUATLAS': 'solver bytes ms',
    'GPUVIEW': 'solver view pitch taps rays lighting_bytes total_bytes primary_ms links_ms pack_ms',
    'GPUQUALITY': 'solver view hits misses brightness error first_brightness first_error tail_brightness tail_error direct_rgb_mae_over_luma',
    'GPURUN': 'solver trial setup cold mean p95 p99 max distinct',
    'GPUFRAME': 'solver trial frame ms',
    'SPLITDEEP': 'solver view taps noise first_brightness first_error stored_brightness stored_error tail_brightness tail_error full_brightness full_error snapped_brightness snapped_error',
}
VIEWS = ('gallery', 'side', 'high', 'offaxis', 'turn')
STANDARD = ('mesh', 'world', 'meshhq', 'worldhq', 'strata')


def parse(path):
    data = {tag: [] for tag in FIELDS}
    lines = path.read_text(encoding='ascii').splitlines()
    base.require(lines[-1] == "PASS", path)
    for line in lines:
        tag, *fields = line.split(": ")[-1].split(",")
        if tag not in data:
            continue
        row = dict(zip(FIELDS[tag].split(), fields, strict=True))
        for key in row.keys() - {'solver', 'view'}:
            value = float(row[key])
            base.require(math.isfinite(value) and value >= 0, line)
            row[key] = value
        data[tag].append(row)
    return data


def stages(path, modes):
    data = parse(path / 'stages/log.txt')
    variants = (1, 2, 6, 7, 8, 0)
    keys = [(m, v, k) for m in modes for v in variants for k in range(1, 4)]
    base.unique(data['STAGE'], 'solver length trial', keys)
    base.unique(data['STAGEFRAME'], 'solver length trial frame', [(*key, i) for key in keys for i in range(120)])
    for run in data['STAGE']:
        frames = sorted(r['ms'] for r in data['STAGEFRAME']
                        if all(r[k] == run[k] for k in ('solver', 'length', 'trial')))
        for field, value in zip(('mean', 'p95', 'p99', 'max'), (stats.mean(frames), frames[113], frames[118], frames[119])):
            base.require(abs(value - run[field]) < .000002, run)
    base.save(path, 'vulkan-stages', data['STAGE'])
    for m in modes:
        totals = [stats.median(r['mean'] for r in data['STAGE'] if r['solver']==m and r['length']==v)
                  for v in variants]
        print(path.name, 'stage', m, *(round(n, 4) for n in totals))


def device(path):
    desktop = path.name == 'desktop'
    trials = {'standard2' if desktop else 'standard': STANDARD, 'atlas': ('compact', 'strata', 'worldhq')}
    if desktop:
        trials.update(dense=('strata',), fine=('strata',), stagger=('strata',))
        deep = parse(path / 'deep.txt')['SPLITDEEP']
        base.unique(deep, 'solver view taps', [('strata', v, t) for v in VIEWS for t in (128, 768, 4096)])
        base.save(path, 'deep', deep)
    stages(path, ('mesh', 'strata') if desktop else ('mesh',))
    trials['team'] = ('mesh', 'strata')
    summary, quality, views = [], [], []
    for trial, modes in trials.items():
        folder = path / trial
        data = parse(folder / 'log.txt')
        base.require(len(data['GPUBVH']) == 1 and data['GPUBVH'][0]['bytes'] > 0, trial)
        base.unique(data['GPUBUILD'], 'solver', [(m,) for m in modes])
        base.unique(data['GPUATLAS'], 'solver', [(m,) for m in modes if trial == 'atlas'])
        base.unique(data['GPUVIEW'], 'solver view', [(m,v) for m in modes for v in VIEWS])
        base.unique(data['GPUQUALITY'], 'solver view', [(m,v) for m in modes for v in (*VIEWS, 'move')])
        base.unique(data['GPURUN'], 'solver trial', [(m,j) for m in modes for j in range(1,4)])
        base.unique(data['GPUFRAME'], 'solver trial frame',
                    [(m,j,k) for m in modes for j in range(1,4) for k in range(120)])
        kind = trial.removesuffix('2')
        for mode in modes:
            for shot in ('gallery', 'turn', 'move'):
                image = (folder / f'{mode}-{shot}.png').read_bytes()
                base.require(image[16:24] == bytes.fromhex('00000500000002d0'), (folder, shot))
            def rows(tag):
                return [r for r in data[tag] if r['solver'] == mode]

            runs = rows('GPURUN')
            for run in runs:
                times = sorted(r['ms'] for r in rows('GPUFRAME') if r['trial'] == run['trial'])
                base.require(run['distinct'] > 1 and run['cold'] > 0, run)
                for field, value in zip(('mean','p95','p99','max'), (stats.mean(times), times[113], times[118], times[119])):
                    base.require(abs(value-run[field]) < .000002, run)
            q = rows('GPUQUALITY')
            v = rows('GPUVIEW')
            base.require(all(0 < r['brightness'] and r['hits'] > r['misses'] for r in q), mode)
            base.require(all(r['rays'] == (0 if trial == 'atlas' else 1280*720*r['taps']/r['pitch']**2) for r in v), mode)
            entry = dict(mode=kind, solver=mode)
            for key in ('setup','cold','mean','p95','p99'):
                entry[key] = stats.median(r[key] for r in runs)
            entry['max'] = max(r['max'] for r in runs)
            entry['build_ms'] = rows('GPUBUILD')[0]['ms']
            entry['bvh_ms'] = data['GPUBVH'][0]['ms']
            entry['atlas_ms'] = rows('GPUATLAS')[0]['ms'] if trial == 'atlas' else 0
            entry['links_ms'] = stats.median(r['links_ms'] for r in v)
            entry['rays'] = v[0]['rays']
            entry['lighting_bytes'] = v[0]['lighting_bytes']
            entry['total_bytes'] = v[0]['total_bytes']
            for r in q:
                entry[r['view']] = r['error']
            entry['min_brightness'] = min(r['brightness'] for r in q)
            entry['max_brightness'] = max(r['brightness'] for r in q)
            entry['max_shadow_discrepancy'] = max(r['direct_rgb_mae_over_luma'] for r in q)
            quality.extend(dict(mode=kind, **r) for r in q)
            views.extend(dict(mode=kind, **r) for r in v)
            summary.append(entry)
            print(path.name, kind, mode, *(round(entry[k], 4) for k in ('mean','p95','gallery','turn','move','max_shadow_discrepancy')))
    baseline = {(q['solver'], q['view']): q for q in quality if q['mode']=='standard'}
    for q in (r for r in quality if r['mode']=='team'):
        control = baseline[q['solver'], q['view']]
        for key in ('error','brightness','first_error','tail_error','misses'):
            base.require(abs(q[key]-control[key]) < 1e-4, (q, control))
    base.save(path, 'vulkan-split', summary)
    base.save(path, 'vulkan-quality', quality)
    base.save(path, 'vulkan-views', views)


if __name__ == '__main__':
    for name in sys.argv[1:]:
        device(Path(name))
