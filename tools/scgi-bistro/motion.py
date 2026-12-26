"""Make a synchronized review movie and contact sheet from two lossless runs.

The movie uses a fixed replay cadence, independent of measured game speed.
Keep the input images and reports for full resolution inspection.
"""
import argparse
import json
from pathlib import Path
import subprocess

import numpy as np
from PIL import Image, ImageDraw


def render(off, on, output):
    arms = [json.loads((p/"report.json").read_text()) for p in (off,on)]
    for r, mode in zip(arms, ("off","on")):
        if r["Run"]["Mode"] != mode or r["Run"]["Action"] != "capture":
            raise ValueError("expected GI-off and GI-on captures")
    if arms[0]["Raster"] != arms[1]["Raster"]:
        raise ValueError("unmatched raster")
    sheet = Image.new("RGB", (3*320, 10*198))
    pen = ImageDraw.Draw(sheet)
    # Show the moving door as well as steady views before and after edits.
    probes = (0,23,48,71,95,119,143,167,191,215,216,218,221,239,263,287,335,383,431,455)
    data = []
    prev = None
    for i, (a,b) in enumerate(zip(*(r["Samples"] for r in arms), strict=True)):
        if a["Index"] != i or any(a[k]!=b[k] for k in
                ("Index","Position","DoorYaw","SunPitch","Power","Phase","Step","Inserted","Wall","Stone","Chip")):
            raise ValueError(f"unmatched frame {i}")
        frames = []
        for path in (off,on):
            with Image.open(path/f"{i:03}.png") as img:
                if list(img.size)!=arms[0]["Raster"]:
                    raise ValueError(f"size at {i}")
                frames.append(img.convert("RGB").resize((320,180),Image.Resampling.BOX))
        d = np.asarray(frames[1],dtype=np.int16) - np.asarray(frames[0],dtype=np.int16)
        change = None if prev is None else float(abs(d-prev).mean())
        data.append(dict(index=i, phase=a["Phase"], mean=d.mean(axis=(0,1)).tolist(),
                         p99=float(np.quantile(d,.99)), absFrameChange=change))
        prev=d
        if i in probes:
            j=probes.index(i)
            x,y=0,(j%10)*198
            if j==10:
                sheet.save(output.with_name(output.name+"-route.png"))
            pen.rectangle((x,y,x+959,y+17),fill="black")
            pen.text((x+5,y+2),f"{i:03}  {a['Phase']}     GI off",fill="white")
            pen.text((320,y+2),"GI on",fill="white")
            pen.text((640,y+2),"Absolute display difference x8",fill="white")
            for col,im in enumerate(frames+[Image.fromarray(np.clip(abs(d)*8,0,255).astype("uint8"))]):
                sheet.paste(im,(col*320,y+18))
    if len(data)!=456:
        raise ValueError("incomplete motion")
    sheet.save(output.with_name(output.name+"-edits.png"))
    output.with_suffix(".json").write_text(json.dumps(data,indent=1))
    subprocess.run(["ffmpeg","-n","-loglevel","error","-filter_complex_threads","3",
        "-threads","3","-framerate","24","-i",str(off/"%03d.png"),
        "-threads","3","-framerate","24","-i",str(on/"%03d.png"),
        "-filter_complex","[0:v]scale=960:540[a];[1:v]scale=960:540[b];[a][b]hstack",
        "-an","-pix_fmt","yuv420p","-c:v","libx264","-crf","16","-threads","4",
        "-movflags","+faststart",str(output.with_suffix(".mp4"))],check=True)


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    for k in ("off","on","output"):
        p.add_argument(k,type=Path)
    render(**vars(p.parse_args()))
