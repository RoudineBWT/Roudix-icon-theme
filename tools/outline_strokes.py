#!/usr/bin/env python3
"""Convertit les traits des icônes Lucide en tracés pleins.

GTK recolore les *-symbolic en imposant un `fill` à tous les tracés : une icône dessinée en `stroke`
devient alors un aplat (Bluetooth, réseau, batterie illisibles). Idempotent.
Dépendance : picosvg.  Usage : outline_strokes.py [racine]   (aussi appelé par add_lucide_ui.py)
"""
import os, sys
from picosvg.svg import SVG

MARK = 'stroke-linecap="round" stroke-linejoin="round">'      # signature des fichiers Lucide


def outline(text):
    size = SVG.fromstring(text).svg_root.get("width")
    out = SVG.fromstring(text).topicosvg().tostring()
    if size and 'width="' not in out.split(">", 1)[0]:
        out = out.replace("<svg ", f'<svg width="{size}" height="{size}" ', 1)
    return out + "\n"


def main():
    top = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "..")
    done, cache = 0, {}
    for variant in ("Roudix", "Roudix-Light"):
        for d, _, files in os.walk(os.path.join(top, variant)):
            for f in files:
                p = os.path.join(d, f)
                if not f.endswith(".svg") or os.path.islink(p):
                    continue
                with open(p, encoding="utf-8", errors="ignore") as h:
                    t = h.read()
                if MARK not in t[:600]:
                    continue
                if t not in cache:
                    cache[t] = outline(t)
                with open(p, "w", encoding="utf-8") as h:
                    h.write(cache[t])
                done += 1
    print(f"{done} icônes converties ({len(cache)} dessins distincts)")


if __name__ == "__main__":
    main()
