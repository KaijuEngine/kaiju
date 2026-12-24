"""Private 168-direction contact solver over the constrained U5 receiver charts."""
import argparse
import json
from pathlib import Path
import runpy
import struct
import subprocess
import tempfile

import contacts
import continuous
import cuts
import localmesh as lm
from localmesh_origins import origins
from localmesh_score import response
import walks as w
from walks import np, require
import walks_score

ROOT = w.GAME.parents[1]/"src"
INC = ROOT/"rendering/gi/incident"


def build_rows(scene, charts, opened, folder, finite=False, joint=False):
    table = lm.directory(charts)
    geom = cuts.boxes(scene, opened, True)
    rows = [(-1, 0., 0., 0.)]*6228
    for m in charts.values():
        for slot in range(m.base, m.base+m.stats["original"]):
            rows[slot] = (-2, 0., 0., 0.)
    for face, m in charts.items():
        uv = origins(m, local=finite)
        for slot, p in zip(m.slots, uv, strict=True):
            require(rows[slot][0] == -2, "slot not available")
            v = np.zeros(3, dtype=np.float32)
            v[m.axis] = float(geom[m.owner][m.side][m.axis])
            v[[(m.axis+1)%3, (m.axis+2)%3]] = p
            rows[slot] = face, *v
    n = sum(row[0] != -2 for row in rows)
    require(n*168 <= 1 << 20 and len(table) <= 65536, "site or table bound")
    name = str(opened).lower()
    (folder/(name+".bin")).write_bytes(table)
    routing = b"".join(struct.pack("<hfff", *row) for row in rows)
    (folder/(name+".rows")).write_bytes(routing)
    if joint:
        import local_joint
        pairs = b"".join(struct.pack("<HH", *pair) for pair in local_joint.pairs(charts))
        sdk = runpy.run_path(str(w.GAME/"local_incident.py"))
        packed, size = sdk["joint_uv"](table, routing, pairs)
        (folder/(name+".pairs")).write_bytes(pairs)
        print(name, "joint payload", sdk["joint_digest"](table, routing, pairs), "packed uv", len(packed),
              "pairs", len(pairs)//4, "bytes including key and publication", size, flush=True)
    print(name, "sites", n, "bytes", len(table), "sha", w.digest(table), flush=True)


def make_charts(scene, field, opened, medial, snap, flip, finite, joint):
    if joint:
        import local_joint
        require(medial and snap and flip and finite, "Joint charts require the finite-edge control")
        return local_joint.charts(scene, field, opened)
    return lm.charts(scene, field, opened, True, medial=medial, snap=snap, flip=flip)


def geometry_key(scene, field, opened):
    import base64
    import hashlib
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    layout = np.argsort([order.index(o["finish"]) for o in scene["objects"]], kind="stable")
    points = []
    for index in layout:
        obj = scene["objects"][index]
        center = np.asarray(obj["position"], np.float32)
        if opened and obj["name"] == "Partition":
            center[1] += 10
        vertices = np.asarray([v["p"] for v in obj["vertices"]], np.float32)+center
        points.extend(vertices[obj["indices"]])
    raw = np.asarray(points, dtype="<f4")
    levels = base64.b64decode(field["Levels"])
    require(raw.shape == (828, 3) and len(levels) == 276, "invalid packed geometry")
    return hashlib.sha256(raw.tobytes()+levels).digest()


def display_assets(directory, scene, field, opened):
    import local_display
    sdk = runpy.run_path(str(w.GAME/"local_incident.py"))
    charts = local_display.charts(scene, field, opened)
    name = str(opened).lower()
    table, routing = [(directory/f"{name}.{ext}").read_bytes() for ext in ("bin", "rows")]
    display = lm.directory(charts)
    records = b"".join(struct.pack("<5Hff", *row) for row in charts.rows)
    patch = sdk["display_patch"](table, display)
    uv, base = sdk["joint_uv"](table, routing, None)
    for ext, data in (("map", records), ("display", display), ("patch", patch)):
        (directory/f"{name}.{ext}").write_bytes(data)
    print(name, "display payload", sdk["joint_digest"](display, patch, records),
          "table", len(display), "sha", w.digest(display), "transport uv", len(uv), "patch", len(patch),
          "map", len(records), "charged", base+len(patch)+len(records)+16, flush=True)
    sdk["display_payload"](directory, name)
    return charts


def assets(directory, snap=False, flip=False, finite=False, joint=False, display_joint=False):
    """Only bounds, lookup indices, displaced site positions and an exact geometry identity."""
    scene, fields = lm.inputs()
    require(not display_joint or finite and not joint, "display joints require finite transport alone")
    directory.mkdir(exist_ok=False, parents=True)
    for opened, key in [(False, 1010), (True, 1041)]:
        charts = make_charts(scene, fields[key], opened, True, snap, flip, finite, joint)
        build_rows(scene, charts, opened, directory, finite, joint)
        digest = geometry_key(scene, fields[key], opened)
        (directory/(str(opened).lower()+".key")).write_bytes(digest)
        if display_joint:
            display_assets(directory, scene, fields[key], opened)


def overlay(folder, joint=False, display_joint=False):
    code = (w.HERE/"localfield.go.txt").read_text(encoding="utf8")
    if not display_joint:
        code = code[:code.index("// BEGIN DISPLAY CHECK")] + code.split("// END DISPLAY CHECK")[1]
    block = code[code.index("// BEGIN JOINT INPUT"):code.index("// END JOINT INPUT")+len("// END JOINT INPUT")]
    if joint or display_joint:
        sdk = (w.GAME/"testdata/local_incident.go.txt").read_text(encoding="utf8")
        if display_joint:
            helper = sdk[sdk.index("// DISPLAY PUBLICATION"):]
            code = code[:code.index("before := len(f.seams)")] + """
            return f.bindDisplay(jointPairs, origins, originalOffsets,
                func(slot int) int {return int(sourceRows[slot].face)}, blockedSegment, sample)
            }
            """ + code[code.index("// BEGIN DISPLAY CHECK"):]
        else:
            helper = sdk[sdk.index("// JOINT HELPERS"):sdk.index("// SDK JOINT DECODER")]
        code = code.replace("import (", 'import (\n"crypto/sha256"\n"errors"') + "\n" + helper
    else:
        code = code.replace(block, "")
    (folder/"localfield.go").write_text(code, encoding="utf8")
    paths = {str(INC/"localfield.go"): str(folder/"localfield.go")}
    def edit(name, pairs):
        s = (INC/name).read_text()
        for a, b in pairs:
            require(s.count(a) == 1, a)
            s = s.replace(a, b)
        (folder/name).write_text(s)
        paths[str(INC/name)] = str(folder/name)
    changes = [
        ("center, err := sceneCenter(faces)", """if size!=len(sourceRows) || len(faces)!=276 {panic("unexpected layout")}
        originalOffsets=offsets
        center, err := sceneCenter(faces)"""),
        ("var invalid atomic.Bool", """localGeometry(verts)
        var invalid atomic.Bool"""),
        ("index := int(f.counts[site])", """point,ok=localPosition(q,point,h.Prim,h.U,h.V)
        if !ok && strict {
            point,ok=localRetry(verts, origin,d,&h)
            if ok && (f.surfaces[h.Prim].normal.Dot(d)>=0 || target>=0 && int(h.Prim)!=target && int(h.Prim)!=patches[target].other) {ok=false}
        }
        if !ok {return true}
        index := int(f.counts[site])"""),
        ("seed := face*gi.Stride(n) + local", """seed := face*gi.Stride(n) + local
            if corrected {seed=originalSeed}"""),
        ("origins[site] = origin", """row:=sourceRows[originalOffsets[face]+local]
            if row.face == -2 {continue}
            originalSeed:=face*gi.Stride(n)+local
            face,s,tangent,bitangent:=face,s,tangent,bitangent
            if row.face>=0 {
                face=int(row.face)
                s=f.surfaces[face]
                tangent=s.normal.Orthogonal().Normal()
                bitangent=s.normal.Cross(tangent)
                origin=row.point.Add(s.lift)
            }
            origins[site] = origin""")]
    if joint or display_joint:
        end = "f.buildPadding(faces, levels, offsets)\n\t}"
        changes.append((end, end + """
        if err:=f.localJoints(faces,levels,origins,sample);err!=nil{return nil,err}"""))
    if display_joint:
        changes.extend(runpy.run_path(str(w.GAME/"local_incident.py"))["display_hooks"]())
    edit("field.go", changes)
    edit("padding.go", [("if dx, dy, ok := paddingNeighbor", """if current.offset(id)!=0 {continue}
                    if dx, dy, ok := paddingNeighbor""")])
    edit("seams.go", [("n := int(levels[a])", """if current.offset(a)!=0 || current.offset(b)!=0 {continue}
        n := int(levels[a])""")])
    edit("propagation.go", [("a := face.P[0].Subtract(f.center)", """if o:=current.offset(int(h.face));o!=0 {return f.localTap(h,o)}
    a := face.P[0].Subtract(f.center)""")])
    target = folder/"overlay.json"
    target.write_text(json.dumps(dict(Replace=paths)))
    return target


def export(folder, out, initial, strict, joint=False, display_joint=False):
    files = []
    for name in ("main.go", "candidate.go", "atlas.go", "reference.go", "floor.go"):
        src = (contacts.TRUTH/name).read_text(encoding="utf8")
        if name == "main.go":
            marker = "s.prepare(false)"
            where = src.index(marker, src.index("func main()"))+len(marker)
            src = src[:where]+"\n exportContacts(&s)\n return\n"+src[where:]
        (folder/name).write_text(src, encoding="utf8")
        files.append(folder/name)
    code = (w.HERE/"contacts.go.txt").read_text().replace("import (", 'import (\n"fmt"\n"path/filepath"\n"time"')
    code = code.replace("f, err := incident.NewGuidedPropagation", """
        read:=func(ext string) []byte {
            data,err:=os.ReadFile(filepath.Join(os.Args[1],fmt.Sprint(open)+ext))
            if err!=nil {panic(err)}
            return data
        }
        incident.LocalInput(read(".bin"), read(".rows"),os.Args[2]!="initial",os.Args[2]=="strict")
        start:=time.Now()
        f, err := incident.NewGuidedPropagation""").replace("for tick := 1;", """
        fmt.Fprintln(os.Stderr,"build ns",time.Since(start).Nanoseconds())
        incident.LocalResult(f)
        for tick := 1;""")
    if strict:
        code = code.replace("for tick := 1;", """
            incident.LocalInput(read(".bin"), read(".rows"),true,true)
            control,err:=incident.NewGuidedPropagation(faces,levels,168,materialAt,.35,16)
            if err!=nil {panic(err)}
            incident.LocalResult(control)
            var worst,sum float64
            for tick := 1;""").replace("key := tick", """
            full,_,err:=control.Update(lamps)
            if err!=nil {panic(err)}
            var errSum, total float64
            for j,v:=range full {
                for k,x:=range v {
                    delta:=float64(x-values[j][k])
                    errSum+=max(delta,-delta)
                    total+=float64(x)
                }
            }
            if total==0 && errSum!=0 {panic("dark residue")}
            if total>0 {sum+=errSum/total; worst=max(worst,errSum/total)}
            if tick==372 || open {fmt.Fprintln(os.Stderr,"temporal mean,worst",sum/float64(tick),worst)}
            key := tick""")
    if joint or display_joint:
        sdk = runpy.run_path(str(w.GAME/"local_incident.py"))
        validate = sdk["display_payload" if display_joint else "joint_payload"]
        for state in ("false", "true"):
            validate(folder, state)
        require(code.count("incident.LocalInput(") == 2, "missing joint control field")
        code = code.replace("incident.LocalInput(", """incident.LocalJoinInput(read(".key"),read(".pairs"))
            incident.LocalInput(""")
        require(code.count("var errSum, total float64") == 1, "missing joint publication check")
        code = code.replace("var errSum, total float64", """incident.LocalCheckJoints(f,len(lamps)==0)
            incident.LocalCheckJoints(control,len(lamps)==0)
            var errSum, total float64""")
        if display_joint:
            code = code.replace('read(".pairs")', 'read(".map")').replace("LocalCheckJoints", "LocalCheckDisplay")
    files.append(folder/"local.go")
    files[-1].write_text(code)
    data = runpy.run_path(str(contacts.TRUTH/"truth.py"))["scene"]()
    cmd = ["go", "run", "-overlay", overlay(folder, joint, display_joint), *files, folder,
           "initial" if initial else "strict" if strict else "corrected"]
    result = subprocess.run(cmd, cwd=ROOT, input=data, stdout=subprocess.PIPE, text=True, check=True)
    out.write_text(result.stdout, encoding="utf8")


def check_display(meshes, computed, report=True):
    import zipfile
    path = w.P1/"resume-finite.zip"
    require(w.digest(path.read_bytes()) == "1620f79ab134f89da5db39539cd0fb8e573e7526b9824a94e371890521234e88",
            "changed finite control")
    with zipfile.ZipFile(path) as z:
        old = {r["Key"]: r for r in map(json.loads, z.read("gi-localfinite.jsonl").splitlines())}
    require(set(old) == set(computed), "wrong finite pose set")
    for key, raw in old.items():
        before, after = [np.asarray(r["Light"], dtype="<f4") for r in (raw, computed[key])]
        require(before.shape == after.shape == (6228, 3) and np.isfinite(after).all() and after.min() >= 0
                and raw["Levels"] == computed[key]["Levels"], "invalid display field")
        expected = before.copy()
        changed = set()
        display = meshes[key == 1041]
        for face, chart in display.original.items():
            if face not in display.transport:
                for ids in chart.aliases:
                    require(all(np.array_equal(before[i], before[ids[0]]) for i in ids),
                            f"unresolved regular diagonal at {key}")
        for dst, a, b, c, d, t, u in display.rows:
            require(dst not in changed and not before[dst].any(), "non-dormant destination")
            changed.add(dst)
            t, u = np.float32(t), np.float32(u)
            def at(i, j, f):
                return before[i]*(np.float32(1)-f)+before[j]*f
            expected[dst] = (at(a,b,t)+at(c,d,u))*np.float32(.5)
        require(expected.tobytes() == after.tobytes(), f"unexpected display changes at {key}")
    if report:
        print("PASS finite publication, all 6228 RGB triples including dormant slots at", len(old), "poses")


def run(args):
    scene, fields = lm.inputs()
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    layout = np.argsort([order.index(o["finish"]) for o in scene["objects"]], kind="stable")
    meshes, charts = {}, {}
    with tempfile.TemporaryDirectory(dir=w.HERE) as temp:
        folder = Path(temp)
        for opened, key in [(False, 1010), (True, 1041)]:
            meshes[opened] = make_charts(scene, fields[key], opened, args.medial, args.snap, args.flip,
                                         args.finite, args.joint)
            charts[opened] = continuous.Chart(scene, layout, fields[key], opened)
            build_rows(scene, meshes[opened], opened, folder, args.finite, args.joint)
            if args.joint or args.display_joint:
                state = str(opened).lower()
                (folder/(state+".key")).write_bytes(geometry_key(scene, fields[key], opened))
                if args.joint:
                    runpy.run_path(str(w.GAME/"local_incident.py"))["joint_payload"](folder, state)
                else:
                    meshes[opened] = display_assets(folder, scene, fields[key], opened)
        poses, keys = w.prepare(folder)
        if not args.replay:
            require(not args.dest.exists(), "use a new path")
            export(folder, args.dest, args.initial, args.strict, args.joint, args.display_joint)
    computed = {row["Key"]: row for row in map(json.loads, args.dest.read_bytes().splitlines())}
    require(computed.keys() == fields.keys(), "missing pose")
    if args.display_joint:
        check_display(meshes, computed)
    names = np.array([m["name"] for m in scene["objects"]])
    totals = {}
    with np.load(w.REFERENCE, allow_pickle=False) as saved:
        for view, key in keys.items():
            ids, obj, _, power, text = poses[key]
            samples = np.array([s.split() for s in text.splitlines()[25:]], float)
            points, axis, sign = samples[:, 4:], samples[:, 2].astype(int), samples[:, 3]
            opened = key == 1041
            chart = charts[opened]
            def shade(field):
                return continuous.shade(scene, layout, chart, field, view, obj, axis, sign, points)[0][0] @ w.Y
            old, new = shade(fields[key]), shade(computed[key])
            require(computed[key]["Levels"] == fields[key]["Levels"], "levels changed")
            light = np.asarray(computed[key]["Light"])
            if args.joint:
                import local_joint
                require(light.shape == (6228, 3) and np.isfinite(light).all() and light.min() >= 0
                        and all(np.array_equal(light[a], light[b]) for a, b in local_joint.pairs(meshes[opened])),
                        f"unjoined published samples at {view}")
            scale = response(scene, view, obj, axis, sign, points)*.96
            palette = {m["name"]: np.array(m["tint"]) for m in scene["finishes"]}
            faces = np.argsort(layout)[obj]*12+axis*4+2*(sign > 0)
            for j, face in enumerate(faces):
                if face not in meshes[opened]:
                    continue
                m = meshes[opened][face]
                uv = (points[j]-chart.center)[[(axis[j]+1)%3, (axis[j]+2)%3]]
                hit = m.locate(uv)
                require(hit is not None, f"uncovered {view} {j} {m.name}")
                cell, weights = hit
                incident = np.asarray(weights) @ light[[m.slots[i] for i in cell]]
                new[j] = (scale[j]*incident*palette[scene["objects"][obj[j]]["finish"]]) @ w.Y
            if not power or key == 1010:
                require(not old.any() and not new.any(), "unexpected dark energy")
                continue
            cells = w.cell(ids)
            refs, _, batches = walks_score.read_arrays(saved, key, ids, power)
            good = np.array([not walks_score.precision(batches[c], (cells == c).sum(), 2)["excluded"]
                             for c in range(15)])[cells]
            groups = {view[0]: good}
            if view == ("door", 41):
                groups["floor"] = (names[obj] == "VaultFloor") & (cells == 12)
            if view == ("tour", 221):
                groups["west"] = (names[obj] == "West") & (points[:, 2] > 4.4)
            for label, mask in groups.items():
                totals.setdefault(label, []).append(np.vstack([refs[:, 2] @ w.Y, old, new])[:, mask])
    for name, rows in totals.items():
        values = np.concatenate(rows, axis=1)
        truth, arms = values[0], values[1:]
        print(name, len(truth), "old / new", "error", abs(arms-truth).sum(axis=1)/truth.sum(),
              "energy", arms.sum(axis=1)/truth.sum())


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("dest", type=Path)
    cli.add_argument("--strict", action="store_true")
    cli.add_argument("--initial", action="store_true")
    cli.add_argument("--medial", action="store_true")
    cli.add_argument("--replay", action="store_true")
    cli.add_argument("--finite", action="store_true")
    cli.add_argument("--joint", action="store_true")
    cli.add_argument("--display-joint", action="store_true")
    cli.add_argument("--flip", action="store_true")
    cli.add_argument("--snap", action="store_true")
    args = cli.parse_args()
    if (args.joint or args.display_joint) and (not args.finite or not args.strict or args.joint and args.display_joint):
        cli.error("Use only one joint mode with --finite and --strict")
    if args.finite and not args.flip:
        cli.error("Use --finite with --flip")
    if args.flip and not args.snap:
        cli.error("Use --flip with --snap")
    if args.snap and not args.medial or args.strict and args.initial:
        cli.error("Use --snap only with --medial and choose one hit policy")
    run(args)
