#!/usr/bin/env python3
"""Ajoute les dossiers de couleur (folder-<couleur>[-<type>], user-<couleur>-home|home-open|desktop)
que les gestionnaires de fichiers (Nemo, Caja, papirus-folders...) demandent et que Roudix laissait à Papirus.

Chaque variante est dérivée des SVG Roudix *existants* (même silhouette, même dégradé, même glyphe) par
décalage de teinte : le style reste celui de Roudix, seule la couleur change. Les noms et types de dossiers
sont ceux de Papirus (25 couleurs). Idempotent : un fichier déjà présent n'est jamais réécrit.

Usage : add_folder_colors.py [<racine du thème, dossier contenant Roudix/ et Roudix-Light/>]
"""
import colorsys, os, re, sys

ROOT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
BASE_HUE = 24 / 360          # teinte des dossiers Roudix (orange)

# couleur -> (teinte en degrés ou None, multiplicateur de saturation, multiplicateur de valeur)
COLORS = {
    "red": (5, 1.0, 0.95), "carmine": (348, 1.0, 0.80), "pink": (335, 0.85, 1.0), "magenta": (305, 0.95, 0.90),
    "violet": (272, 0.90, 0.95), "indigo": (235, 0.85, 0.90), "blue": (212, 0.95, 1.0), "bluegrey": (205, 0.35, 0.85),
    "cyan": (187, 0.90, 0.95), "darkcyan": (187, 0.95, 0.70), "teal": (168, 0.90, 0.80), "green": (130, 0.80, 0.85),
    "yellow": (48, 0.95, 1.0), "orange": (24, 1.0, 1.0), "deeporange": (14, 1.0, 0.95), "paleorange": (28, 0.55, 1.0),
    "brown": (24, 0.70, 0.60), "palebrown": (26, 0.40, 0.80), "black": (None, 0.08, 0.42), "grey": (None, 0.08, 0.80),
    "white": (None, 0.10, 1.0), "adwaita": (212, 0.80, 1.0), "breeze": (199, 0.85, 1.0), "nordic": (213, 0.40, 0.75),
    "yaru": (14, 1.0, 0.95),
}
# suffixes de type de dossier (Papirus) ; "" = le dossier nu
SUFFIXES = """activities android apple applications arduino backup books cd code desktop development docker
documents-open documents download-open download downloads drag-accept dropbox favorites games git github gitlab
gnome google-drive image-people important java kde linux locked mail-cloud mail mega meocloud music-open music
network nextcloud notes obsidian onedrive open owncloud pcloud photo pictures-open pictures print private projects
public publicshare-open recent remote-open remote script snap steam sync syncthing systemd tar templates-open
templates torrent unlocked vbox video videos-open videos visiting vmware wifi wine yandex-disk""".split()
USER = {"home": "user-home", "home-open": "user-home-open", "desktop": "user-desktop"}

HEX = re.compile(r"#([0-9a-fA-F]{6})\b")

def shift(svg, hue, sm, vm):
    def one(m):
        r, g, b = (int(m.group(1)[i:i + 2], 16) / 255 for i in (0, 2, 4))
        h, s, v = colorsys.rgb_to_hsv(r, g, b)
        if s < 0.18 and hue is not None:          # gris / blanc / noir d'origine : inchangés
            return m.group(0)
        h2 = h if hue is None else (h + (hue / 360 - BASE_HUE)) % 1.0
        s2 = min(1.0, s * sm)
        v2 = min(1.0, v * vm)
        r, g, b = colorsys.hsv_to_rgb(h2, s2, v2)
        return "#%02x%02x%02x" % (round(r * 255), round(g * 255), round(b * 255))
    return HEX.sub(one, svg)

def real(places, name):
    p = os.path.join(places, name + ".svg")
    return os.path.realpath(p) if os.path.lexists(p) else None

def run(variant):
    places = os.path.join(ROOT, variant, "scalable", "places")
    made = linked = 0
    for color, (hue, sm, vm) in COLORS.items():
        def emit(target, src_name):
            """target: nom coloré voulu ; src_name: icône Roudix de départ."""
            nonlocal made, linked
            src = real(places, src_name) or real(places, "folder")
            canon = os.path.basename(src)[:-4]                 # nom réel après résolution des alias
            ccanon = canon.replace("folder", f"folder-{color}", 1) if canon.startswith("folder") \
                else canon.replace("user-", f"user-{color}-", 1)
            cpath = os.path.join(places, ccanon + ".svg")
            if not os.path.lexists(cpath):
                svg = open(src, encoding="utf-8").read()
                open(cpath, "w", encoding="utf-8").write(shift(svg, hue, sm, vm)); made += 1
            if target != ccanon:
                tpath = os.path.join(places, target + ".svg")
                if not os.path.lexists(tpath):
                    os.symlink(ccanon + ".svg", tpath); linked += 1
        emit(f"folder-{color}", "folder")
        for sfx in SUFFIXES:
            emit(f"folder-{color}-{sfx}", f"folder-{sfx}")
        for k, base in USER.items():
            emit(f"user-{color}-{k}", base)
    print(f"{variant}: {made} icônes, {linked} alias")

for v in ("Roudix", "Roudix-Light"):
    run(v)
