"""Build an offline, pixel-preserving Gallery comparison from two capture folders."""
import argparse
import base64
import json
from pathlib import Path
import struct

PAGE = """<!doctype html>
<html lang=en><meta charset=utf-8><meta name=viewport content="width=device-width, initial-scale=1">
<title>Afterlight · Light on the walls</title>
<style>
*{box-sizing:border-box}body{background:#161719;color:#faf7ef;font:16px/1.4 system-ui;margin:auto;max-width:1340px;padding:20px}
header,nav,footer{display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:10px}
h1{font-size:clamp(20px,3vw,30px);font-weight:550;letter-spacing:-.03em;margin:0}
small{letter-spacing:.1em;color:#e9b59b}nav{margin:16px 0}button{font:inherit;border:1px solid #595956;border-radius:6px;background:#282a2d;color:inherit;padding:6px 12px;cursor:pointer;margin:2px}
button[aria-pressed=true]{background:#ffcab0;color:#101214;border-color:#ffcab0}
figure{isolation:isolate;position:relative;aspect-ratio:16/9;margin:0;overflow:hidden;background:#090909}
img{width:100%;display:block;position:absolute;inset:0}
#top{clip-path:inset(0 0 0 var(--x))}
#edge{position:absolute;inset:0 auto 0 var(--x);border-left:2px solid white;filter:drop-shadow(0 0 3px black)}
#edge:after{content:'↔';position:absolute;top:50%;transform:translate(-50%,-50%);background:white;border-radius:50%;padding:4px 8px;font-weight:bold;color:#111}
output{position:absolute;top:2%;padding:4px 8px;border-radius:4px;background:#121212cf;font-size:14px}
#left{left:1.2%}#right{right:1.2%}input{position:absolute;width:100%;height:100%;margin:0;opacity:0;cursor:ew-resize}
figure:focus-within{outline:2px solid #ffcab0}footer{color:#cac6c4;font-size:14px;margin-top:12px}
</style>
<header><h1>Light on the walls</h1><small>AFTERLIGHT  /  WINDOWS  /  1280 × 720</small></header>
<nav><div id=pose></div><div id=pair></div></nav>
<figure id=frame><img id=under alt=""><img id=top alt=""><div id=edge></div><output id=left></output><output id=right></output>
<input aria-label="Move the comparison divider" type=range min=0 max=1000 value=500></figure>
<footer><div id=note></div><div>Drag the divider or use the arrow keys.</div></footer>
<script>
const data=IMAGES;
const labels=['GI off','GI on','Bounce alone','Joint repair · GI on','Joint repair · bounce alone'];
const pairs=[[0,1],[1,2],[1,3],[2,4]];
let tick=60, pair=0;
const get=id=>document.getElementById(id), range=document.querySelector('input');
function position(){get('frame').style.setProperty('--x',range.value/10+'%')}
function draw(){
 const [a,b]=pairs[pair];
 for(const [i,img,label] of [[a,'under','left'],[b,'top','right']]){
   get(img).src=data[tick][i];get(img).alt=get(label).textContent=labels[i]
 }
 get('note').textContent=tick===60?'Look at the plaster beside the small red panel. The large reflector is out of view.':'Look along the left edge of the large reflector. The wall is brightly lit even with GI off.';
 for(const [id,active] of [['pose',tick===60?0:1],['pair',pair]])
   Array.from(get(id).children).forEach((b,i)=>b.setAttribute('aria-pressed',i===active));
 position()
}
function controls(id,labels,change){labels.forEach((label,i)=>{let b=document.createElement('button');b.textContent=label;b.onclick=()=>{change(i);draw()};get(id).append(b)})}
controls('pose',['Doorway · 60','West wall · 221'],i=>tick=i?221:60);
controls('pair',['Off / on','Isolate bounce','Compare repair','Compare bounce'],i=>pair=i);
range.oninput=position;draw()
</script></html>"""


def images(control, repair, tick):
    def load(root, mode):
        raw = (root / "tour" / mode / f"{tick:03d}.png").read_bytes()
        if raw[:8] != b"\x89PNG\r\n\x1a\n" or struct.unpack(">II", raw[16:24]) != (1280, 720):
            raise ValueError("Expected a 720p capture")
        return "data:image/png;base64," + base64.b64encode(raw).decode("ascii")
    if load(control, "off") != load(repair, "off"):
        raise ValueError("Unmatched off images")
    return [load(control, "off")] + [load(src, mode) for src in (control, repair)
                                     for mode in ("shared", "shared-indirect")]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("control", "repair", "output"):
        parser.add_argument(arg, type=Path)
    args = parser.parse_args()
    data = {tick: images(args.control, args.repair, tick) for tick in (60, 221)}
    with args.output.open("x", encoding="utf8") as output:
        output.write(PAGE.replace("IMAGES", json.dumps(data)))
