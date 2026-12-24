"""Make a synchronized Gallery comparison. Fixed 30 fps, no timing claims."""
import argparse
import os
from pathlib import Path
import subprocess


def export(images, output):
    args = ["ffmpeg", "-v", "error", "-n", "-filter_complex_threads", "3"]
    graph = []
    for route, last in (("tour", 372), ("door", 160)):
        for index, arm in enumerate(("off", "shared", "shared-indirect")):
            path = images/route/arm
            expected = {f"{t:03d}.png" for t in range(10, last+1)}
            if {p.name for p in path.glob("*.png")} != expected:
                raise ValueError(f"incomplete or unexpected frames in {path}")
            args += ["-threads", "1", "-framerate", "30", "-start_number", "10",
                     "-i", str(path/"%03d.png")]
            stream = index + (3 if route == "door" else 0)
            graph.append(f"[{stream}:v]scale=640:360:flags=area,setsar=1[{route}{index}]")
        graph.append("".join(f"[{route}{i}]" for i in range(3))
                     + f"hstack=inputs=3[{route}]")
    labels = ["GI off", "Combined", "Indirect only"]
    font = ""
    if os.name == "nt":
        path = Path(os.environ["WINDIR"], "Fonts", "segoeui.ttf")
        font = "fontfile='" + path.as_posix().replace(":", "\\:") + "':"
    header = ["[tour][door]concat=n=2:v=1:a=0,pad=1920:408:0:48:color=0x161D26"]
    for i, title in enumerate(labels):
        header.append(f"drawtext={font}text='{title}':x={i*640+20}:y=13:fontsize=22:fontcolor=white")
    graph.append(",".join(header)+"[video]")
    subprocess.run(args + ["-filter_complex", ";".join(graph), "-map", "[video]", "-an",
                            "-c:v", "libx264", "-threads", "4", "-crf", "16",
                            "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(output)], check=True)
    count = subprocess.check_output(["ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0",
                                     "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", str(output)])
    if int(count) != 514:
        raise ValueError(f"wrong decoded frame count {count!r}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("images", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    export(args.images, args.output)
