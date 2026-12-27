"""Shared defaults for Kaiju's standalone GI tools. Importing creates no files."""
import os
from pathlib import Path

DEFAULT_CACHE_ROOT = Path(__file__).resolve().parents[2] / ".cache"
CACHE_ROOT = Path(os.environ.get("KAIJU_ENGINE_CACHE") or DEFAULT_CACHE_ROOT).resolve()
