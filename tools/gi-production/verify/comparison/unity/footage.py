"""Synchronized Kaiju and Unity footage. Lighting is intentionally labelled as unmatched."""
import argparse
import os
from pathlib import Path
import subprocess


def export(kaiju, unity, prefix, out):
    font = ""
    if os.name == "nt":
        file = Path(os.environ["WINDIR"], "Fonts", "segoeui.ttf")
        font = "fontfile='" + file.as_posix().replace(":", "\\:") + "':"
    args = ["ffmpeg", "-v", "error", "-n", "-filter_complex_threads", "3"]
    graph = []
    for route, end in (("tour", 372), ("door", 160)):
        for index, folder in enumerate((kaiju / route / "off", kaiju / route / "shared",
                                        unity / (prefix + route + "-off"), unity / (prefix + route + "-on"))):
            if {p.name for p in folder.glob("*.png")} != {f"{n:03}.png" for n in range(10, end + 1)}:
                raise ValueError("Incomplete frames at " + str(folder))
            args.extend(["-threads", "1", "-framerate", "30", "-start_number", "10", "-i", str(folder / "%03d.png")])
            stream = index + 4 * (route == "door")
            title = ("Kaiju", "Unity 6.7")[index // 2] + ("   /   GI off", "   /   GI on")[index % 2]
            graph.append(f"[{stream}:v]scale=640:360:flags=area,setsar=1,pad=640:400:0:40:color=0x17202B,"
                         f"drawtext={font}text='{title}':x=16:y=8:fontsize=19:fontcolor=white[{route}{index}]")
        graph.append("".join(f"[{route}{i}]" for i in range(4))
                     + f"xstack=inputs=4:layout=0_0|640_0|0_400|640_400[{route}]")
    graph.append("[tour][door]concat=n=2:v=1:a=0,pad=1280:840:0:0:color=0x17202B,"
                 f"drawtext={font}text='Matched poses    /    Different light falloff and display response    /    Fixed 30 fps'"
                 ":x=16:y=809:fontsize=18:fontcolor=0xBDD8EC[video]")
    subprocess.run(args + ["-filter_complex", ";".join(graph), "-map", "[video]", "-an", "-c:v", "libx264",
                           "-threads", "3", "-crf", "16", "-pix_fmt", "yuv420p", "-movflags", "+faststart", out],
                   check=True)
    count = subprocess.check_output(["ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0",
                                     "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", out])
    if int(count) != 514:
        raise ValueError("Unexpected output length")


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("kaiju", type=Path)
    ap.add_argument("unity", type=Path)
    ap.add_argument("out", type=Path)
    ap.add_argument("--prefix", default="")
    args = ap.parse_args()
    export(args.kaiju, args.unity, args.prefix, args.out)
