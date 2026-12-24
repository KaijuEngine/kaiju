"""Prepare one isolated UE 5.9 game from the verified, unjoined Kaiju project."""
import argparse
import json
from pathlib import Path
import shutil
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "unity"))
import inputs


def display_player(target):
    """Reconstruct U2 without the later pre-tone calibration hooks."""
    module = target / "Source/Gallery"
    def edit(path, first, following=None, replacement=""):
        text = path.read_text(encoding="utf8")
        if text.count(first) != 1:
            raise ValueError(f"changed U2 anchor {first!r}")
        start = text.index(first)
        end = text.index(following, start) if following else start+len(first)
        path.write_text(text[:start]+replacement+text[end:], encoding="utf8")

    cpp = module / "GalleryMode.cpp"
    edit(cpp, '#include "GalleryLinear.h"\n')
    edit(cpp, '        if (FParse::Param(Cmd, TEXT("GalleryLinear")))', '        UGameViewportClient::')
    edit(cpp, '        if (Linear) FlushRenderingCommands();\n')
    edit(cpp, '    if (Linear)\n', '    if (Capture.IsEmpty() || TickNo < 10)')
    edit(module / "GalleryMode.h", '    TSharedPtr<class FGalleryLinear, ESPMode::ThreadSafe> Linear;\n')
    edit(module / "Gallery.Build.cs", ', "Renderer"')
    edit(target / "Config/DefaultEngine.ini", 'r.PSOPrecache.ProxyCreationStrategy=0',
         replacement='r.PSOPrecache.ProxyCreationWhenPSOReady=0')


def prepare(target, source, u2=False):
    if target.exists():
        raise FileExistsError(target)
    data = target / "Content/Inputs"
    manifest = inputs.export(data, source)
    if not manifest["project"]:
        raise ValueError("A saved Gallery is required")
    # Package a deliberately named text file, without a source asset importer.
    (data / "Gallery.json").rename(data / "Gallery.txt")
    for part in ["Config", "Source"]:
        shutil.copytree(HERE / part, target / part,
                        ignore=shutil.ignore_patterns("GalleryLinear.h") if u2 else None)
    if u2:
        display_player(target)
    shutil.copy2(HERE / "Afterlight.uproject", target)
    print(json.dumps(manifest["sections"], indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("target", type=Path)
    parser.add_argument("--gallery", type=Path, required=True)
    parser.add_argument("--u2", action="store_true", help="Reconstruct the SM6 display and timing player")
    args = parser.parse_args()
    prepare(args.target, args.gallery, args.u2)
