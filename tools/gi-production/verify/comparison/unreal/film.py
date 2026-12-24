"""Create and independently decode a silent native-lighting comparison at common ticks."""
import argparse
from pathlib import Path
import os
import subprocess

import audit


def sources(args, route):
    for root, label, suffixes in [(args.kaiju, "Kaiju", ("off","shared")),
                                  (args.unity, "Unity 6.7", ("off","on")),
                                  (args.unreal, "Unreal 5.9", ("off","shared"))]:
        for index, arm in enumerate(suffixes):
            folder = root/route/arm if label != "Unity 6.7" else root/("gi-unity-u4-"+route+"-"+arm)
            yield folder, label + ("    /    GI on" if index else "    /    GI off")


def render(args):
    cmd = ["ffmpeg", "-v", "error", "-n", "-filter_complex_threads","3"]
    graph = []
    font = ""
    if os.name == "nt":
        path = Path(os.environ["WINDIR"], "Fonts", "segoeui.ttf")
        font = "fontfile='" + path.as_posix().replace(":", "\\:") + "':"
    for r, route in enumerate(("tour", "door")):
        for i, (folder, title) in enumerate(sources(args, route)):
            audit.require({f"{n:03}.png" for n in audit.FULL[route]} ==
                          {p.name for p in folder.glob("*.png")}, str(folder))
            cmd.extend(["-threads","1","-framerate","30","-start_number","10","-i",str(folder/"%03d.png")])
            graph.append(f"[{r*6+i}:v]scale=640:360:flags=area,format=yuv420p,setsar=1,"
                         f"pad=640:400:0:40:color=0x17202B,drawtext={font}text='{title}'"
                         f":x=16:y=7:fontsize=20:fontcolor=white[{route}{i}]")
        graph.append("".join(f"[{route}{i}]" for i in range(6))
                     +f"xstack=inputs=6:layout=0_0|0_400|640_0|640_400|1280_0|1280_400[{route}]")
    graph.append("[tour][door]concat=n=2:v=1:a=0,pad=1920:848:0:0:color=0x17202B,"
                 f"drawtext={font}text='Afterlight     /     Matched camera and motion     /     Different light falloff, shadows and display response     /     Fixed 30 fps'"
                 ":x=16:y=811:fontsize=20:fontcolor=0xBDD8EC[video]")
    subprocess.run(cmd+["-filter_complex",";".join(graph),"-map","[video]","-an","-c:v","libx264",
                        "-threads","4","-crf","15","-pix_fmt","yuv420p","-movflags","+faststart",args.out],check=True)


def verify(args):
    import cv2
    import numpy as np
    cv2.setNumThreads(1)
    cap = cv2.VideoCapture(str(args.out))
    worst, total = np.zeros(6), 0
    for route in ("tour","door"):
        for tick in audit.FULL[route]:
            ok, img = cap.read()
            audit.require(ok and img.shape == (848,1920,3), "unreadable frame")
            for i, (folder, _) in enumerate(sources(args, route)):
                x,y = i//2*640, i%2*400+40
                ref = cv2.imread(str(folder/f"{tick:03}.png"))
                ref = cv2.resize(ref,(640,360),interpolation=cv2.INTER_AREA)
                err = cv2.absdiff(img[y:y+360,x:x+640],ref).mean()
                worst[i] = max(worst[i],err)
            total += 1
    print(total,worst)
    audit.require(not cap.read()[0] and total==514 and worst.max()<3, "unexpected video data")
    cap.release()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    parser.add_argument("--kaiju",type=Path,default=audit.ROOT/".cache/gi-finite-proof")
    parser.add_argument("--unity",type=Path,default=audit.ROOT/".cache")
    parser.add_argument("--unreal",type=Path,default=audit.ROOT/".cache/gi-ue-full")
    parser.add_argument("--verify",action="store_true")
    args = parser.parse_args()
    if not args.verify:
        render(args)
    verify(args)
