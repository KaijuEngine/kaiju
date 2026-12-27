"""Count receiver demand on a complete paired Low replay. Writes per-frame CSV.
Pass diagnostic output directory, destination CSV and one or more matched reports.
This is an analysis of observations, not a work scheduler or a cost model.
"""
import argparse
import csv
import json
from pathlib import Path

import numpy as np


def frame(path, i, sample):
    w = np.fromfile(path / f'{i:03d}.bin', '<u4')
    n = int(w[0])
    f = w.view('<f4')
    stats = sample['Stats']
    assert i == w[2] == sample['Index'] and n == stats['Sites']
    assert n < 65536 and len(w) == 42 + 15*n
    assert stats['PatchSiteGroups'] == (n + 31)//32 and not stats['PatchHardware']
    center = f[7:10]
    assert list(center) == stats['PatchCenter']
    view, projection = f[10:42].reshape(2, 4, 4).astype(float)
    assert np.max(np.abs(np.r_[sample['Position'], 1.] @ view - [0, 0, 0, 1])) < .001
    levels, taps, near, age, lit = w[42:42+5*n].reshape(n, 5).T
    sites = f[42+5*n:].reshape(n, 10)
    assert np.all(np.isfinite(sites[:, :9]))
    assert np.all(age == sites[:, 9].view('<u4')) and age.min() > 0
    assert np.all(taps >= near) and np.all(near >= lit)
    assert w[1] >= w[3] >= w[6] and w[3] >= w[4] >= w[5]
    assert w[4] <= near.sum() <= 8*w[4]
    assert len(np.bincount(levels)) == 4
    pitch = .25 * np.exp2(levels.astype(float))
    # The reconstruction stencil is centred on the virtual cell centre,
    # not on the representative clipped triangle point stored in the site.
    xyz = sites[:, :3]
    delta = (xyz-center) / pitch[:, None]
    cell = np.floor(delta)
    centers = center+(cell+.5)*pitch[:, None]
    overlap = (levels > 0) & (np.abs(delta).max(1) < 8)
    # Vulkan homogeneous view planes, row-vector convention.
    x, y, z, t = (view @ projection).T
    planes = np.array([t+x, t-x, t+y, t-y, z, t-z])
    def outside(points, radius):
        for plane in planes:
            d = points @ plane[:3] + plane[3]
            yield d < -radius * np.abs(plane[:3]).sum()
    out = np.logical_or.reduce(list(outside(xyz, 0.)))
    clear = np.logical_or.reduce(list(outside(centers, pitch+.0001)))
    visible = near > 0
    signals = visible & (sites[:, 6:9].max(1)>0) & (lit>0)
    row = dict(index=i, phase=sample['Phase'], fragments=int(w[1]), pixels=int(w[6]),
               ties=int(w[3]-w[6]), receiver_fragments=int(w[4]), lit_fragments=int(w[5]),
               groups=stats['PatchSiteGroups'], carried=stats['PatchHistoryCopies'])
    for label, selection in dict(resident=age>0, cold=age==1, accepted=taps>0,
                                 nearest=visible, positive=signals, overlap=overlap,
                                 overlapNearest=overlap & visible, outside=out,
                                 outsideNearest=out & visible, excluded=clear,
                                 excludedNearest=clear & visible).items():
        counts = np.bincount(levels[selection], minlength=4)
        row[label] = int(counts.sum())
        for k, v in enumerate(counts):
            row[f'{label}{k}'] = int(v)
    # Match by exact key when a snapped grid is replaced. Zeroes have
    # equal value in Go's float keys. An age of one breaks all ancestry.
    keys = np.column_stack((levels.view('<f4'), sites[:, :6]+np.float32(0)))
    keys = keys.view('V28').ravel()
    return row, keys, age, visible, clear


def donors(run, donor, i, row, vis, need, outside, stats):
    w = np.fromfile(run / f'{i:03d}.bin', '<u4')
    n = row['resident']
    rays = np.fromfile(donor / f'{i:03d}.rays', '<u4')
    assert len(rays) == 32 + 26*n
    assert np.array_equal(w[10:42], rays[:32])
    assert np.array_equal(w[-10*n:], rays[32:32+10*n])
    view, projection = rays[:32].view('<f4').reshape(2, 4, 4).astype(float)
    b = rays[32+10*n:].reshape(-1, 8)
    hit = b[:, 0] != 0xffffffff
    assert b[hit, 0].max() < stats['Faces'] and b[:, 1].max() <= stats['Lights']
    points, rgb = b[:, 2:5].view('<f4'), b[:, 5:8].view('<f4')
    assert np.isfinite(rgb).all() and np.isfinite(points).all() and np.all(rgb >= 0)
    lit = rgb.max(1) > 0
    assert not (lit & ~hit).any()
    clip = view @ projection
    x, y, z, t = (points @ clip[:3] + clip[3]).T
    off = hit & ((np.abs(x)>t) | (np.abs(y)>t) | (z<0) | (z>t))
    row['bounceRays'] = 2*n
    row['shadowRays'] = int(b[:, 1].sum())
    row['hits'] = int(hit.sum())
    row['outsideHits'] = int(off.sum())
    row['litHits'] = int(lit.sum())
    row['outsideLit'] = int((off & lit).sum())
    row['excludedShadow'] = int(b[:, 1].reshape(n, 2)[outside].sum())
    for field, mask in (('nearest', vis), ('history', need)):
        selected = mask.repeat(2)
        row[field+'Lit'] = int((selected & lit).sum())
        row[field+'OutsideLit'] = int((selected & off & lit).sum())
        row[field+'OutsideReceivers'] = int((mask & (off & lit).reshape(n, 2).any(1)).sum())
        row[field+'Shadow'] = int(b[selected, 1].sum())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('run', type=Path)
    parser.add_argument('csv', type=Path)
    parser.add_argument('reports', type=Path, nargs='+')
    parser.add_argument('--donors', type=Path)
    a = parser.parse_args()
    if a.donors:
        a.reports.append(a.donors / 'report.json')
    data = json.loads((a.run / 'report.json').read_text())
    samples = data['Samples']
    assert len(samples) == 456 and data['Raster'] == data['Output'] == [1920,1080]
    for path in a.reports:
        other = json.loads(path.read_text())
        assert other['Settings'] == data['Settings'] and other['Raster'] == data['Raster']
        for s, t in zip(samples, other['Samples'], strict=True):
            for k in ('Phase','Step','DoorYaw','SunPitch','Power','Inserted','Wall','Stone','Chip','Position','Index'):
                assert s[k] == t[k], (s['Index'], k, s[k], t[k])
            for k in ('Faces','Lights','Sites','PatchCenter','PatchSiteGroups','PatchHistoryCopies'):
                assert s['Stats'][k] == t['Stats'][k], (s['Index'], k)
    rows = []
    future = None
    for i in reversed(range(len(samples))):
        row, keys, age, vis, outside = frame(a.run, i, samples[i])
        # Hindsight upper bound on history that eventually reached a nearest
        # reconstruction. This includes all positive taps, even on black sites.
        need = vis.copy()
        if future is not None:
            nk, na, nv = future
            if (na > 1).any():
                if np.array_equal(keys, nk):
                    assert np.all(na == age+1)
                    need |= nv
                else:
                    assert rows[-1]['carried'] == int(np.sum(na>1))
                    old = {k:j for j,k in enumerate(keys.tolist())}
                    assert len(old) == len(keys)
                    take = np.flatnonzero(na>1)
                    idx = [old[k] for k in nk[take].tolist()]
                    assert np.all(age[idx]+1 == na[take])
                    need[idx] |= nv[take]
        row['historyDemand'] = int(need.sum())
        row['laterFromOutside'] = int((need & ~vis & outside).sum())
        if a.donors:
            donors(a.run, a.donors, i, row, vis, need, outside, samples[i]['Stats'])
        rows.append(row)
        future = keys, age, need
    rows.reverse()
    with a.csv.open('w', newline='') as file:
        writer = csv.DictWriter(file, fieldnames=rows[0])
        writer.writeheader()
        writer.writerows(rows)
    if a.donors:
        for field in list(rows[0])[list(rows[0]).index('bounceRays'):]:
            values = [r[field] for r in rows]
            print(field, sum(values), 'min/max', min(values), max(values))
    for field in ('resident','accepted','nearest','positive','outside','outsideNearest',
                  'overlap','overlapNearest','excluded','excludedNearest','cold','historyDemand',
                  'laterFromOutside','fragments','pixels','ties','receiver_fragments','lit_fragments'):
        values = np.array([r[field] for r in rows])
        print(field, values.sum(), 'mean %.2f' % values.mean(), 'min/p50/p95/max',
              np.percentile(values, [0,50,95,100]).round(2))


if __name__ == '__main__':
    main()
