"""Decompress original polygon corners without deduplicating faces."""
import struct
import zlib

import numpy as np
from inspect_source import items, values


def array(f):
    dtype = {b"d": "<f8", b"f": "<f4", b"i": "<i4"}[f.read(1)]
    count, encoding, size = struct.unpack("<III", f.read(12))
    raw = f.read(size)
    return np.frombuffer(zlib.decompress(raw) if encoding else raw, dtype, count)


def geometry(f, model, transform):
    f.seek(model["offset"])
    fields = {}
    for name, n, has_children in items(f):
        if name in ("Vertices", "PolygonVertexIndex"):
            fields[name] = array(f)
        elif name in ("LayerElementUV", "LayerElementMaterial", "LayerElementNormal"):
            layer = values(f, n)[0]
            for field, _, _ in items(f):
                if field in ("Normals", "Materials", "UV", "UVIndex"):
                    fields[field + str(layer)] = array(f)
    corners = fields["PolygonVertexIndex"].reshape(-1, 3).copy()
    assert (corners[:, 2] < 0).all() and (corners[:, :2] >= 0).all()
    corners[:, 2] = ~corners[:, 2]
    m = np.asarray(transform["world"])
    v = fields["Vertices"].reshape(-1, 3) - model.get("pivot", 0)
    assert np.allclose(v[:4], transform["points"], atol=.001)
    v = v @ m[:3, :3].T + m[:3, 3]
    center = (v.max(axis=0) + v.min(axis=0)) * .5
    positions = (v - center)[corners.ravel()]
    normals = unit(fields["Normals0"].reshape(-1, 3) @ np.linalg.inv(m[:3, :3]))
    uvs = []
    for key in ("0","1"):
        uv = fields["UV" + key].reshape(-1, 2)[fields["UVIndex" + key]]
        uv[:, 1] = 1 - uv[:, 1]
        uvs.append(uv)
    corners = np.column_stack((positions, normals, *uvs)).reshape(-1, 3, 10)
    if np.linalg.det(m[:3, :3]) < 0:
        corners = corners[:, ::-1]
    slots = np.broadcast_to(fields["Materials0"], len(corners))
    return center, corners, slots


def unit(v):
    return v / np.maximum(1e-20, np.linalg.norm(v, axis=1, keepdims=True))


def indexed(triangles):
    # Preserve UV seams and hard corner normals. Repeated source faces
    # retain separate index triplets. Accumulate tangents per handedness.
    edge = triangles[:, 1:] - triangles[:, :1]
    e1, e2 = edge[:, 0], edge[:, 1]
    det = e1[:, 6] * e2[:, 7] - e1[:, 7] * e2[:, 6]
    sign = np.where(det < 0, -1, 1)
    t = unit(e1[:, :3] * e2[:, 7:8] - e2[:, :3] * e1[:, 7:8]) * sign[:, None]
    raw = np.column_stack((triangles.reshape(-1, 10), sign.repeat(3))).astype("<f4")
    assert np.isfinite(raw).all()
    v, idx = np.unique(raw.view("V44").ravel(), return_inverse=True)
    v = v.view("<f4").reshape(-1, 11)
    normal = v[:, 3:6]
    tangent = np.zeros_like(normal)
    np.add.at(tangent, idx, t.repeat(3, axis=0))
    tangent -= normal * np.sum(normal * tangent, axis=1)[:, None]
    bad = np.linalg.norm(tangent, axis=1) < 1e-6
    tangent[bad] = np.cross(normal[bad], np.eye(3)[np.argmin(abs(normal[bad]), axis=1)])
    return {"POSITION": v[:, :3], "NORMAL": normal, "TEXCOORD_0": v[:, 6:8],
            "TEXCOORD_1": v[:, 8:10], "TANGENT": np.column_stack((unit(tangent),v[:, 10]))}, idx.astype("<u4")
