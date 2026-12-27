"""Check readiness and compare group decisions across two captured replays."""
import argparse
import hashlib
import json
from collections import Counter
from pathlib import Path

import numpy as np
from PIL import Image


def key(q):
    return (q['Mesh'], q['Material'], tuple(q['Textures'] or []), q['N'], q['Indices'])


def load(folder):
    report = json.loads((folder / 'report.json').read_text())
    hashes = (folder / 'actual.sha256').read_text().splitlines()
    assert report['Output'] == report['Raster'] == [1920, 1080]
    assert len(report['Samples']) == len(hashes) == 456
    assert report['Run']['Mode'] == 'off'
    with (folder / 'visibility.jsonl').open() as log:
        frames = []
        for i, (line, digest, sample) in enumerate(zip(log, hashes, report['Samples'], strict=True)):
            index, image = digest.split()
            assert int(index) == sample['Index'] == i
            batches = json.loads(line)
            if len(batches) != 1:
                raise ValueError(f'Expected one opaque batch on measured frame {i}')
            batch = batches[0]
            queried = Counter(key(q) for q in batch)
            visible = Counter(key(q) for q in batch if not q['Ready'] or q['Count'])
            missing = sum(not q['Ready'] for q in batch)
            frames.append((queried, visible, missing, image))
    return report, frames


def rgba(folder, digest):
    with Image.open(folder / (digest+'.png')) as f:
        a = np.array(f.convert('RGBA'))
    assert a.shape == (1080, 1920, 4)
    assert hashlib.sha256(a.tobytes()).hexdigest() == digest
    return a.astype(np.int16)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('first', type=Path)
    p.add_argument('second', type=Path)
    p.add_argument('--expect', nargs=2, action='append', metavar=('INDEX', 'CAPTURE'),
                   help='Require exactly these changed indices and match saved RGBA at each')
    args = p.parse_args()
    a, left = load(args.first)
    b, right = load(args.second)
    for k in ('Device', 'Driver', 'Settings', 'Lighting', 'Warmup'):
        assert a[k] == b[k], k
    for k in ('Mode', 'Variant', 'Action', 'FullShadows'):
        assert a['Run'][k] == b['Run'][k], k
    for folder, records in ((args.first, left), (args.second, right)):
        print(folder.name, 'queries', sum(r[0].total() for r in records),
              'visible', sum(r[1].total() for r in records),
              'unavailable', sum(r[2] for r in records))
    groups, decisions, changed, large = [], [], [], []
    pixels = peak = 0
    pairs = {}
    for i, (x, y) in enumerate(zip(left, right, strict=True)):
        for k in ('Phase', 'Step', 'DoorYaw', 'SunPitch', 'Power', 'Inserted',
                  'Wall', 'Stone', 'Chip', 'Position', 'Index'):
            assert a['Samples'][i][k] == b['Samples'][i][k], (k, i)
        if x[0] != y[0]:
            groups.append(i)
        if x[1] != y[1]:
            decisions.append(i)
        pair = x[3], y[3]
        if pair[0] == pair[1]:
            continue
        changed.append(i)
        if pair not in pairs:
            err = np.abs(rgba(args.first, pair[0])-rgba(args.second, pair[1]))
            assert not err[:, :, 3].any()
            pairs[pair] = int(err.max()), int(np.any(err, axis=2).sum())
        maximum, count = pairs[pair]
        pixels += count
        peak = max(peak, maximum)
        if maximum > 1:
            large.append((i, maximum, count, x[1] == y[1]))
    print('Different group sets', len(groups), groups[:10])
    print('Different visible sets', len(decisions), decisions[:10])
    print('Different images', len(changed), 'pixels', pixels, 'peak', peak)
    print('Above one code (index, peak, pixels, same visible groups)', large[:12])

    if args.expect:
        targets = {int(i): Path(d) for i, d in args.expect}
        if sorted(targets) != changed or len(targets) != len(args.expect):
            raise ValueError('The changed image indices do not match the specified reproductions')
        for i, folder in targets.items():
            report = json.loads((folder / 'report.json').read_text())
            for candidate in (a, b, report):
                candidate['Run'].pop('Output', None)
            if a != b or a != report:
                raise ValueError(f'Mismatched route, device or settings at {i}')
            index, digest = (folder / 'actual.sha256').read_text().splitlines()[i].split()
            if int(index) != i or digest != right[i][3]:
                raise ValueError(f'Different raw image at {i}')
            if not np.array_equal(rgba(folder, digest), rgba(args.second, digest)):
                raise ValueError(f'Different decoded image at {i}')
            print('Exact saved reproduction', i, digest)


if __name__ == '__main__':
    main()
