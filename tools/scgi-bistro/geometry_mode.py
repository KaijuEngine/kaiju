"""Use ordinary mesh detail in the benchmark. Run before asset import and final build."""
import argparse
import json
from pathlib import Path


def disable(project):
    path = project/"database"/"project.json"
    data = json.loads(path.read_text())
    data["VirtualizedGeometry"]["Enabled"] = False
    path.write_text(json.dumps(data,separators=(",",":")), encoding="utf-8")


if __name__=="__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project",type=Path)
    disable(parser.parse_args().project)
