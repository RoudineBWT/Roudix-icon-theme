#!/usr/bin/env python3
"""Icônes converties de Tela / Papirus : retire le disque ou carré de fond d'origine (« icône dans l'icône »),
agrandit le glyphe et le repasse dans les oranges clairs, comme les tuiles des logos de marques.

Une icône n'est modifiée que si un fond est détecté sans ambiguïté ; les autres restent telles quelles.
Idempotent. Dépendances : lxml, cairosvg, pillow.  Usage : unplate_imported.py [racine] [--dry-run]
"""
import colorsys, copy, io, os, re, sys
from multiprocessing import Pool

import cairosvg
from lxml import etree
from PIL import Image, ImageChops

NS = "http://www.w3.org/2000/svg"
SHAPES = {"path", "rect", "circle", "ellipse", "polygon", "polyline", "line", "use", "g", "text", "image"}
RAMPS = {"Roudix": ((0xe0, 0x66, 0x1a), (0xff, 0xa2, 0x55), (0xff, 0xf1, 0xdc)),
         "Roudix-Light": ((0xb8, 0x4e, 0x0c), (0xe0, 0x66, 0x1a), (0xff, 0x9e, 0x50))}
COLOR = re.compile(r"#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b")
N = 136                      # rendu d'analyse : 4 px par unité du carré 34x34
GLYPH = 30.0                 # taille du glyphe dans la tuile 48x48
SKIP = {"marble", "podcast", "gnome-books", "audacious", "com.github.marhkb.Pods", "gnome-tali", "ktuberling", "plasmadiscover", "preferences-system", "preferences-system-network", "preferences-system-network-vpn", "preferences-system-power", "preferences-system-privacy", "r2modman"}   # le « fond » fait partie du dessin


def tag(e):
    return e.tag.rsplit("}", 1)[-1] if isinstance(e.tag, str) else ""


def render(group, defs, view, rgba=False):
    """Rendu du contenu seul, dans le repère de l'icône d'origine (view = x, y, côté)."""
    root = etree.Element(f"{{{NS}}}svg", nsmap={None: NS, "xlink": "http://www.w3.org/1999/xlink"})
    root.set("viewBox", f"{view[0]} {view[1]} {view[2]} {view[2]}"); root.set("width", str(N)); root.set("height", str(N))
    for d in defs:
        root.append(copy.deepcopy(d))
    for e in group:
        root.append(copy.deepcopy(e))
    png = cairosvg.svg2png(bytestring=etree.tostring(root))
    im = Image.open(io.BytesIO(png)).convert("RGBA")
    return im if rgba else im.getchannel("A")


def area(mask, level=128):
    return sum(mask.histogram()[level:])


def bbox(mask):
    return mask.point(lambda v: 255 if v >= 64 else 0).getbbox()


def is_plate(mask):
    """Disque, carré arrondi, hexagone... qui remplit presque toute l'icône."""
    b = bbox(mask)
    if not b:
        return False
    w, h = b[2] - b[0], b[3] - b[1]
    return min(w, h) >= .72 * N and .8 <= w / h <= 1.25 and area(mask) >= .70 * w * h


def luma(h):
    h = h.lstrip("#")
    if len(h) == 3:
        h = "".join(c * 2 for c in h)
    r, g, b = (int(h[i:i + 2], 16) for i in (0, 2, 4))
    return (.299 * r + .587 * g + .114 * b) / 255


def brighten(elements, defs, variant):
    """Étale les luminances restantes sur la rampe claire (contraste sur la tuile)."""
    nodes = [n for e in elements + defs for n in e.iter() if isinstance(n.tag, str)]
    values = [(n, k, v) for n in nodes for k, v in n.attrib.items()
              if k in ("fill", "stroke", "stop-color", "style", "color")]
    lumas = [luma(c) for _, _, v in values for c in COLOR.findall(v)]
    if not lumas:
        lumas = [0.0]
    lo, hi = min(lumas), max(lumas)
    a, mid, b = RAMPS[variant]

    def conv(m):
        t = (luma(m[0]) - lo) / (hi - lo) if hi - lo > .08 else .5
        p, q, u = (a, mid, t * 2) if t < .5 else (mid, b, t * 2 - 1)
        return "#%02x%02x%02x" % tuple(round(p[i] + (q[i] - p[i]) * u) for i in range(3))

    for n, k, v in values:
        n.set(k, COLOR.sub(conv, v))
    # formes sans couleur = noires par défaut : on leur donne le ton moyen
    for e in elements:
        if "fill" not in e.attrib and "fill:" not in e.get("style", ""):
            e.set("fill", "#%02x%02x%02x" % mid)


def dim(im):
    """Part des pixels du glyphe qui se confondent avec la tuile sombre."""
    tile = Image.new("RGBA", im.size, (36, 28, 23, 255))
    lum = Image.alpha_composite(tile, im).convert("L")
    seen = im.getchannel("A").point(lambda v: 255 if v >= 64 else 0)
    hist = lum.histogram(mask=seen)
    return sum(hist[:115]) / max(sum(hist), 1)


def process(job):
    variant, path, dry = job
    if os.path.basename(path)[7:-4] in SKIP:
        return path, "exclue à la main"
    tree = etree.parse(path)
    root = tree.getroot()
    if root.get("data-unplated"):
        return path, "déjà fait"
    holder = root.find(f"{{{NS}}}g[@clip-path='url(#rvp)']")
    if holder is None or len(holder) != 1:
        return path, "autre structure"
    inner = holder[0]
    m = re.fullmatch(r"translate\(([-\d.]+)[ ,]+([-\d.]+)\) scale\(([-\d.]+)\)", inner.get("transform", ""))
    if not m:
        return path, "autre structure"
    tx, ty, sc = map(float, m.groups())
    view = ((7 - tx) / sc, (6.5 - ty) / sc, 34 / sc)   # le carré 34x34 de la tuile
    defs = [e for e in inner.iter() if tag(e) in ("defs", "style", "linearGradient", "radialGradient", "clipPath", "mask")
            and not any(tag(a) in ("defs", "mask", "clipPath") for a in e.iterancestors())]
    # descend dans les groupes enveloppes
    box = inner
    while True:
        drawn = [e for e in box if tag(e) in SHAPES]
        if len(drawn) == 1 and tag(drawn[0]) == "g":
            box = drawn[0]
        else:
            break
    if len(drawn) < 2:
        return path, "une seule forme"
    # transformations internes : on les rejoue pour l'analyse
    chain = []
    e = box
    while e is not inner:
        chain.append(e); e = e.getparent()

    def wrapped(elements):
        out = list(elements)
        for g in chain:
            w = etree.Element(f"{{{NS}}}g", attrib=dict(g.attrib))
            for x in out:
                w.append(copy.deepcopy(x))
            out = [w]
        return out

    try:
        masks = [render(wrapped([d]), defs, view) for d in drawn]
        plate, last = Image.new("L", (N, N)), -1
        for i, m in enumerate(masks[:3]):      # le fond (et son ombre) est dessous
            if is_plate(ImageChops.lighter(plate, m)) and area(m) >= .45 * N * N:
                plate, last = ImageChops.lighter(plate, m), i
        if last < 0:
            return path, "pas de fond"
        # ombres et reflets très transparents : ils laisseraient un halo à la place du fond
        keep = [i for i in range(last + 1, len(drawn)) if masks[i].getextrema()[1] >= 110]
        rest = [drawn[i] for i in keep]
        rm = Image.new("L", (N, N))
        for m in (masks[i] for i in keep):
            rm = ImageChops.lighter(rm, m)
        # le glyphe doit être visible et tenir à l'intérieur du fond
        inside = area(ImageChops.multiply(rm, plate)) / max(area(rm), 1)
        if not rest or not .06 * area(plate) <= area(rm) <= .80 * area(plate) or inside < .85:
            return path, "glyphe ambigu"
        b = bbox(rm)
        if max(b[2] - b[0], b[3] - b[1]) < .30 * N:
            return path, "glyphe ambigu"
    except Exception as ex:
        return path, f"erreur de rendu ({type(ex).__name__})"

    for d in drawn:
        if d not in rest:
            box.remove(d)
    brighten(rest, defs, variant)
    if variant == "Roudix" and dim(render(wrapped(rest), defs, view, rgba=True)) > .30:
        return path, "résultat trop sombre"
    if dry:
        return path, "modifiée"
    x0, y0, x1, y1 = (view[i % 2] + v * view[2] / N for i, v in enumerate(b))
    s = GLYPH / max(x1 - x0, y1 - y0)
    inner.set("transform", f"translate({24 - s * (x0 + x1) / 2:.3f} {24 - s * (y0 + y1) / 2:.3f}) scale({s:.5f})")
    holder.attrib.pop("clip-path")
    root.set("data-unplated", "1")
    tree.write(path, encoding="utf-8")
    return path, "modifiée"


def main():
    args = [a for a in sys.argv[1:] if a != "--dry-run"]
    top = args[0] if args else os.path.join(os.path.dirname(__file__), "..")
    import json
    names = json.load(open(os.path.join(top, "mapping.json")))["apps_imported"]
    jobs = []
    for variant in RAMPS:
        d = os.path.join(top, variant, "scalable", "apps")
        seen = set()
        for n in names:
            p = os.path.join(d, f"roudix-{n}.svg")
            if os.path.isfile(p) and not os.path.islink(p) and p not in seen:
                seen.add(p); jobs.append((variant, p, "--dry-run" in sys.argv))
    with Pool() as pool:
        results = pool.map(process, [j for j in jobs if j[0] == "Roudix"], chunksize=8)
        rejected = {os.path.basename(p) for p, r in results if r == "résultat trop sombre"}
        results += pool.map(process, [j for j in jobs if j[0] != "Roudix"
                                      and os.path.basename(j[1]) not in rejected], chunksize=8)
    from collections import Counter
    for variant in RAMPS:
        c = Counter(r for p, r in results if f"/{variant}/" in p)
        print(variant, dict(c.most_common()))


if __name__ == "__main__":
    main()
