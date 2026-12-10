# Roudix — native icon theme

An icon theme made for Roudix, in two flavours: **Roudix** (dark tiles) and **Roudix-Light** (cream tiles).
48×48 rounded tile, warm gradient, orange glyphs taken from the Roudix palette.

## Pick your style

The static theme draws the apps it knows with curated Roudix tiles. For people who prefer one consistent style for
**every installed app**, `roudix-icons-regen` also builds three variants:

| Theme (+ `Roudix-Light-…`) | Installed apps are drawn… |
|---|---|
| `Roudix` | with the curated Roudix tiles; unknown apps are tinted |
| `Roudix-Tinted` | in tones of orange, details kept |
| `Roudix-Themed` | as a flat one-colour glyph (minimal, loses details) |
| `Roudix-Color` | in their original colours, on the Roudix tile |

The three variants only replace app icons. Folders, file types and interface icons come from `Roudix`.
`Roudix-Auto` is the internal fallback of the static theme (apps only, plus the Roudix folders); you normally do not
select it. Pick a theme with `nwg-look`, your desktop settings, or `roudix.iconTheme = "Roudix-Color";`.

To keep specific apps in colour in the tinted themes, add their icon name (case-sensitive, the `Icon=` line of the
`.desktop` file) to `colorApps` in `default.nix`.

The tinted style relies on an SVG filter. Some Qt applications may ignore it and show the original colours.

## Installation

As a flake input:

```nix
inputs.roudix-icon-theme = {
  url = "github:RoudineBWT/Roudix-icon-theme";
  inputs.nixpkgs.follows = "nixpkgs";
};
```

Use `inputs.roudix-icon-theme.packages.${system}.roudix-icon-theme`, and run `roudix-icons-regen` at login
(for instance a `systemd.user.services.roudix-icons-regen` with
`ExecStart = "${roudix-icon-theme}/bin/roudix-icons-regen"`). It only does work when the theme or the installed apps
changed (`--force` redraws anyway), so it can be triggered as often as you like. It writes to `~/.local/share/icons`.

Without Nix: copy `Roudix` and/or `Roudix-Light` into `~/.local/share/icons/`. The generated variants are not
available that way unless you build the generator in `dux/` and run `tools/regen-icons.sh` (see its header).

`nix build .#roudix-icon-theme-no-imports` leaves out the app icons converted from Tela / Papirus; those apps are then
drawn by the generator. The theme still contains GPL-3.0 files (Papirus interface icons).

## Follow Noctalia (`Roudix-Noctalia`)

`Roudix-Noctalia` is the Roudix theme repainted with your current Noctalia (v5) palette, dark or light, and repainted
again when you change wallpaper or colour scheme. Error, warning and success colours and coloured folders are kept.

```nix
# Home Manager
imports = [ inputs.roudix-icon-theme.homeManagerModules.noctalia ];
programs.roudix-icons.noctalia.enable = true;
```

Then select `Roudix-Noctalia` once (`nwg-look`, or `roudix.iconTheme = "Roudix-Noctalia";`). If it is the active theme,
it is switched away and back after each repaint so GTK apps reload it. Qt apps need a restart.

The files are written to `~/.local/share/icons` by `roudix-icons-noctalia` (about 80 MB). It can be run by hand.

## How the static icons are made

1. **Brand logos** (simple-icons), recentred and recoloured with the orange gradient.
2. **Brands missing from simple-icons** (VS Code, Slack, Edge, Office…), redrawn by hand.
3. **Other apps**: the original Tela (or Papirus) icon, remapped to a brown → orange → cream ramp inside the tile.
   `tools/unplate_imported.py` then removes the inherited background disc or square where it is unambiguous, and
   `tools/brighten_dim.py` brightens glyphs that were unreadable on the dark tile.
4. Generic names without a usable source get a Lucide glyph.

| Folder | Content |
|---|---|
| `scalable/apps` | brand logos, converted icons, generic glyphs |
| `scalable/places` | Roudix folders, home, desktop, trash, network, Roudix logo |
| `scalable/mimetypes` | Roudix pages, one glyph per file family |
| `scalable/devices`, `scalable/categories` | hardware and category icons |
| `16x16`, `22x22`, `24x24` | interface, panel, status and symbolic icons |
| `dux/` | fork of [Dux Icons](https://github.com/duxlabs-dev/dux-icons) (MIT), the on-login generator. Required to build |

Aliases are symlinks. `mapping.json` lists where each app icon comes from.

## Interface icons

About 350 of the most visible names (navigation, editing, files, media, volume, network, battery, Bluetooth,
notifications, session, weather) are drawn with **Lucide**. The rest are the Papirus 16/22/24 px sets recoloured in
Roudix orange. Lucide strokes are converted to filled paths, because GTK forces a `fill` on symbolic icons.
GTK also recolours symbolic icons with the text colour of your GTK theme, so they can look white there.

## Compatibility notes

* **Qt / KDE** ignore nested `<svg>` elements. Place glyphs with `<g transform>` (`tools/flatten_nested_svg.py`).
* **COSMIC** names are covered; check with `python3 tools/check_cosmic.py <cosmic-icons>`.

## Regenerating

Python dependencies: `svgelements lxml cairosvg pillow picosvg`.

```sh
python3 tools/build_roudix.py <Tela> <simple-icons/package> <lucide-static/package> <roudix-logo.svg> <out> [<Papirus>/64x64/apps]
python3 tools/extras.py
python3 tools/extras_apps.py <simple-icons/package> <lucide-static/package>
python3 tools/extras_complete.py <Tela> <Papirus>/64x64/apps
python3 tools/extras_missing.py <lucide-static/package> <simple-icons/package> <Papirus>/Papirus-Dark
python3 tools/add_papirus_ui.py <papirus-icon-theme>
python3 tools/add_papirus_symbolic.py <papirus-icon-theme>
python3 tools/add_folder_colors.py
python3 tools/add_papirus_gaps.py <folder holding Papirus/ Papirus-Dark/ Papirus-Light/>
python3 tools/add_cosmic.py <papirus-icon-theme>
python3 tools/add_lucide_ui.py <lucide-static/package>   # after all the above
python3 tools/unplate_imported.py
python3 tools/brighten_dim.py
```

## Licenses

**Part of the theme is GPL-3.0** (icons converted from Tela / Papirus, Papirus interface icons). Other parts are MIT,
ISC, CC0 and Apache-2.0. Details in `LICENSES.md`.
