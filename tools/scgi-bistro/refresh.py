"""Rebuild Studio material programs in place while retaining authoring graphs and IDs."""
import argparse
import json
from pathlib import Path
import subprocess
import os


def read(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("editor",type=Path)
    p.add_argument("project",type=Path)
    p.add_argument("--blend",choices=["all","masked","opaque","transparent"],default="masked")
    args=p.parse_args()
    def cli(*command,**params):
        cmd=[args.editor.resolve(),*command,"--project",args.project.resolve()]
        if params:
            cmd.extend(["--params",json.dumps(params)])
        return json.loads(subprocess.check_output(cmd,env=dict(os.environ,CGO_ENABLED="0")))
    assert cli("validate")["valid"]
    n=0
    for file in sorted((args.project/"Content").glob("*.material")):
        data=read(file)
        if args.blend!="all" and data["Studio"]["blend"]!=args.blend:
            continue
        script='local p=kaiju.params() local m=kaiju.material local d=m.open{path=p.path} assert(d.id==p.id and m.validate{}.valid) m.save{revision=d.revision} return d.id'
        result=cli("eval",script,"--allow-save",path="Content/"+file.name,id=data["ContentID"])
        saved=read(file)
        assert result["action"]["id"]==data["ContentID"]==saved["ContentID"]
        assert saved["Studio"]==data["Studio"] and saved["Textures"]==data["Textures"]
        print(file.name,"program changed" if saved["Program"]!=data["Program"] else "unchanged",flush=True)
        n+=1
    assert n, "No matching materials"
    report=cli("validate")
    assert report["valid"] and report["editableMaterials"]==report["materials"]
    print(n,"refreshed",report)


if __name__=="__main__":
    main()
