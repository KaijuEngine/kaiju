"""Profile the warmed tour's CPU work with an isolated game source overlay."""
import argparse
import json
from pathlib import Path
import os
import subprocess

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("editor", type=Path)
p.add_argument("project", type=Path)
p.add_argument("out", type=Path)
args = p.parse_args()
source = args.project.resolve()
out = args.out.resolve()
validation = json.loads(subprocess.check_output([args.editor.resolve(),"validate","--project",source]))
assert validation["valid"] and validation["materials"] == validation["editableMaterials"]
out.mkdir()
(out/"preflight.json").write_text(json.dumps(validation,indent=2))
build = out/"build"
build.mkdir()
report = source/"src/gameplay/report.go"
text = report.read_text()
anchor = "g.CaptureGPUTimings(gpu)"
assert text.count(anchor)==1 and text.count("r.save()")==1
edited = text.replace("import (",'import (\n    "runtime/pprof"',1).replace(
    "timed := measure","timed := measure\n    var profile *os.File").replace(
    anchor, """var err error
            profile,err=os.Create(filepath.Join(run.Output,"cpu.pprof"))
            if err!=nil {panic(err)}
            if err=pprof.StartCPUProfile(profile); err!=nil {panic(err)}
            """+anchor).replace("r.save()", """if profile!=nil {
            pprof.StopCPUProfile()
            if err:=profile.Close();err!=nil {panic(err)}
        }
        r.save()""")
(out/"report.go").write_text(edited)
overlay = out/"profile.json"
overlay.write_text(json.dumps({"Replace": {str(report):str(out/"report.go")}}, indent=2))
subprocess.run(["go","build","-overlay="+str(overlay),"-o",build/"game.exe","."],
               cwd=source/"src",env=dict(os.environ,CGO_ENABLED="0"),check=True)
os.link(source/"build/game.dat",build/"game.dat")
print(validation)
