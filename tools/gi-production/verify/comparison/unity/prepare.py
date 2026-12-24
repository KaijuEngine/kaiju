"""Prepare a new Afterlight comparison project from an installed Unity 6.7 URP template."""
import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import shutil
import subprocess
import sys
import tarfile

HERE = Path(__file__).resolve().parent
URP = "com.unity.render-pipelines.universal"


def prepare(editor, project, gallery):
    if not editor.is_file() or not editor.parent.parent.name.startswith("6000.7."):
        raise ValueError("Supply an installed Unity 6000.7 editor executable")
    manager = editor.parent / "Data/Resources/PackageManager"
    template, = (manager / "ProjectTemplates").glob("com.unity.template.urp-blank-*.tgz")
    package = manager / "BuiltInPackages" / URP / "package.json"
    urp = json.loads(package.read_bytes())
    if urp["name"] != URP:
        raise ValueError("Unexpected pipeline package")
    project.mkdir(parents=True, exist_ok=False)
    # Keep the editor's graphics configuration and renderer assets. Omit
    # generated caches, sample content, IDE packages and tutorial scripts.
    with tarfile.open(template) as archive:
        for entry in archive:
            if not entry.isfile() or not entry.name.startswith("package/ProjectData~/"):
                continue
            name = entry.name.removeprefix("package/ProjectData~/")
            if not name.startswith(("ProjectSettings/", "Assets/Settings/")):
                continue
            if "\\" in name or ":" in name or ".." in PurePosixPath(name).parts:
                raise ValueError("Unexpected template file " + name)
            if not name.endswith((".asset", ".meta")):
                continue
            dest = project / name
            dest.parent.mkdir(exist_ok=True, parents=True)
            with dest.open("xb") as out:
                shutil.copyfileobj(archive.extractfile(entry), out)
    if not (project / "ProjectSettings/GraphicsSettings.asset").is_file():
        raise ValueError("Missing URP graphics configuration")
    (project / "Packages").mkdir()
    (project / "Packages/manifest.json").write_text(json.dumps({
        "dependencies": {URP: urp["version"], "com.unity.modules.imageconversion": "1.0.0",
                         "com.unity.modules.jsonserialize": "1.0.0"}
    }, indent=2), encoding="utf8")
    (project / "ProjectSettings/ProjectVersion.txt").write_text(
        "m_EditorVersion: " + editor.parent.parent.name + "\n", encoding="utf8")
    subprocess.run([sys.executable, "-B", HERE / "inputs.py", project / "Assets/Inputs",
                    "--project", gallery], check=True)
    source = project / "Assets/Afterlight"
    (source / "Editor").mkdir(parents=True)
    for path in HERE.glob("*.cs"):
        folder = source / "Editor" if path.name.endswith("Editor.cs") else source
        shutil.copyfile(path, folder / path.name)
    print(json.dumps(dict(version=editor.parent.parent.name, urp=urp["version"],
                          template=template.name, digest=hashlib.sha256(template.read_bytes()).hexdigest())))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("editor", type=Path)
    ap.add_argument("project", type=Path)
    ap.add_argument("--gallery", type=Path, required=True)
    args = ap.parse_args()
    prepare(args.editor.resolve(), args.project.resolve(), args.gallery.resolve())
