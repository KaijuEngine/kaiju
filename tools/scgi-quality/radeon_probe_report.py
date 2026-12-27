"""Compare indexed Radeon captures and the optional per-frame diagnostic overlay.

Run with the archived reference first. Give two instrumented runs last to
compare logical resources. Reports and mismatching PNGs must be retained.
"""
import hashlib
import json
import sys
from collections import Counter
from pathlib import Path

import numpy as np
from PIL import Image


def require(ok, *message):
    if not ok:
        raise ValueError(message)


def ledger(root, baseline=None):
    report = json.loads((root / 'report.json').read_text())
    samples = report['Samples']
    run = report['Run']
    require(report['Device'] == 'AMD Radeon(TM) Graphics' and
            report['Raster'] == report['Output'] == [1920, 1080] and
            report['Warmup'] == 48 and len(samples) == 456 and
            (run['Mode'], run['Action'], run['Variant']) == ('off', 'capture', 'red'),
            root, 'unexpected capture')
    if baseline:
        for k in ('Device', 'Driver', 'Lighting', 'Settings', 'Raster', 'Output'):
            require(baseline[k] == report[k], root, k)
    lines = (root / 'actual.sha256').read_text().splitlines()
    require(len(lines) == len(samples), root, 'ledger')
    hashes = []
    for i, (line, s) in enumerate(zip(lines, samples)):
        index, digest = line.split()
        require(int(index) == s['Index'] == i and len(digest) == 64 and
                s['DepthFrames'] == samples[0]['DepthFrames'] + i and
                s['DepthFrames'] > 0 and not (s['Updates'] or s['PrepareNS'] or s['PatchesNS']),
                root, i, 'frame')
        if baseline:
            for key in ('Position', 'Phase', 'Step', 'DoorYaw', 'SunPitch', 'Power',
                        'Inserted', 'Wall', 'Stone', 'Chip', 'Stats', 'Frame'):
                require(s[key] == baseline['Samples'][i][key], root, i, key)
        hashes.append(digest)
    return report, hashes


def decode(root, digest):
    with Image.open(root / (digest + '.png')) as image:
        rgba = np.asarray(image.convert('RGBA'))
    require(hashlib.sha256(rgba.tobytes()).hexdigest() == digest, root, digest)
    return rgba


def planes(root):
    if not (root / 'planes.txt').exists():
        return []
    rows = [line.split() for line in (root / 'planes.txt').read_text().splitlines()]
    require(len(rows) == 456 and all(len(row) == 6 and int(row[0]) == i
                                   for i, row in enumerate(rows)), root, 'planes')
    return rows


def values(root, row, mask):
    # The deployed Radeon control uses D32_SFLOAT_S8_UINT, depth aspect only.
    require(int(row[1]) in (126, 130), root, 'expected float depth', row[1])
    for j, dtype in enumerate(('<f2', '<f4', '<f4', '<f2')):
        path = root / f'{row[0]}-{j}.raw'
        data = np.memmap(path, dtype=dtype, mode='r')
        require(hashlib.sha256(data).hexdigest() == row[2+j], path, 'digest')
        yield data.reshape(1080, 1920, -1)[mask]


def differences(ref, left, root, right, rows):
    total = frames = 0
    for i, (a, b) in enumerate(zip(left, right)):
        if a == b:
            continue
        old, new = decode(ref, a), decode(root, b)
        mask = np.any(old != new, axis=2)
        frames += 1
        total += int(mask.sum())
        result = dict(changed=int(mask.sum()),
                      black=int(np.all(new[mask, :3] == 0, axis=1).sum()),
                      alpha=int((old[mask, 3] != new[mask, 3]).sum()))
        if rows:
            hdr, pos, depth, post = values(root, rows[i], mask)
            result.update(empty=int((pos[:, 3] == 0).sum()),
                          zeroHDR=int(np.all(hdr == 0, axis=1).sum()),
                          zeroPost=int(np.all(post == 0, axis=1).sum()),
                          writtenDepth=int((depth < 1).sum()),
                          depthRange=[float(depth.min()), float(depth.max())])
        print(root.name, i, result)
    print(root.name, frames, 'frames differ,', total, 'pixels')


def bindings(root):
    counts, writes = Counter(), {}
    with (root / 'bindings.jsonl').open() as stream:
        for i, line in enumerate(stream, -48):
            r = json.loads(line)
            require(i == r['Index'], root, i, 'binding alignment')
            for group in r['Sets'] or []:
                images = group['Images']
                key = group['Set']
                state = (group['Uniform'], group['GI'], group['GIOffset'], group['GISize'],
                         [(x['Key'], x['Generation'], x['BoundView'], x['BoundSampler'],
                           x['Layout']) for x in images])
                if group['Write']:
                    writes[key] = state
                if i >= 0:
                    counts['sets'] += 1
                    counts['reused'] += int(not group['Write'])
                    counts['stale'] += int(writes.get(key) != state)
                    counts['imageMismatch'] += sum(
                        (x['View'], x['Sampler']) != (x['BoundView'], x['BoundSampler'])
                        for x in images)
            if i < 0:
                continue
            q, d = r['Queries'] or [], r['Draws'] or []
            counts['frames'] += 1
            counts['queries'] += len(q)
            counts['unavailable'] += sum(not x['Available'] for x in q)
            counts['draws'] += len(d)
            counts['checked'] += sum(x['Checked'] for x in q + d)
            counts['mismatched'] += sum(x['Raw'] != x['Mapped'] for x in q + d if x['Checked'])
            events = [(x['Action'], x['Fence']) for x in r['Events']]
            for at, (action, fence) in enumerate(events):
                if action == 'query':
                    counts['queryFences'] += 1
                    counts['unpaired'] += int(events[at+1:at+3] != [
                        ('single-submit', fence), ('single-complete', fence)])
            def identity(x):
                return tuple(x[k] for k in ('Mesh', 'Material', 'Topology', 'Geometry',
                                             'Indices', 'Count', 'Size', 'Raw', 'Mapped'))
            draws = [[identity(x) for x in d if x['Phase'] == phase] for phase in (1, 2)]
            counts['phaseDifferences'] += int(draws[0] != draws[1])
            yield ([(identity(x), bool(x['Samples']), x['Hidden']) for x in q], draws,
                   [[(x['Key'], x['Generation'], x['Revision']) for x in g['Images']]
                    for g in r['Sets'] or []])
    require(counts['frames'] == 456, root, 'binding count')
    print(root.name, dict(counts))


def main(ref, *roots):
    baseline, left = ledger(ref)
    probes = []
    for root in roots:
        report, right = ledger(root, baseline)
        rows = planes(root)
        differences(ref, left, root, right, rows)
        if rows:
            probes.append((root, rows))
    if len(probes) == 2:
        (first, a), (second, b) = probes
        for col, name in enumerate(('hdr', 'position', 'depth', 'transparent'), 2):
            print(name, [i for i in range(456) if a[i][col] != b[i][col]])
        fields = ('visibility', 'draws', 'images')
        diff = {k: [] for k in fields}
        for i, (x, y) in enumerate(zip(bindings(first), bindings(second), strict=True)):
            for k, l, r in zip(fields, x, y):
                if l != r:
                    diff[k].append(i)
        print('logical record differences', diff)
    else:
        for root, _ in probes:
            for _record in bindings(root):
                pass


if __name__ == '__main__':
    main(*map(Path, sys.argv[1:]))
