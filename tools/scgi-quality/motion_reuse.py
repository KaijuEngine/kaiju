"""Build a capture player that reuses a reference PNG only after matching raw RGBA."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

from PIL import Image


def reference(folder, output):
    frames = []
    for i in range(456):
        with Image.open(folder/f"{i:03}.png") as im:
            assert im.size == (2560,1440)
            rgba = im.convert("RGBA")
            assert rgba.getextrema()[3] == (255,255)
            frames.append(hashlib.sha256(rgba.tobytes()).hexdigest())
    with output.open("x") as f:
        json.dump(frames, f)


def build_player(editor, project, out):
    valid = json.loads(subprocess.check_output([editor.resolve(),"validate","--project",project]))
    assert valid["valid"] and valid["editableMaterials"] == valid["materials"]
    out.mkdir()
    (out/"validation.json").write_text(json.dumps(valid,indent=2))
    build = out/"build"
    build.mkdir()
    source = project/"src/gameplay/report.go"
    text = source.read_text().replace('import (','import (\n"crypto/sha256"',1)
    anchor = 'file, err := os.Create(filepath.Join(run.Output, fmt.Sprintf("%03d.png", i)))'
    assert text.count(anchor)==1
    text = text.replace(anchor, r'''if dir:=os.Getenv("SCGI_REFERENCE");dir!="" {
        hashes,err:=os.ReadFile(dir+".rgba.json")
        if err!=nil { panic(err) }
        var frames []string
        if err:=json.Unmarshal(hashes,&frames);err!=nil||len(frames)!=456 {panic("reference manifest")}
        h:=fmt.Sprintf("%x",sha256.Sum256(rgba))
        f,err:=os.OpenFile(filepath.Join(run.Output,"actual.sha256"),os.O_APPEND|os.O_WRONLY|os.O_CREATE,0644)
        if err!=nil { panic(err) }
        if _,err:=fmt.Fprintf(f,"%03d %s\n",i,h);err!=nil {panic(err)}
        if err:=f.Close();err!=nil {panic(err)}
        if h==frames[i] {
            name:=fmt.Sprintf("%03d.png",i)
            if err:=os.Link(filepath.Join(dir,name),filepath.Join(run.Output,name));err!=nil {panic(err)}
            return
        }
    }
    '''+anchor.replace('os.Create(filepath.Join(run.Output, fmt.Sprintf("%03d.png", i)))',
                       'os.OpenFile(filepath.Join(run.Output, fmt.Sprintf("%03d.png", i)),os.O_EXCL|os.O_WRONLY|os.O_CREATE,0644)'))
    overlay = out/"report.go"
    overlay.write_text(text)
    subprocess.run(["gofmt","-w",overlay],check=True)
    config = out/"overlay.json"
    config.write_text(json.dumps({"Replace":{str(source):str(overlay)}}))
    subprocess.run(["go","build","-overlay="+str(config),"-o",build/"game.exe","."],
                   cwd=project/"src",env=dict(os.environ,CGO_ENABLED="0"),check=True)
    os.link(project/"build/game.dat",build/"game.dat")


if __name__=="__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("source", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--editor",type=Path)
    args = p.parse_args()
    if args.editor:
        build_player(args.editor,args.source.resolve(),args.output.resolve())
    else:
        reference(args.source, args.output)
