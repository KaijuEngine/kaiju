"""Cross-check saved Stage bindings, source geometry counts, and texture mip choices."""
import argparse
from collections import Counter
import json
import struct

from stage import Path, load, record, rows


def verify(root):
    content, work = root / "Content", root / "Provenance"
    d = load(work / "source.json")
    stage = load(content / ("Bistro"+d["scene"]+".stage"))
    links = load(work/"links.json")
    entries = {e["Name"]:e for e in stage["Entities"]}
    assert len(entries)==len(stage["Entities"])==len(d["objects"])
    meshes, results = {}, Counter()
    for i,group in enumerate(d["groups"]):
        file = content/(group["stem"]+".glb")
        with file.open("rb") as f:
            magic,version,size,length,typ=struct.unpack("<4sIII4s",f.read(20))
            assert magic==b"glTF" and version==2 and typ==b"JSON"
            doc=json.loads(f.read(length))
        paths = links[i]
        assert len(doc["meshes"])==group["count"]
        for node in doc["nodes"]:
            part=doc["meshes"][node["mesh"]]["primitives"][0]
            key=paths["mesh"]+"#mesh="+node["name"]
            assert key not in meshes
            meshes[key]=doc["accessors"][part["indices"]]["count"]//3
        surface=load(content / paths["path"])
        assert surface["ContentID"]==paths["material"] and surface["Program"]
        results[surface["Studio"]["blend"]]+=1
    for name,center,parts in rows(d,links):
        parent=entries[name]
        assert all(abs(x-y)<1e-5 for x,y in zip(center,parent["P"])),name
        kids={k["Name"]:k for k in parent.get("Kids",[])}
        if len(parts)>1:
            assert len(kids)==len(parts)
            results["parents"]+=1
        for i,(label,mesh,mat) in enumerate(parts):
            target=kids[label] if kids else parent
            assert stage["Meshes"][target["Mesh"]]==mesh
            assert stage["Materials"][target["Mat"]]==mat
            if kids:
                assert target["P"]==[0,0,0]
            count = meshes.pop(mesh)
            assert count==d["objects"][name]["slots"][str(i)]["triangles"]
            results["triangles"]+=count
            results["meshEntities"]+=1
    assert not meshes and results["triangles"]==d["triangles"]
    results["sourceObjects"]=len(entries)
    for key,item in load(work/"textures.json").items():
        w,h=item["exported"]
        results["maps"]+=1
        results["mip"+str(item["mip"])]+=1
        results["rgbaBytes"]+=4*w*h
    record(work/"scenery-audit.json",results)
    return results


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    print(verify(parser.parse_args().project))
