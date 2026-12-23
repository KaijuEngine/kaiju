"""Replay full-depth and single-step transport for every Gallery site."""
from pathlib import Path
import runpy
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
SRC = HERE.parents[3]/"src"
TRUTH = HERE.parent/"truth"


def main():
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        for name in ("main.go", "candidate.go", "atlas.go", "reference.go", "floor.go"):
            src = (TRUTH/name).read_text(encoding="utf8")
            if name == "main.go":
                marker = "s.prepare(false)"
                where = src.index(marker, src.index("func main()")) + len(marker)
                src = src[:where]+"\n temporal(&s)\n return\n"+src[where:]
            (root/name).write_text(src, encoding="utf8")
        (root/"motion.go").write_bytes((HERE/"motion.go").read_bytes())
        data = runpy.run_path(str(TRUTH/"truth.py"))["scene"]()
        result = subprocess.run(["go", "run", *root.glob("*.go")], cwd=SRC, input=data, text=True)
        raise SystemExit(result.returncode)


if __name__ == "__main__":
    main()
