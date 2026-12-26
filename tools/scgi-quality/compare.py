"""Match sparse controls to a full tour, measure RGB differences and save exact crops."""
import argparse
import json
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw


def read(path):
    data = json.loads((path / "report.json").read_text())
    assert data["Raster"] == data["Output"] == [2560,1440]
    assert data["Run"]["Mode"] == "on" and data["Warmup"] == 48
    assert not data["Run"]["FullShadows"]
    frames = {s["Index"]:s for s in data["Samples"]}
    assert len(frames) in (19,456)
    return data, frames


def compare(first, second, mode, out):
    a, x = read(first)
    b, y = read(second)
    for k in ("Lighting", "Device", "Driver", "Raster"):
        assert a[k] == b[k], k
    key = {"distance":"DistanceFallback","filter":"DenoisePasses","native":"HardwareQueries"}[mode]
    assert [k for k,v in a["Settings"].items() if b["Settings"][k] != v] == [key]
    assert a["Settings"][key] and not b["Settings"][key]
    results = []
    if mode == "distance":
        selections = [(23,0,382), (71,30,620), (119,22,0), (239,22,0)]
    else:
        selections = [(23,1040,600), (71,1030,580), (119,1250,820), (239,1250,820)]
    sheet = Image.new("RGB", (3*480, 4*340))
    pen = ImageDraw.Draw(sheet)
    for i in range(23,456,24):
        for k in ("Index","Position","DoorYaw","SunPitch","Power","Phase","Step","Inserted","Wall","Stone","Chip"):
            assert x[i][k] == y[i][k], (i,k)
        for k in ("PatchCenter","Sites","Faces","Lights","PatchHardware","PatchProbeRays","PatchDenoisePasses"):
            if k == {"distance":"PatchProbeRays","filter":"PatchDenoisePasses","native":"PatchHardware"}[mode]:
                assert x[i]["Stats"][k] and not y[i]["Stats"][k], (i,k)
            else:
                assert x[i]["Stats"][k] == y[i]["Stats"][k], (i,k)
        images = []
        for j,root in enumerate((first,second)):
            g = (x,y)[j][i]["Stats"]
            assert not (g["Skipped"] or g["Fallback"] or g["PatchQueryFailure"])
            with Image.open(root/f"{i:03}.png") as im:
                assert im.size == (2560,1440)
                images.append(np.asarray(im.convert("RGB")))
        delta = images[0].astype(np.int16) - images[1]
        absolute = abs(delta)
        changed = np.any(delta!=0,axis=-1)
        results.append(dict(frame=i, center=x[i]["Stats"]["PatchCenter"],
                            changed=int(changed.sum()), maximum=int(absolute.max()),
                            mae=float(absolute.mean()), signed=float(delta.mean()),
                            p99=float(np.quantile(absolute,.99)), over8=int((absolute.max(axis=2)>8).sum())))
        for row,(frame,left,top) in enumerate(selections):
            if frame != i:
                continue
            for col,label in enumerate((first.name, second.name, "Absolute display difference x8")):
                pos = (col*480, row*340)
                pen.text(pos, f"{frame:03d}  {label}", fill="white")
                roi = np.s_[top:top+320,left:left+480]
                pixels = images[col][roi] if col<2 else np.minimum(255,8*absolute[roi]).astype(np.uint8)
                sheet.paste(Image.fromarray(pixels),(pos[0],pos[1]+20))
    sheet.save(out.with_suffix(".png"))
    out.with_suffix(".json").write_text(json.dumps(results, indent=2))
    print(out, "mean abs/channel", np.mean([r["mae"] for r in results]),
          "peak", max(r["maximum"] for r in results),
          "peak changed pixels", max(r["changed"] for r in results),
          "max over 8", max(r["over8"] for r in results))
    if mode != "native":
        assert any(r["changed"] for r in results), "no effect"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("first", type=Path)
    parser.add_argument("second", type=Path)
    parser.add_argument("mode", choices=("distance","filter","native"))
    parser.add_argument("out", type=Path)
    compare(**vars(parser.parse_args()))
