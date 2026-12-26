"""Use the local signing and packaging toolchain with the Bistro activity."""
from pathlib import Path
import sys

here=Path(__file__).resolve().parent
sys.path.insert(0,str(here.parents[1]/"gi-production/android"))
import build

if __name__=="__main__":
    if sys.argv[1]!="original" or not all(x in sys.argv for x in ("--project","--engine","--reuse-archive")):
        raise SystemExit("Supply the engine, Bistro project and prebuilt archive")
    build.HERE=here
    build.main()
