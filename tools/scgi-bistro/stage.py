"""Build editable Stage content from a completed source manifest without adding gameplay."""
from pathlib import Path
import argparse
import json

from author import Author, load, record


def rows(source, links):
    for name, obj in source["objects"].items():
        slots = sorted(obj["slots"].items(), key=lambda p:int(p[0]))
        parts = []
        for slot, part in slots:
            group = part["group"]
            binding = links[group]
            title = source["groups"][group]["mat"]["name"]
            label = name if len(slots) == 1 else f"{name} [{int(slot)+1}] {title}"
            parts.append((label,binding["mesh"]+"#mesh="+part["node"],binding["material"]))
        yield name, obj["center"], parts


def lua(value):
    if isinstance(value, (list,tuple)):
        return "{" + ",".join(lua(v) for v in value) + "}"
    return json.dumps(value, ensure_ascii=False, allow_nan=False)


def populate(author, batch):
    title = "Bistro"+author.source["scene"]
    bindings = load(author.work / "links.json")
    data = list(rows(author.source,bindings))
    completed = author.work/"placed.json"
    done = load(completed) if completed.exists() else dict(objects=0,entities=0)
    assert not done["objects"] or author.cli("validate")["valid"]
    if not done["objects"]:
        assert not (author.content/(title+".stage")).exists()
    for start in range(done["objects"],len(data),batch):
        chunk = data[start:start+batch]
        prior=done["entities"]
        expected=prior + sum(len(parts)+(len(parts)>1) for _,_,parts in chunk)
        template = (Path(__file__).parent/"place.lua").read_text()
        script = author.work / f"place-{start:04}.lua"
        script.write_text("local rows="+lua(chunk)+"\n"+template,encoding="utf-8")
        extra = ["--stage",title] if start else []
        result = author.cli("run",script,"--allow-save",*extra,title=title,prior=prior,expected=expected)
        summary = result["value"]
        assert summary["count"]==expected
        done = dict(objects=start+len(chunk),entities=expected)
        record(completed,done)
        print(title,summary,flush=True)
    report=author.cli("validate")
    record(author.work / "scenery-validation.json",report)
    assert report["valid"] and report["entities"] == done["entities"]
    assert report["editableMaterials"] == report["materials"] == len(bindings)
    print(report,flush=True)


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("editor",type=Path)
    p.add_argument("project",type=Path)
    p.add_argument("--batch",type=int,default=120)
    args=p.parse_args()
    populate(Author(args.editor,args.project),args.batch)
