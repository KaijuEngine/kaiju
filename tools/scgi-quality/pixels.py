"""Quantify pixel deltas separately from the strict PNG regression check."""
from argparse import ArgumentParser
from pathlib import Path
import json

from PIL import Image, ImageChops


def compare(reference, candidate):
    totals = [0] * 256
    worst = {}
    report = json.loads((candidate / "report.json").read_text())
    samples = report["Samples"]
    assert [s["Index"] for s in samples] in (list(range(456)), list(range(23,456,24)))
    for sample in samples:
        name = f'{sample["Index"]:03}.png'
        left, right = (d / name for d in (reference, candidate))
        if left.read_bytes() == right.read_bytes():
            continue
        with Image.open(left) as a, Image.open(right) as b:
            assert a.size == b.size == (2560, 1440)
            r,g,b = ImageChops.difference(a.convert("RGB"), b.convert("RGB")).split()
        delta = ImageChops.lighter(ImageChops.lighter(r,g),b)
        hist = delta.histogram()
        for i in range(1,256):
            totals[i] += hist[i]
        count = sum(hist[1:])
        if count:
            worst[name] = (delta.getextrema()[1],count)
    return dict(reference=str(reference), candidate=str(candidate), frames=len(samples),
                differing_frames=len(worst), differing_pixels=sum(totals),
                pixel_frames=2560*1440*len(samples),
                max_channel_error={i:n for i,n in enumerate(totals) if n},
                by_frame=worst)


if __name__ == "__main__":
    p=ArgumentParser(description=__doc__)
    p.add_argument("reference",type=Path)
    p.add_argument("candidate",type=Path)
    p.add_argument("output",type=Path)
    args=p.parse_args()
    result=compare(args.reference,args.candidate)
    args.output.write_text(json.dumps(result,indent=2))
    print({k:v for k,v in result.items() if k!="by_frame"})
