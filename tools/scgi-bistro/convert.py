"""Convert an original ORCA material and its FBX primitive groups into a reimportable GLB."""
from io import BytesIO
import json
from pathlib import Path
import struct
from zipfile import ZipFile

import numpy as np
from PIL import Image

from geometry import indexed


class Textures:
    def __init__(self, archive, cap=None):
        self.archive = ZipFile(archive)
        self.paths = {Path(p).name.casefold(): p for p in self.archive.namelist()}
        self.cap = cap
        self.manifest = {}

    def surface(self, src):
        data = self.archive.read(src)
        assert data[:4] == b"DDS " and data[84:88] in (b"DXT1", b"DXT5", b"ATI2")
        height, width = struct.unpack_from("<II", data, 12)
        levels, = struct.unpack_from("<I", data, 28)
        entry = dict(source=src, original=[width, height], mip=0)
        self.manifest[src] = entry
        offset = 128
        block = 8 if data[84:88] == b"DXT1" else 16
        while self.cap and max(width,height) > self.cap:
            offset += ((width+3)//4) * ((height+3)//4) * block
            width, height = max(1,width//2), max(1,height//2)
            entry["mip"] += 1
        entry["exported"] = [width,height]
        if offset == 128:
            return data
        assert levels > entry["mip"]
        # Read the archive's existing compressed mip, preserving alpha and detail.
        header = bytearray(data[:128])
        size = ((width+3)//4) * ((height+3)//4) * block
        struct.pack_into("<III", header, 12, height, width, size)
        struct.pack_into("<I", header, 28, 1)
        return header + data[offset:offset+size]

    def png(self, name, output):
        src = self.paths[name.casefold()]
        path = output / (Path(src).stem + ".png")
        if src not in self.manifest:
            # Source BC5 stores only XY. Reconstruct unit Z and put the
            # DirectX green channel in the glTF tangent convention.
            with Image.open(BytesIO(self.surface(src))) as img:
                if "_normal." in name.casefold():
                    raw = np.asarray(img).copy()
                    raw[:, :, 1] = 255 - raw[:, :, 1]
                    xy = raw[:, :, :2].astype(np.float32) / 127.5 - 1.
                    z = np.sqrt(np.clip(1 - np.sum(xy * xy, axis=2), 0, 1))
                    raw[:, :, 2] = np.rint(127.5 * (z + 1))
                    img = Image.fromarray(raw)
                img.save(path, compress_level=2)
        return path.name


class Model:
    def __init__(self, source, textures, output):
        self.bin = bytearray()
        self.doc = dict(asset=dict(version="2.0", generator="Kaiju Bistro"), scene=0,
                        scenes=[dict(nodes=[])], nodes=[], meshes=[], materials=[],
                        accessors=[], bufferViews=[], buffers=[], images=[], textures=[])
        self.maps = {}
        for key, name in source["textures"].items():
            i = len(self.maps)
            self.maps[key] = textures.png(name, output)
            self.doc["images"].append(dict(uri=self.maps[key]))
            self.doc["textures"].append(dict(source=i))
        def ref(key):
            return dict(index=list(self.maps).index(key))
        factors = source["factors"]
        alpha = factors.get("Opacity", [1])[0]
        base = factors.get("DiffuseColor", [1,1,1]) + [alpha]
        pbr = dict(baseColorTexture=ref("DiffuseColor"), baseColorFactor=base)
        surface = dict(name=source["name"], pbrMetallicRoughness=pbr, normalTexture=ref("NormalMap"))
        if "SpecularColor" in self.maps:
            pbr["metallicRoughnessTexture"] = ref("SpecularColor")
            surface["occlusionTexture"] = ref("SpecularColor")
        else:
            pbr["metallicFactor"] = 0
        if "EmissiveColor" in self.maps:
            surface.update(emissiveTexture=ref("EmissiveColor"), emissiveFactor=factors["Emissive"])
        with Image.open(output / self.maps["DiffuseColor"]) as im:
            self.masked = "A" in im.getbands() and im.getextrema()[3][0] < 255
        if alpha < 1:
            surface.update(alphaMode="BLEND", doubleSided=True)
        elif self.masked:
            surface.update(alphaMode="MASK", alphaCutoff=.5, doubleSided=True)
        self.doc["materials"].append(surface)

    def add(self, name, triangles):
        attributes, indices = indexed(triangles)
        streams = {key: self.accessor(key, data) for key,data in attributes.items()}
        primitive = dict(attributes=streams, indices=self.accessor("indices",indices), material=0)
        i = len(self.doc["meshes"])
        self.doc["meshes"].append(dict(name=name, primitives=[primitive]))
        self.doc["nodes"].append(dict(name=name,mesh=i))
        self.doc["scenes"][0]["nodes"].append(i)

    def accessor(self, key, data):
        i = len(self.doc["accessors"])
        indices = key=="indices"
        self.doc["bufferViews"].append(dict(buffer=0, byteLength=data.nbytes, byteOffset=len(self.bin),
                                             target=34963 if indices else 34962))
        self.bin.extend(data.tobytes())
        info = dict(bufferView=i,componentType=5125 if indices else 5126,
                    count=len(data),type="SCALAR" if indices else "VEC"+str(data.shape[1]))
        if key=="POSITION":
            info.update(min=data.min(axis=0).tolist(),max=data.max(axis=0).tolist())
        self.doc["accessors"].append(info)
        return i

    def save(self, path):
        self.doc["buffers"] = [dict(byteLength=len(self.bin))]
        meta = json.dumps(self.doc, separators=(",",":")).encode()
        meta += b" " * (-len(meta) % 4)
        with path.open("wb") as f:
            f.write(struct.pack("<4sIII4s",b"glTF",2,len(meta)+len(self.bin)+28,len(meta),b"JSON"))
            f.write(meta)
            f.write(struct.pack("<I4s",len(self.bin),b"BIN\0"))
            f.write(self.bin)
