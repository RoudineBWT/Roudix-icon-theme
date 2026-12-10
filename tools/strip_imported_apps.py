#!/usr/bin/env python3
"""Retire du thème installé les icônes d'apps *converties* depuis Tela / Papirus (GPL-3.0).

mapping.json -> apps_imported liste les noms d'apps concernés ; chacun est un alias vers un fichier
scalable/apps/roudix-<x>.svg. On supprime ces fichiers et tous les alias qui y mènent, dans Roudix et
Roudix-Light. Ces apps ne sont alors plus dessinées par le thème statique : si elles sont installées, c'est le
repli Roudix-Auto (Dux, voir roudix-icons-regen) qui les encadre dans la tuile Roudix.

Usage : strip_imported_apps.py <mapping.json> <dossier icons contenant Roudix/ et Roudix-Light/>
"""
import json, os, sys

mapping, icons = sys.argv[1], sys.argv[2]
names = json.load(open(mapping))["apps_imported"]
removed = 0
for theme in ("Roudix", "Roudix-Light"):
    apps = os.path.join(icons, theme, "scalable", "apps")
    targets = set()
    for n in names:
        p = os.path.join(apps, n + ".svg")
        if os.path.islink(p): targets.add(os.path.basename(os.readlink(p)))
    for f in os.listdir(apps):
        p = os.path.join(apps, f)
        if f in targets or (os.path.islink(p) and os.path.basename(os.readlink(p)) in targets):
            os.remove(p); removed += 1
    # un alias dont la cible a disparu ne doit pas rester
    for f in os.listdir(apps):
        p = os.path.join(apps, f)
        if os.path.islink(p) and not os.path.exists(p): os.remove(p); removed += 1
print(f"{removed} fichiers retirés")
