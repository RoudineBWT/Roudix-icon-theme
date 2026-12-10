#!/usr/bin/env python3
"""Éclaircit les icônes converties illisibles sur la tuile sombre (glyphe brun sur brun).

Détection : moins de 4 % de pixels clairs au centre de la tuile. Variante sombre uniquement. Idempotent.
Dépendances : lxml, cairosvg, pillow.  Usage : brighten_dim.py   (après unplate_imported.py)
"""
import glob, io, os
import cairosvg
from lxml import etree
from PIL import Image
from unplate_imported import NS, SHAPES, brighten, tag

TOP = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")


def dim(path):
    png = cairosvg.svg2png(url=path, output_width=48, output_height=48)
    h = Image.open(io.BytesIO(png)).convert("RGBA").crop((9, 9, 39, 39)).convert("L").histogram()
    return sum(h[125:]) / sum(h) < .04


done = skipped = 0
for path in glob.glob(os.path.join(TOP, "Roudix/scalable/apps/*.svg")):
    if os.path.islink(path):
        continue
    try:
        if not dim(path):
            continue
        tree = etree.parse(path)
        root = tree.getroot()
        holder = root.find(f"{{{NS}}}g[@clip-path='url(#rvp)']")
        if root.get("data-brightened"):
            continue
        if holder is None or len(holder) != 1:
            skipped += 1
            continue
        inner = holder[0]
        elements = [e for e in inner if tag(e) in SHAPES]
        defs = [e for e in inner if tag(e) not in SHAPES]
        brighten(elements, defs, "Roudix")
        root.set("data-brightened", "1")
        tree.write(path, encoding="utf-8")
        done += 1
    except Exception as ex:
        print("ignorée :", os.path.basename(path), type(ex).__name__)
        skipped += 1
print(f"{done} éclaircies, {skipped} laissées telles quelles")
