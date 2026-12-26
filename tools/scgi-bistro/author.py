"""Import prepared GLBs, verify every native binding and publish editable Studio graphs."""
from pathlib import Path
import argparse
import json
import os
import subprocess
from prepare import load, record

HERE = Path(__file__).resolve().parent
SLOTS = {"DiffuseColor":"baseMap","NormalMap":"normalMap","SpecularColor":"ormMap","EmissiveColor":"emissiveMap"}


class Author:
    def __init__(self, editor, project):
        self.project = project.resolve()
        self.editor = editor.resolve()
        self.content = self.project / "Content"
        self.work = self.project / "Provenance"
        self.source = load(self.work / "source.json")
        self.preset = self.cli("eval",'return kaiju.material.open{preset="pbr"}')["value"]["source"]
        self.cli("eval","return {kaiju.material.library(),kaiju.material.operations()}")

    def cli(self, *args, **params):
        command = [self.editor, *args, "--project", self.project]
        if params:
            command.extend(["--params", json.dumps(params, separators=(",",":"))])
        return json.loads(subprocess.check_output(command,env=dict(os.environ,CGO_ENABLED="0")))

    def files(self):
        path = self.content / ".kaiju.json"
        return load(path).get("files",{}) if path.is_file() else {}

    def import_group(self, group):
        stem = group["stem"]
        name = stem + ".glb"
        files = self.files()
        if name not in files:
            script = 'local a=kaiju.assets local p=a.plan_import(kaiju.params()) return a.import{source=p.source,revision=p.revision}'
            action = self.cli("eval",script,"--allow-save",source="Imports/"+name)["action"]
            assert action["path"]=="Content/"+name
            files = self.files()
        info = files[name]
        parts = info["mesh"]["Submeshes"]
        assert len(parts)==group["count"]
        assert len({p["Material"] for p in parts})==1
        shader_id = parts[0]["Material"]
        filename, = [n for n,cfg in files.items() if cfg["id"]==shader_id]
        file = self.content / filename
        data = load(file)
        maps = {SLOTS[key]:files[path]["id"] for key,path in group["maps"].items()}
        native_file = self.work / (stem+".native.json")
        if not native_file.exists():
            record(native_file, data)
        native = load(native_file)
        assert native["ContentID"]==shader_id
        assert native["Shader"]==("pbr.shader" if "ormMap" in maps else "basic.shader")
        assert set(maps.values())=={t["Texture"] for t in native["Textures"] if t["Texture"]!="blank_square.png"}
        if "Studio" not in data:
            # Seed Studio's own PBR preset so material.open can edit the
            # imported material in place and preserve every submesh link.
            data["Studio"] = self.preset
            record(file,data)
        if not data.get("Program"):
            source = group["mat"]
            factors = source["factors"]
            alpha = factors.get("Opacity",[1])[0]
            mode = "transparent" if alpha<1 else ("masked" if group["masked"] else "opaque")
            result = self.cli("run", HERE/"material.lua", "--allow-save",
                path="Content/"+filename, id=shader_id, name=source["name"], maps=maps,
                opacity=alpha, emission=factors.get("Emissive",[0])[0],
                tint=factors.get("DiffuseColor",[1,1,1]), blend=mode,
                twoSided=mode!="opaque" or "doublesided" in source["name"].lower())
            assert result["action"]["id"] == shader_id
        cooked = load(file)
        assert cooked["Studio"]["pbr"] and cooked["Program"]
        params = {p["id"]:p for p in cooked["Studio"]["document"]["parameters"]}
        assert all(params[k]["asset"]==v for k,v in maps.items())
        assert all(k in params for k in ("roughness","metallic","tint","opacity","occlusion","emissive"))
        return dict(mesh=info["id"], material=shader_id, path=filename)

    def assets(self):
        links = []
        for group in self.source["groups"]:
            print("author",group["stem"],flush=True)
            links.append(self.import_group(group))
        record(self.work / "links.json",links)


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("project", type=Path)
    args=parser.parse_args()
    Author(args.editor,args.project).assets()
