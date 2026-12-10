#!/usr/bin/env python3
"""Roudix-Noctalia: the Roudix theme repainted with the current Noctalia palette.

Run by a Noctalia template post_hook (see nix/noctalia.nix), through `roudix-icons-noctalia`.
Writes $XDG_DATA_HOME/icons/Roudix-Noctalia (static theme, recoloured) and Roudix-Noctalia-Auto
(apps the static theme does not draw). Standard library only.

Environment: THEMES (folder holding Roudix and Roudix-Light), GEN (Dux generator, optional),
             PALETTE_FILE (optional), GSETTINGS (optional)
"""
import colorsys, fcntl, hashlib, json, os, re, shutil, subprocess, sys, tempfile, time

NAME, AUTO = "Roudix-Noctalia", "Roudix-Noctalia-Auto"
HOME = os.path.expanduser("~")
CONFIG = os.environ.get("XDG_CONFIG_HOME") or f"{HOME}/.config"
ICONS = os.path.join(os.environ.get("XDG_DATA_HOME") or f"{HOME}/.local/share", "icons")
PALETTE_FILE = os.environ.get("PALETTE_FILE") or f"{CONFIG}/noctalia/generated/roudix-icons.conf"
THEMES = os.environ["THEMES"]
GEN = os.environ.get("GEN")
GSETTINGS = os.environ.get("GSETTINGS", "gsettings")

DEFAULTS = {"mode": "dark", "tile": "#2a211b", "tile_high": "#3a2e26", "primary": "#ff8c42", "on_surface": "#fff1dc"}
KEEP = {"#f44336", "#ff9800", "#4caf50"}          # error / warning / success keep their meaning
FOLDER_COLOURS = re.compile(
    r"^(folder|user)-(red|carmine|pink|magenta|violet|indigo|blue|bluegrey|cyan|darkcyan|teal|green|yellow|"
    r"orange|deeporange|paleorange|brown|palebrown|grey|black|white|nordic|breeze|adwaita|yaru)(-|\.)")
HEX = re.compile(r"#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b")


def palette():
    p = dict(DEFAULTS)
    try:
        with open(PALETTE_FILE, encoding="utf-8") as f:
            for line in f:
                key, _, value = line.strip().partition("=")
                if key == "mode" and value in ("dark", "light"):
                    p[key] = value
                elif key in p and re.fullmatch(r"#[0-9a-fA-F]{6}", value):
                    p[key] = value.lower()
    except OSError:
        pass
    return p


def rgb(h):
    h = h.lstrip("#")
    if len(h) == 3:
        h = "".join(c * 2 for c in h)
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


def mix(a, b, t):
    return tuple(x + (y - x) * t for x, y in zip(a, b))


def luma(c):
    return .299 * c[0] + .587 * c[1] + .114 * c[2]


def anchors(p):
    """(luminance of a Roudix colour, replacement from the Noctalia palette), darkest first."""
    tile, high, primary, text = (rgb(p[k]) for k in ("tile", "tile_high", "primary", "on_surface"))
    black, white = (0, 0, 0), (255, 255, 255)
    if p["mode"] == "dark":
        pairs = [("#000000", black), ("#1c1511", mix(tile, black, .3)), ("#211a15", mix(tile, black, .12)),
                 ("#2a211b", tile), ("#3a2e26", high), ("#863f16", mix(primary, tile, .5)),
                 ("#e0661a", mix(primary, tile, .15)), ("#ff8c42", primary), ("#ffc878", mix(primary, white, .4)),
                 ("#fff1dc", text), ("#ffffff", white)]
    else:
        pairs = [("#000000", black), ("#3b2f27", text), ("#9c4c1a", mix(primary, black, .25)),
                 ("#e0661a", primary), ("#f4a95a", mix(primary, white, .35)), ("#ffd699", mix(primary, white, .6)),
                 ("#f1e6d9", high), ("#fbf5ee", tile), ("#ffffff", white)]
    return sorted(((luma(rgb(a)), b) for a, b in pairs), key=lambda x: x[0])


def recolour(p):
    table, cache = anchors(p), {}

    def one(m):
        src = m.group(0)
        if src not in cache:
            c, out = rgb(src), src
            h, lightness, s = colorsys.rgb_to_hls(*(v / 255 for v in c))
            warm = 8 <= h * 360 <= 52 and (s > .12 or lightness < .2)
            if warm and "#%02x%02x%02x" % c not in KEEP:
                y = luma(c)
                for (y0, c0), (y1, c1) in zip(table, table[1:]):
                    if y <= y1 or y1 == table[-1][0]:
                        t = min(max((y - y0) / (y1 - y0), 0), 1) if y1 > y0 else 0
                        out = "#%02x%02x%02x" % tuple(round(v) for v in mix(c0, c1, t))
                        break
            cache[src] = out
        return cache[src]

    return lambda text: HEX.sub(one, text)


def swap(new, target):
    old = target + ".old"
    shutil.rmtree(old, ignore_errors=True)
    if os.path.exists(target):
        os.rename(target, old)
    os.rename(new, target)
    shutil.rmtree(old, ignore_errors=True)


def build_static(base, p):
    paint = recolour(p)
    src_root = os.path.join(THEMES, base)
    new = tempfile.mkdtemp(prefix=".noctalia-", dir=ICONS)
    for d, dirs, files in os.walk(src_root):
        out_dir = os.path.join(new, os.path.relpath(d, src_root))
        os.makedirs(out_dir, exist_ok=True)
        for f in files + [x for x in dirs if os.path.islink(os.path.join(d, x))]:
            src, dst = os.path.join(d, f), os.path.join(out_dir, f)
            if os.path.islink(src):
                os.symlink(os.readlink(src), dst)
            elif f.endswith(".svg") and not FOLDER_COLOURS.match(f):
                with open(src, encoding="utf-8", errors="surrogateescape") as h:
                    text = h.read()
                with open(dst, "w", encoding="utf-8", errors="surrogateescape") as h:
                    h.write(paint(text))
            elif f == "index.theme":
                with open(src, encoding="utf-8") as h:
                    text = h.read()
                text = re.sub(r"(?m)^Name=.*", "Name=Roudix Noctalia", text)
                text = re.sub(r"(?m)^Inherits=.*", f"Inherits={AUTO},Adwaita,breeze,hicolor", text)
                with open(dst, "w", encoding="utf-8") as h:
                    h.write(text)
            else:
                shutil.copyfile(src, dst)
    os.chmod(new, 0o755)
    return new


def build_auto(p):
    """Apps installed now that the static theme does not draw (redrawn on every run)."""
    if not GEN:
        return
    with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as f:
        json.dump({"tile": p["tile"].upper(), "glyph": p["primary"].upper()}, f)
    try:
        subprocess.run([GEN, "--out", os.path.join(ICONS, AUTO), "--name", AUTO, "--palette", f.name,
                        "--shape", "rounded", "--gradient", "--highlight", "--app-style", "tinted",
                        "--no-folder-colors"], check=True, stdout=subprocess.DEVNULL)
        index = os.path.join(ICONS, AUTO, "index.theme")
        with open(index, encoding="utf-8") as h:
            text = re.sub(r"(?m)^Inherits=.*", "Inherits=Adwaita,breeze,hicolor", h.read())
        with open(index, "w", encoding="utf-8") as h:
            h.write(text)
        for d in os.listdir(os.path.join(ICONS, AUTO)):        # folders etc. come from the static theme
            full = os.path.join(ICONS, AUTO, d)
            if os.path.isdir(full):
                for sub in os.listdir(full):
                    if sub != "apps":
                        shutil.rmtree(os.path.join(full, sub), ignore_errors=True)
    except (OSError, subprocess.CalledProcessError) as ex:
        print("roudix-icons-noctalia: generator failed:", ex, file=sys.stderr)
    finally:
        os.unlink(f.name)


def reload_theme(base):
    """GTK and the shell only reload when the theme *name* changes: switch away and back."""
    key = ["org.gnome.desktop.interface", "icon-theme"]
    try:
        now = subprocess.run([GSETTINGS, "get", *key], capture_output=True, text=True, check=True).stdout
        if now.strip().strip("'") != NAME:
            return                       # not the active theme: leave the user's choice alone
        subprocess.run([GSETTINGS, "set", *key, base], check=True)
        try:
            time.sleep(1.5)              # Luciole polls the setting
        finally:
            subprocess.run([GSETTINGS, "set", *key, NAME], check=True)
    except (OSError, subprocess.CalledProcessError):
        pass


def main():
    os.makedirs(ICONS, exist_ok=True)
    with open(os.path.join(ICONS, ".roudix-noctalia.lock"), "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)         # wallpaper changes can fire in bursts
        p = palette()                            # read after the lock: always the latest one
        base = "Roudix" if p["mode"] == "dark" else "Roudix-Light"
        stamp = hashlib.sha256(json.dumps([p, os.path.realpath(THEMES), 1], sort_keys=True).encode()).hexdigest()
        target = os.path.join(ICONS, NAME)
        stamp_file = os.path.join(target, ".stamp")
        try:
            with open(stamp_file) as f:
                unchanged = f.read() == stamp
        except OSError:
            unchanged = False
        build_auto(p)
        if unchanged:
            return
        new = build_static(base, p)
        with open(os.path.join(new, ".stamp"), "w") as f:
            f.write(stamp)
        swap(new, target)
        reload_theme(base)


main()
