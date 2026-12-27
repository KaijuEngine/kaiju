import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent


class CacheTests(unittest.TestCase):
    def read_defaults(self, value):
        env = os.environ.copy()
        if value is None:
            env.pop("KAIJU_ENGINE_CACHE", None)
        else:
            env["KAIJU_ENGINE_CACHE"] = value
        code = ("from kaiju_cache import CACHE_ROOT; from filtered import GAME; "
                "print(CACHE_ROOT); print(GAME)")
        result = subprocess.check_output([sys.executable, "-B", "-c", code],
                                         cwd=HERE, env=env, text=True)
        return list(map(Path, result.splitlines()))

    def test_legacy_defaults(self):
        root = HERE.parents[1] / ".cache"
        for value in (None, ""):
            self.assertEqual(self.read_defaults(value), [root, root / "gi-filtered-game"])

    def test_external_cache(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve() / "cache with spaces"
            self.assertEqual(self.read_defaults(str(root)), [root, root / "gi-filtered-game"])
            self.assertFalse(root.exists())
