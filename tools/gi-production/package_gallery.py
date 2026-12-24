"""Bundle a measured Windows Gallery and launchers without changing its files."""
import argparse
import hashlib
from pathlib import Path
import zipfile


def package(project, target):
    if not (project / "src/gameplay/door.go").is_file():
        raise ValueError("Choose a Gallery authored with --door")
    files = {name: (project / "build" / name).read_bytes() for name in ("game.exe", "game.dat")}
    guide = [
        "Afterlight Gallery | Windows Vulkan | Experimental diffuse GI",
        "",
        "Extract all files. Start tour-shared.cmd for the moving lamp and camera.",
        "Choose door-shared.cmd for the opening and closing partition.",
        "Each route has matching off and indirect-only controls.",
        "Space toggles manual motion. W/S walk, A/D turn, V changes rooms.",
        "L switches the lamp on the tour. Close the game before changing modes.",
        "",
        "The first opening can stall while lighting is built. Playback speed",
        "does not establish sustained performance. See the qualification report.",
        "",
    ]
    for name, data in files.items():
        guide.append(f"{hashlib.sha256(data).hexdigest()}  {name}")
    files["README.txt"] = ("\r\n".join(guide) + "\r\n").encode("ascii")
    for route, sampler in (("tour", "temporal16"), ("door", "orders16")):
        for mode in ("off", "shared", "shared-indirect"):
            commands = [
                "@echo off", "setlocal", 'cd /d "%~dp0"',
                "set AFTERLIGHT_MEASURE=", "set AFTERLIGHT_CAPTURE=", "set AFTERLIGHT_SUSTAIN=",
                "set AFTERLIGHT_DIGESTS=", "set AFTERLIGHT_RESOLUTION=1280x720",
                "set AFTERLIGHT_RECEIVER=adaptive", f"set AFTERLIGHT_SAMPLER={sampler}",
                f"set AFTERLIGHT_ROUTE={route}", f"set AFTERLIGHT_MODE={mode}", "game.exe",
            ]
            files[f"{route}-{mode}.cmd"] = ("\r\n".join(commands) + "\r\n").encode("ascii")
    with zipfile.ZipFile(target, "x", compression=zipfile.ZIP_DEFLATED) as out:
        for name, data in files.items():
            out.writestr(name, data)
    with zipfile.ZipFile(target) as check:
        for name, data in files.items():
            if check.read(name) != data:
                raise ValueError(f"Archive mismatch for {name}")
    print(target, hashlib.sha256(target.read_bytes()).hexdigest())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("target", type=Path)
    args = parser.parse_args()
    package(args.project, args.target)
