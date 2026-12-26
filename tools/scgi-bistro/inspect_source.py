"""Read FBX 7.5 material connections verbatim, without resolving linked textures."""
from pathlib import Path
import json
import struct
import sys


def items(f):
    while True:
        end, count, size, name_len = struct.unpack("<QQQB", f.read(25))
        if not end:
            return
        name = f.read(name_len).decode()
        yield name, count, f.tell() + size < end
        f.seek(end)


def values(f, count):
    result = []
    for _ in range(count):
        key = f.read(1)
        if key in (b"S", b"R"):
            raw = f.read(struct.unpack("<I", f.read(4))[0])
            result.append(raw.split(b"\0", 1)[0].decode(errors="replace"))
        else:
            fmt = "<" + {b"L":"q", b"I":"i", b"D":"d", b"F":"f", b"Y":"h", b"C":"?"}[key]
            result.append(struct.unpack(fmt, f.read(struct.calcsize(fmt)))[0])
    return result


def inventory(path):
    mats, textures, models, links, geometry = {}, {}, {}, [], {}
    with path.open("rb") as f:
        assert f.read(27).endswith(struct.pack("<I", 7500))
        for block, count, _ in items(f):
            if block == "Connections":
                for tag, n, _ in items(f):
                    if tag == "C":
                        links.append(values(f, n))
            if block != "Objects":
                continue
            for tag, n, has in items(f):
                if tag not in ("Material","Texture","Model","Geometry"):
                    continue
                uid, name, kind = values(f,n)
                if tag=="Geometry":
                    geometry[uid] = f.tell()
                    continue
                if tag=="Model":
                    models[uid] = {"name":name,"slots":[],"ids":[]}
                    if has:
                        for child,nn,sub in items(f):
                            if child=="Properties70" and sub:
                                for key,num,_ in items(f):
                                    if key=="P":
                                        prop=values(f,num)
                                        if prop[0]=="ScalingPivot":
                                            models[uid]["pivot"]=prop[4:]
                    continue
                if tag=="Material":
                    mat = mats[uid] = {"name":name,"id":uid,"textures":{},"factors":{}}
                if not has:
                    continue
                for child,n,has in items(f):
                    if tag=="Texture" and child in ("FileName","RelativeFilename"):
                        textures[uid] = values(f,n)[0].replace("\\","/").split("/")[-1]
                    if tag=="Material" and child=="Properties70" and has:
                        for key,nn,_ in items(f):
                            if key=="P":
                                vals=values(f,nn)
                                mat["factors"][vals[0]]=vals[4:]
    for key, uid, parent, *slot in links:
        if uid in textures and parent in mats:
            mats[parent]["textures"][slot[0] if slot else key]=textures[uid]
        if uid in mats and parent in models:
            models[parent]["slots"].append(mats[uid]["name"])
            models[parent]["ids"].append(uid)
        if uid in geometry and parent in models:
            models[parent]["offset"] = geometry[uid]
    return {"materials": list(mats.values()), "models": list(models.values())}


if __name__=="__main__":
    Path(sys.argv[2]).write_text(json.dumps(inventory(Path(sys.argv[1])), indent=2))
