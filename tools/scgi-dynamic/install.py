"""Attach M2 behavior to an isolated M1 project copy after Studio conversion."""
from pathlib import Path
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
BASE = HERE.parent / "scgi-doorway" / "gameplay"


def install(root):
    src = root / "src"
    dest = src / "gameplay"
    route = (BASE / "route.go").read_text(encoding="utf-8")
    observer = 'if run.Action != "interactive" {\n\t\tobserve(ctx.Host, v, s)\n\t}'
    assert observer in route
    (dest / "route.go").write_text(route.replace(observer, ""), encoding="utf-8")
    report = (BASE / "report.go").read_text(encoding="utf-8")
    edits = {
        "const frames = 120": "",
        "type sample struct {": """type sample struct {
    pose
    Stats rendering.SurfaceGIStats""",
        "settings rendering.SurfaceGISettings) {": """settings rendering.SurfaceGISettings, first uint64, hold int, timeline []pose) {
    frames := len(phases)*hold""",
        "timed := measure || run.FullShadows": "timed := measure",
        "index == 42": "index%hold == hold-1",
        "s := sample{Frame:": """if f.ID < first || f.ID-first >= uint64(len(timeline)) {panic("replay exceeded capture buffer")}
                s := sample{pose:timeline[f.ID-first], Stats:stats, Frame:""",
    }
    for pattern, replacement in edits.items():
        assert report.count(pattern) == 1, pattern
        report = report.replace(pattern, replacement)
    (dest / "report.go").write_text(report, encoding="utf-8")
    shutil.copyfile(HERE / "sequence.go.txt", dest / "sequence.go")
    game_host = src / "game_host" / "game_host.go"
    bootstrap = game_host.read_text(encoding="utf-8")
    if '"game/gameplay"' not in bootstrap:
        bootstrap = bootstrap.replace('import (', 'import (\n\t"game/gameplay"')
        key = "mainStage stages.LoadResult) {"
        assert key in bootstrap
        bootstrap = bootstrap.replace(key, key + '\n\tgameplay.Connect(mainStage)')
        game_host.write_text(bootstrap, encoding="utf-8")
    subprocess.run(["gofmt", "-w", dest, game_host], check=True)


if __name__ == "__main__":
    install(Path(sys.argv[1]))
