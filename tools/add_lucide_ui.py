#!/usr/bin/env python3
"""Remplace les icônes d'interface Papirus les plus visibles par des dessins Lucide (ISC).

Ne remplace que des noms qui existent déjà dans {16,22,24}/{actions,panel,status,symbolic} :
tout le reste garde la version Papirus. Idempotent.
À lancer APRÈS add_papirus_ui.py, add_papirus_symbolic.py, extras*.py et add_cosmic.py.
Usage : add_lucide_ui.py <lucide-static/package> [<Roudix racine>]
"""
import json, os, re, sys

LUC = sys.argv[1]
HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = sys.argv[2] if len(sys.argv) > 2 else os.path.join(HERE, "..")
try:
    _p = json.load(open(os.path.join(HERE, "..", "..", "..", "assets", "palette", "Roudix.json")))
except OSError:
    _p = {"dark": {"mPrimary": "#FF8C42"}, "light": {"mPrimary": "#E0661A"}}
PRIMARY = {"Roudix": _p["dark"]["mPrimary"], "Roudix-Light": _p["light"]["mPrimary"]}
NEG, WARN = "#f44336", "#ff9800"

# "icône lucide": "noms freedesktop / KDE / COSMIC" (sans le suffixe -symbolic)
TABLE = """
arrow-left: go-previous back
arrow-right: go-next forward
arrow-up: go-up
arrow-down: go-down
chevrons-left: go-first
chevrons-right: go-last
chevron-left: pan-start arrow-left draw-arrow-back
chevron-right: pan-end arrow-right draw-arrow-forward
chevron-up: pan-up arrow-up draw-arrow-up
chevron-down: pan-down arrow-down draw-arrow-down
house: go-home user-home
refresh-cw: view-refresh reload
search: edit-find system-search search
replace: edit-find-replace
zoom-in: zoom-in
zoom-out: zoom-out
scan: zoom-fit-best view-fit
maximize: view-fullscreen
minimize: view-restore view-unfullscreen
file-plus: document-new
folder-open: document-open
save: document-save
save-all: document-save-all
printer: document-print printer
upload: document-send document-export
download: document-import download
folder-plus: folder-new
folder: folder inode-directory
history: document-open-recent
copy: edit-copy
scissors: edit-cut
clipboard-paste: edit-paste
trash-2: edit-delete user-trash trash-empty
undo-2: edit-undo
redo-2: edit-redo
eraser: edit-clear
text-select: edit-select-all
pencil: document-edit edit-rename pencil
plus: list-add add
minus: list-remove remove
x: window-close dialog-close dialog-cancel
check: dialog-ok dialog-ok-apply emblem-ok object-select
minus: window-minimize
square: window-maximize
copy: window-restore
app-window: window-new
menu: application-menu open-menu navigation-menu
ellipsis-vertical: view-more overflow-menu
log-out: application-exit system-log-out
settings: configure preferences-system emblem-system settings-configure
info: help-about dialog-information
circle-help: help-contents help dialog-question
layout-grid: view-grid view-list-icons view-app-grid
list: view-list view-list-details
funnel: view-filter
arrow-down-a-z: view-sort-ascending
arrow-up-z-a: view-sort-descending
eye: view-visible view-reveal
eye-off: view-hidden view-conceal
panel-left: sidebar-show view-sidebar
pin: view-pin pin window-pin
star: bookmarks starred emblem-favorite favorite
bookmark-plus: bookmark-new
share-2: document-share emblem-shared
link: insert-link
paperclip: mail-attachment
send: mail-send
mail: mail-message mail-unread
play: media-playback-start
pause: media-playback-pause
square: media-playback-stop
circle: media-record
skip-back: media-skip-backward
skip-forward: media-skip-forward
rewind: media-seek-backward
fast-forward: media-seek-forward
repeat: media-playlist-repeat
shuffle: media-playlist-shuffle
disc-3: media-optical
power: system-shutdown
rotate-ccw: system-reboot
lock: system-lock-screen changes-prevent object-locked
lock-open: changes-allow object-unlocked
moon: system-suspend weather-clear-night
user: system-users avatar-default user-identity
play: system-run
volume-x: audio-volume-muted
volume: audio-volume-off
volume-1: audio-volume-low audio-volume-medium
volume-2: audio-volume-high audio-volume-overamplified
mic: audio-input-microphone microphone-sensitivity-high microphone-sensitivity-medium microphone-sensitivity-low
mic-off: microphone-sensitivity-muted audio-input-microphone-muted
headphones: audio-headphones
speaker: audio-speakers
camera: camera-photo
video: camera-video camera-web
bell: notifications preferences-desktop-notification notification-inactive
bell-dot: notification-active notification-new
bell-off: notification-disabled notifications-disabled
bluetooth: bluetooth preferences-system-bluetooth bluetooth-active
bluetooth-off: bluetooth-disabled bluetooth-inactive
plane: airplane-mode
sun: display-brightness brightness-high weather-clear
sun-dim: brightness-low
monitor: video-display computer preferences-desktop-display
keyboard: input-keyboard
mouse: input-mouse
gamepad-2: input-gaming
smartphone: phone smartphone
hard-drive: drive-harddisk
usb: drive-removable-media
cable: network-wired network-wired-activated
unplug: network-wired-disconnected network-wired-unavailable
wifi-off: network-wireless-offline network-wireless-disconnected network-wireless-disabled
wifi: network-wireless network-wireless-on
shield-check: security-high network-vpn
shield-alert: security-medium
shield-off: security-low network-vpn-disconnected
cloud: weather-overcast
cloud-sun: weather-few-clouds
cloud-rain: weather-showers
cloud-drizzle: weather-showers-scattered
cloud-snow: weather-snow
cloud-lightning: weather-storm
cloud-fog: weather-fog
calendar: x-office-calendar view-calendar
clipboard: klipper edit-paste-clipboard clipboard
triangle-alert: dialog-warning
circle-x: dialog-error
"""
NAMES = {}
for line in TABLE.split("\n"):
    if line.strip():
        icon, names = line.split(":", 1)
        for n in names.split():
            NAMES.setdefault(n, icon)
SEVERITY = {"dialog-warning": WARN, "dialog-error": NEG}


def lucide(name):
    t = open(os.path.join(LUC, "icons", name + ".svg"), encoding="utf-8").read()
    return re.search(r"<svg[^>]*>(.*)</svg>", t, re.S).group(1).strip()


def battery(level, charging, color):
    body = '<rect x="2" y="6" width="16" height="12" rx="2"/><path d="M22 10v4"/>'
    w = round(10 * level / 100, 1)
    if charging:
        # jauge sous un éclair : l'éclair reste lisible à 16 px
        if w:
            body += f'<rect x="5" y="9" width="{w}" height="6" fill="{color}" stroke="none" opacity=".4"/>'
        body += '<path d="m11 7-3 5h4l-3 5"/>'
    elif w:
        body += f'<rect x="5" y="9" width="{w}" height="6" fill="{color}" stroke="none"/>'
    return body


def resolve(base, primary):
    """(contenu SVG, couleur) pour un nom, ou None si on garde Papirus."""
    m = re.fullmatch(r"battery-(?:level-)?(\d{1,3})(-charging|-charged|-plugged-in)?(-profile-[a-z]+)?", base)
    if m and int(m[1]) <= 100:
        level, charging = int(m[1]), bool(m[2])
        color = NEG if level <= 10 and not charging else WARN if level <= 20 and not charging else primary
        return battery(level, charging, color), color
    m = re.fullmatch(r"network-wireless-(?:secure-)?(?:signal-|connected-)?(excellent|good|ok|weak|none|\d{1,3})(-secure)?", base)
    if m:
        v = {"excellent": 100, "good": 75, "ok": 50, "weak": 25, "none": 0}.get(m[1])
        v = int(m[1]) if v is None else v
        icon = "wifi" if v > 66 else "wifi-high" if v > 33 else "wifi-low" if v > 0 else "wifi-zero"
        # tous les arcs en filigrane, pour que les signaux faibles restent lisibles
        ghost = f'<g opacity=".3">{lucide("wifi")}</g>'
        return (lucide(icon) if v > 66 else ghost + lucide(icon)), primary
    if base in NAMES:
        color = SEVERITY.get(base, primary)
        return lucide(NAMES[base]), color
    return None


def svg(body, color, size):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="0 0 24 24" '
            f'fill="none" stroke="{color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">\n'
            f'{body.replace("currentColor", color)}\n</svg>\n')


def main():
    for variant, primary in PRIMARY.items():
        done, files, used = set(), 0, set()
        for size in (16, 22, 24):
            top = os.path.join(ROOT, variant, f"{size}x{size}")
            for sub in ("actions", "panel", "status", "symbolic"):
                for d, _, entries in os.walk(os.path.join(top, sub)):
                    for f in entries:
                        if not f.endswith(".svg"):
                            continue
                        base = f[:-4].removesuffix("-symbolic")
                        r = resolve(base, primary)
                        if not r:
                            continue
                        path = os.path.join(d, f)
                        if os.path.islink(path):
                            os.remove(path)      # ne jamais écrire à travers un alias
                        with open(path, "w", encoding="utf-8") as out:
                            out.write(svg(*r, size))
                        done.add(base); files += 1
        print(f"{variant} : {len(done)} noms Lucide, {files} fichiers")
        print("  demandés mais absents du thème :", len(set(NAMES) - done))
    # traits -> tracés pleins (sinon GTK remplit les icônes symboliques)
    import outline_strokes
    sys.argv = [sys.argv[0], ROOT]
    outline_strokes.main()


main()
