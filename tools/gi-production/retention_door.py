"""Replay the two Windows door controls after extracting the cold archive."""
from collections import defaultdict
from pathlib import Path
import statistics
import sys

import combined_retention as cr
from verify.gallery_replay import check_log


def replay(root):
    rows = defaultdict(list)
    devices = set()
    for i, mode in enumerate(('off', 'shared', 'shared', 'off', 'off', 'shared')):
        log = root/f'{i}-{mode}.log'
        csv = log.with_suffix('.csv')
        check_log(log.read_bytes(), log.name, 'door', mode)
        data = cr.check(log, 'door', mode, csv, report=False)
        devices.add(csv.read_text().splitlines()[0].split('timestamp_ns=')[-1])
        markers = [s.split() for s in log.read_text().splitlines() if s.startswith('AFTERLIGHT_REUSE ')]
        for rec, fields in zip(data, markers, strict=True):
            seq = rec['sequence']
            state = 'hit'
            for tick in (41, 81, 121):
                if tick <= seq < tick+3:
                    state = 'reject_opaque'
                if seq == tick+3:
                    state = 'cold'
            if fields[5] != state or int(fields[4]) != seq or fields[6] != '44704':
                raise ValueError(f'{log.name} incorrect state at {seq}')
        rows[mode].append({entry['tick']: entry for entry in data})
    if len(devices) != 1:
        raise ValueError('mismatched device or timestamp scale')
    for tick in (43, 83, 123):
        for col in ('ns', 'record_ns', 'gpu_ns'):
            n = tick if col == 'ns' else tick-1
            shared = [s[n][col]/1e6 for s in rows['shared']]
            off = [s[n][col]/1e6 for s in rows['off']]
            delta = statistics.mean(x-y for x, y in zip(shared, off, strict=True))
            print(root.name, tick, col, 'shared', shared, 'off', off, 'delta', delta)
    print('maximum shared tick', [max(s, key=lambda k: s[k]['ns']) for s in rows['shared']])
    return devices


if __name__ == '__main__':
    if len(sys.argv) < 3:
        raise SystemExit("Supply at least two extracted timing directories")
    devices = [replay(Path(d)) for d in sys.argv[1:]]
    if any(d != devices[0] for d in devices[1:]):
        raise ValueError('different devices')
