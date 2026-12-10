#!/usr/bin/env python3
"""Icônes que Roudix ne dessinait pas encore et qui retombaient sur Papirus-Dark (donc hors palette).

Roudix hérite de Papirus-Dark / Papirus-Light pour ce qu'il ne fournit pas ; une icône absente s'affichait donc
avec les couleurs de Papirus (le dossier « Projects » en bleu, par exemple). Ce script ajoute, dans le style Roudix :

  * places/    : les 42 dossiers Papirus manquants (folder-projects, folder-code, folder-github, folder-steam…,
                 les variantes « -open ») + quelques alias (stock_folder, repository…)
  * devices/   : les 17 périphériques manquants (blockdevice, bus-usb, soundcard…)
  * mimetypes/ : les ~240 types de fichiers manquants (ROM de jeux, images disque, VM, langages, CAO…),
                 en alias vers une page Roudix existante ou en page avec un glyphe
  * apps/      : 4 petites apps (filedrawer, fokus, placesWidget, alphablackcontrol)

À lancer après build_roudix.py et extras*.py. Idempotent : ne touche jamais à un fichier existant.

Usage : python3 tools/extras_missing.py [--check] <lucide-static/package> <simple-icons/package> <Papirus-Dark> [<dossier du thème>]
  (<Papirus-Dark> sert à lister les noms manquants ; <dossier du thème> = parent de tools/ par défaut)
"""
import os, re, sys
from svgelements import Path as SvgPath

CHECK = "--check" in sys.argv          # ne rien écrire : lister ce qui manque encore face à Papirus-Dark (code 1 s'il en reste)
sys.argv = [a for a in sys.argv if a != "--check"]
LUC, SI, PAPD = sys.argv[1:4]
ROOT = sys.argv[4] if len(sys.argv) > 4 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
VARIANTS = ["Roudix", "Roudix-Light"]

# ----------------------------------------------------------------------------- glyphes
def lucide(*cands):
    for c in cands:
        p = f"{LUC}/icons/{c}.svg"
        if os.path.exists(p):
            s = re.sub(r"<!--.*?-->", "", open(p, encoding="utf-8").read(), flags=re.S)
            return re.sub(r"\s+", " ", re.search(r"<svg[^>]*>(.*)</svg>", s, flags=re.S).group(1)).strip()
    raise SystemExit(f"glyphe Lucide introuvable : {cands}")

def brand_d(slug):
    s = open(f"{SI}/icons/{slug}.svg", encoding="utf-8").read()
    return " ".join(re.findall(r'<path[^>]*\sd="([^"]+)"', s))

def read(p):
    with open(p, encoding="utf-8") as f:
        return f.read()

def write(p, s):
    with open(p, "w", encoding="utf-8") as f:
        f.write(s)

# ----------------------------------------------------------------------------- dossiers (places)
# nom -> ("l", glyphes Lucide, ouvert?) | ("b", slug simple-icons, ouvert?)
L, B = "l", "b"
FOLDERS = {
    "folder-projects": (L, ("hammer", "wrench"), False),
    "folder-code": (L, ("code-xml", "code"), False),
    "folder-applications": (L, ("layout-grid", "grid-2x2"), False),
    "folder-books": (L, ("library", "book-open"), False),
    "folder-backup": (L, ("archive-restore", "history"), False),
    "folder-cd": (L, ("disc",), False),
    "folder-apple": (B, "apple", False),
    "folder-arduino": (B, "arduino", False),
    "folder-github": (B, "github", False),
    "folder-gitlab": (B, "gitlab", False),
    "folder-gnome": (B, "gnome", False),
    "folder-kde": (B, "kde", False),
    "folder-linux": (B, "linux", False),
    "folder-google-drive": (B, "googledrive", False),
    "folder-mail-cloud": (L, ("cloud",), False),
    "folder-mega": (B, "mega", False),
    "folder-meocloud": (L, ("cloud",), False),
    "folder-nextcloud": (B, "nextcloud", False),
    "folder-obsidian": (B, "obsidian", False),
    "folder-pcloud": (L, ("cloud",), False),
    "folder-steam": (B, "steam", False),
    "folder-sync": (L, ("refresh-cw",), False),
    "folder-syncthing": (B, "syncthing", False),
    "folder-systemd": (L, ("cog", "settings"), False),
    "folder-torrent": (L, ("magnet", "download"), False),
    "folder-vbox": (B, "virtualbox", False),
    "folder-vmware": (L, ("box",), False),
    "folder-wifi": (L, ("wifi",), False),
    "folder-wine": (L, ("wine",), False),
    "folder-yandex-disk": (L, ("cloud",), False),
    "folder_home2": (L, ("house",), False),
    "folder_man": (L, ("book-open-text", "book-open"), False),
    "folder_wordprocessing": (L, ("file-text",), False),
    # variantes « ouvert »
    "folder-documents-open": (L, ("file-text",), True),
    "folder-download-open": (L, ("download",), True),
    "folder-music-open": (L, ("music",), True),
    "folder-pictures-open": (L, ("image",), True),
    "folder-publicshare-open": (L, ("share-2",), True),
    "folder-remote-open": (L, ("globe",), True),
    "folder-templates-open": (L, ("layout-template", "layout-panel-top"), True),
    "folder-videos-open": (L, ("clapperboard", "video"), True),
    "user-home-open": (L, ("house",), True),
}
# alias (nom -> cible du thème Roudix, résolue dans le même dossier)
PLACE_ALIASES = {"stock_folder": "folder", "repository": "folder-git", "insync-folder": "folder-cloud",
                 "knetattach": "folder-network"}

# ----------------------------------------------------------------------------- périphériques (tuiles)
DEVICES = {
    "blockdevice": ("hard-drive",), "drive-harddisk-root": ("hard-drive",), "unity-fallback-mount-helper": ("hard-drive",),
    "bus-usb": ("usb",), "device_usb": ("usb",), "device_cpu": ("cpu",), "device_mem": ("memory-stick",),
    "memory": ("memory-stick",), "gnome-dev-memory": ("memory-stick",), "vmware-memory": ("memory-stick",),
    "device_pci": ("circuit-board", "cpu"), "device_serial": ("cable", "plug"), "serial-port": ("cable", "plug"),
    "headphones": ("headphones",), "lan-segment": ("network",), "media-floppy-3_5": ("save",),
    "soundcard": ("volume-2",),
}
APPS = {
    "com.yuenhoe.filedrawer": ("archive",), "org.kde.placesWidget": ("folder-open",), "fokus": ("timer",),
    "com.github.zren.alphablackcontrol": ("sliders-horizontal",),
}

# ----------------------------------------------------------------------------- types de fichiers
# (regex sur le nom, "alias"|"glyph", cible). Premier qui correspond ; défaut : page « fichier ».
MIME_RULES = [
    (r"^inode-(blockdevice|mount-point)$", "glyph", ("hard-drive",)),
    (r"^inode-chardevice$", "glyph", ("terminal",)),
    (r"^inode-fifo$", "glyph", ("arrow-left-right", "arrow-right-left")),
    (r"^inode-socket$", "glyph", ("plug",)),
    (r"bzip[13]", "alias", "application-zip"),
    (r"^application-x-alpm-package$|^x-package-repository$", "alias", "package-x-generic"),
    (r"^audio-(x-)?matroska$", "alias", "audio-x-generic"),
    (r"^video-(x-)?matroska", "alias", "video-x-generic"),
    (r"^application-vnd\.adobe\.flash\.movie$", "alias", "video-x-generic"),
    (r"^image-(x-)?(bmp|gif|jpeg|png|tiff|icon|djvu)$|^image-aseprite$", "alias", "image-x-generic"),
    (r"^djvu$|^application-(x-)?hwpx?$", "alias", "application-pdf"),
    (r"^application-wps-office\.(dps|dpt)$", "alias", "x-office-presentation"),
    (r"^application-wps-office\.(et|ett)$", "alias", "x-office-spreadsheet"),
    (r"fictionbook|^x-content-ebook-reader$", "glyph", ("book-open",)),
    (r"^text-(asciidoc|org|vnd\.typst|x-typst|x-texmacs)$|^application-texinfo$|^text-x-mo$", "alias", "text-x-generic"),
    (r"mbox$", "alias", "message-rfc822"),
    (r"afdesigner|gvdesign|affinity|excalidraw|mxfile|phatch|allegorithmic", "glyph", ("pen-tool", "vector-square")),
    (r"bitwig|yarock", "glyph", ("audio-waveform", "music")),
    (r"homebank|kmymoney|eqonomize", "glyph", ("wallet",)),
    (r"kicad|openboardview", "glyph", ("cpu",)),
    (r"^application-x-step$|vmware|virtualbox|-hip|-hda|fusioncomp|-aoi$", "glyph", ("box",)),
    (r"nrg$|^application-x-wii-iso-image$", "glyph", ("disc",)),
    (r"vhd-disk|deepinclone|-commodore-d\d+-disk|spectrum-(dsk|d80|mgt|mdr|hdf)|-adf$", "glyph", ("hard-drive", "save")),
    (r"tiled$", "glyph", ("layout-grid", "grid-2x2")),
    (r"(-rom|rom-smd|-wad|wbfs|-wia$|mame-chd|pico8|tic80|love-game|atari|commodore|spectrum|sega|nintendo|neo-geo|"
     r"virtual-boy|wonderswan|msx|dreamcast|saturn|gamegear|sg1000|sms|gnonogram|goomod|world-of-goo)", "glyph", ("gamepad-2",)),
    (r"mathematica|wolfram|matlab|octave|modelica|modfile", "glyph", ("sigma", "calculator")),
    (r"qgis", "glyph", ("map",)),
    (r"pgmodeler|mysql-workbench-model|^application-x-dbm$", "glyph", ("database",)),
    (r"insync\.link", "glyph", ("cloud",)),
    (r"xoj|xopp|xopt", "glyph", ("notebook-pen", "notebook")),
    (r"emerald-theme", "glyph", ("palette",)),
    (r"shellscript|systemd-unit|msdos-program|justfile|pkgbuild", "alias", "application-x-shellscript"),
    (r"ms-regedit|-coff$", "alias", "application-x-sharedlib"),
    (r"^(text|application)-(x-|vnd\.)?(asp|coffeescript|common-lisp|crystal|dart|diff|eiffel|elixir|emacs-lisp|erlang|fsharp|"
     r"gradle|nim|objc\+\+src|ocaml|stylus|twig|vbscript|vsrc|vue|yuescript|zig|arduino|toml|yaml|cbor|cson|wasm|"
     r"ipynb\+json|wmlscript)$|codeblocks|codelite|kodelife|xges|template_source|nim-project|gcstar", "alias", "text-x-source"),
]
DEFAULT_MIME = ("file",)

# ----------------------------------------------------------------------------- gabarits (repris du thème existant)
def groups(text, tx, ty):
    """(ouverture du <g> d'ombre, ouverture du <g> principal) d'un gabarit : on ne remplace que leur contenu."""
    pat = re.compile(r'(<g transform="translate\(%s %s\)[^>]*>)(.*?)(</g>)' % (tx[0], ty[0]), re.S)
    pat2 = re.compile(r'(<g transform="translate\(%s %s\)[^>]*>)(.*?)(</g>)' % (tx[1], ty[1]), re.S)
    return pat, pat2

def retarget(template, inner, shadow_xy, main_xy):
    """Remplace le glyphe d'un gabarit (ombre + principal) par `inner`."""
    s_pat = re.compile(r'(<g transform="translate\(%s\)[^>]*>)(.*?)(</g>)' % re.escape(shadow_xy), re.S)
    m_pat = re.compile(r'(<g transform="translate\(%s\)[^>]*>)(.*?)(</g>)' % re.escape(main_xy), re.S)
    assert s_pat.search(template) and m_pat.search(template), "gabarit inattendu"
    out = s_pat.sub(lambda m: m.group(1) + inner + m.group(3), template, count=1)
    return m_pat.sub(lambda m: m.group(1) + inner + m.group(3), out, count=1)

def tile_icon(template, inner):        # tuile 48x48 (devices, apps) : glyphe 24x24 à (11,10) / ombre (11,11)
    return retarget(template, inner, "11 11) scale(1.0833", "11 10) scale(1.0833")

def page_icon(template, inner):        # page : glyphe à (16,19) / ombre (16,20)
    return retarget(template, inner, "16 20) scale(0.6667", "16 19) scale(0.6667")

def folder_icon(variant_dir, spec, opened):
    base = read(f"{variant_dir}/folder-open.svg" if opened else f"{variant_dir}/folder.svg")
    ref = read(f"{variant_dir}/folder-documents.svg")
    m = re.search(r'stroke-width="2\.4" stroke="(#[0-9a-fA-F]{3,8})" stroke-opacity="([0-9.]+)"', ref)
    col, op = m.group(1), m.group(2)
    kind, val = spec
    if kind == L:
        g = (f'  <g transform="translate(17 21.5) scale(0.5833)" fill="none" stroke-linecap="round" '
             f'stroke-linejoin="round" stroke-width="2.4" stroke="{col}" stroke-opacity="{op}">{lucide(*val)}</g>\n')
    else:
        d = brand_d(val)
        x0, y0, x1, y1 = SvgPath(d).bbox()
        w, h = x1 - x0, y1 - y0
        sc = 14.0 / max(w, h)
        tx, ty = 24 - (x0 + x1) / 2 * sc, 28.5 - (y0 + y1) / 2 * sc
        g = (f'  <path transform="translate({tx:.3f} {ty:.3f}) scale({sc:.4f})" d="{d}" '
             f'fill="{col}" fill-opacity="{op}"/>\n')
    return base.replace("</svg>", g + "</svg>")

def link(d, name, target):
    p = f"{d}/{name}.svg"
    if not os.path.lexists(p):
        os.symlink(f"{target}.svg", p)
        return True
    return False

# ----------------------------------------------------------------------------- noms manquants (d'après Papirus-Dark)
def have_names():
    out = set()
    for v in VARIANTS:
        for r, _, fs in os.walk(f"{ROOT}/{v}"):
            out |= {f[:-4] for f in fs if f.endswith(".svg")}
    return out

def papirus_names(ctx):
    d = f"{PAPD}/64x64/{ctx}"
    return sorted(f[:-4] for f in os.listdir(d) if f.endswith(".svg")) if os.path.isdir(d) else []

COLOR_VARIANTS = ("adwaita", "black", "blue", "bluegrey", "breeze", "brown", "carmine", "cyan", "darkcyan", "deeporange",
                  "green", "grey", "indigo", "magenta", "nordic", "orange", "palebrown", "paleorange", "pink", "red",
                  "teal", "violet", "white", "yaru", "yellow")      # dossiers « papirus-folders » : jamais demandés tels quels

def check(have):
    bad = 0
    for ctx in ("places", "devices", "mimetypes"):
        miss = [n for n in papirus_names(ctx) if n not in have
                and not any(n.startswith(f"folder-{c}") or n.startswith(f"user-{c}") for c in COLOR_VARIANTS)]
        print(f"{ctx:10s} {len(miss)} manquant(s)" + (" : " + " ".join(miss[:30]) if miss else ""))
        bad += len(miss)
    return 1 if bad else 0

def main():
    have = have_names()
    if CHECK:
        sys.exit(check(have))
    miss_mime = [n for n in papirus_names("mimetypes") if n not in have]
    miss_dev = [n for n in papirus_names("devices") if n not in have]
    counts = {"places": 0, "devices": 0, "mimetypes": 0, "apps": 0}

    for v in VARIANTS:
        base = f"{ROOT}/{v}/scalable"
        places, devices, mimes, apps = (f"{base}/{c}" for c in ("places", "devices", "mimetypes", "apps"))

        for name, (kind, val, opened) in FOLDERS.items():
            if not os.path.lexists(f"{places}/{name}.svg"):
                write(f"{places}/{name}.svg", folder_icon(places, (kind, val), opened))
                counts["places"] += v == VARIANTS[0]
        for name, target in PLACE_ALIASES.items():
            if os.path.exists(f"{places}/{target}.svg") and link(places, name, target):
                counts["places"] += v == VARIANTS[0]

        dev_tpl = read(f"{devices}/drive-harddisk.svg")
        for name in miss_dev:
            if name in DEVICES and not os.path.lexists(f"{devices}/{name}.svg"):
                write(f"{devices}/{name}.svg", tile_icon(dev_tpl, lucide(*DEVICES[name])))
                counts["devices"] += v == VARIANTS[0]
        for name, g in APPS.items():
            if not os.path.lexists(f"{apps}/{name}.svg"):
                write(f"{apps}/{name}.svg", tile_icon(dev_tpl, lucide(*g)))
                counts["apps"] += v == VARIANTS[0]

        page_tpl = read(f"{mimes}/text-x-generic.svg")
        made = {}
        for name in miss_mime:
            if os.path.lexists(f"{mimes}/{name}.svg"):
                continue
            rule = next(((k, t) for rx, k, t in MIME_RULES if re.search(rx, name)), ("glyph", DEFAULT_MIME))
            kind, target = rule
            if kind == "alias" and os.path.exists(f"{mimes}/{target}.svg"):
                link(mimes, name, target)
            else:
                glyphs = target if kind == "glyph" else DEFAULT_MIME
                canon = "roudix-mime-" + glyphs[0]
                if canon not in made:
                    if not os.path.lexists(f"{mimes}/{canon}.svg"):
                        write(f"{mimes}/{canon}.svg", page_icon(page_tpl, lucide(*glyphs)))
                    made[canon] = True
                link(mimes, name, canon)
            counts["mimetypes"] += v == VARIANTS[0]
    print("ajouté :", counts)

if __name__ == "__main__":
    main()
