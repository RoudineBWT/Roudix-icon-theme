#!/usr/bin/env python3
"""Comble les derniers noms que Roudix laissait au thème parent Papirus, pour que Roudix n'en dépende plus.

Après add_papirus_ui / add_papirus_symbolic / add_cosmic, restent quelques familles absentes de Roudix :
animations réseau (nm-stage*), émotes (face-*), emblèmes de synchro (Nextcloud...), haut-parleurs de test
(audio-speaker-*), actions "financial-*", symboliques Evince/émotes. Elles sont copiées de Papirus et recolorées
comme add_papirus_ui.py (gris du texte -> primaire Roudix ; couleurs sémantiques et émotes gardées).
Les dossiers de couleur ne sont pas ici : voir add_folder_colors.py (dérivés des dossiers Roudix).
Non repris, volontairement : les icônes d'applets Plasma (at.lehklu.*, com.github.*plasmoid*...) et les
types MIME com.github.torikulhabib.mindi.* (propres à un lecteur précis).

Usage : add_papirus_gaps.py <dossier contenant Papirus/ Papirus-Dark/ Papirus-Light/> [<racine du thème>]   (idempotent)
"""
import json, os, re, shutil, sys

PAP = sys.argv[1]
ROOT = sys.argv[2] if len(sys.argv) > 2 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
PRIMARY = {"Roudix": "#FF8C42", "Roudix-Light": "#E0661A"}
TEXT = {"Roudix": "#dfdfdf", "Roudix-Light": "#444444"}
SRC = {"Roudix": ["Papirus-Dark", "Papirus"], "Roudix-Light": ["Papirus-Light", "Papirus"]}
# (dossier source dans Papirus, dossier cible dans Roudix, filtre de noms, contexte index.theme)
SETS = [
    ("16x16/devices", "16x16/devices", r"audio-speaker", "Devices"),
    ("48x48/devices", "scalable/devices", r"audio-speaker", None),
    ("16x16/emblems", "16x16/emblems", r".", "Emblems"), ("22x22/emblems", "22x22/emblems", r".", "Emblems"),
    ("24x24/emblems", "24x24/emblems", r".", "Emblems"),
    ("16x16/emotes", "16x16/emotes", r".", "Emotes"), ("22x22/emotes", "22x22/emotes", r".", "Emotes"),
    ("24x24/emotes", "24x24/emotes", r".", "Emotes"), ("48x48/emotes", "48x48/emotes", r".", "Emotes"),
    ("22x22/animations", "22x22/animations", r".", "Animations"), ("24x24/animations", "24x24/animations", r".", "Animations"),
    ("16x16/panel", "16x16/panel", r"qbittorrent", "Status"), ("22x22/panel", "22x22/panel", r"qbittorrent", "Status"),
    ("24x24/panel", "24x24/panel", r"qbittorrent", "Status"),
    ("48x48/actions", "48x48/actions", r"financial", "Actions"),
    ("symbolic/apps", "16x16/symbolic/apps", r"[Ee]vince", "Applications"),
    ("symbolic/emotes", "16x16/symbolic/emotes", r".", "Emotes"),
]

def known(theme):
    s = set()
    for dp, _, fn in os.walk(theme, followlinks=True):
        for f in fn: s.add(f.rsplit(".", 1)[0])
    return s

def recolor(t, v):
    t = re.sub(re.escape(TEXT[v]), PRIMARY[v], t, flags=re.I)
    t = re.sub(r"#(?:4285f4|3b5df4)\b", PRIMARY[v], t, flags=re.I)
    return t.replace('id="current-color-scheme"', 'id="roudix-color-scheme"')

def declare(index, d, ctx):
    t = open(index, encoding="utf-8").read()
    if f"[{d}]" in t: return
    m = re.match(r"(\d+)x\d+", d); size = int(m.group(1)) if m else 48
    t = re.sub(r"^(Directories=.*)$", lambda x: x.group(1) + "," + d, t, count=1, flags=re.M)
    t = t.rstrip("\n") + f"\n\n[{d}]\nContext={ctx}\nSize={size}\nType=Fixed\n"
    open(index, "w", encoding="utf-8").write(t)

for v in ("Roudix", "Roudix-Light"):
    theme = os.path.join(ROOT, v); have = known(theme); n = 0
    for sdir, ddir, pat, ctx in SETS:
        src = next((p for p in (os.path.join(PAP, b, sdir) for b in SRC[v]) if os.path.isdir(p)), None)
        if not src: continue
        dst = os.path.join(theme, ddir); os.makedirs(dst, exist_ok=True)
        for f in sorted(os.listdir(src)):
            name = f.rsplit(".", 1)[0]
            if not f.endswith(".svg") or name in have or not re.search(pat, name): continue
            text = open(os.path.realpath(os.path.join(src, f)), encoding="utf-8").read()
            open(os.path.join(dst, f), "w", encoding="utf-8").write(recolor(text, v)); have.add(name); n += 1
        if ctx: declare(os.path.join(theme, "index.theme"), ddir, ctx)
    print(f"{v}: {n} icônes ajoutées")
