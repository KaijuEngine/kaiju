"""Shared choices for the Afterlight builder and device runners."""
import os


BASE_PACKAGE = "org.kaiju.afterlight"
PACKAGE = BASE_PACKAGE + (".research" if os.environ.get("AFTERLIGHT_SIDE_BY_SIDE") == "1" else "")


def build_tools(sdk):
    pinned = sdk / "build-tools/36.0.0"
    return pinned if pinned.is_dir() else sdk / "build-tools/36.1.0"
