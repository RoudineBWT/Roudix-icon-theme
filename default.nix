# roudix-icon-theme — the native Roudix icon theme: `Roudix` (dark tiles) and
# `Roudix-Light` (cream tiles).
#
# Unlike Papirus-Roudix / Tela-Roudix (modules/system/desktop/icon-theme.nix),
# which only recolour a few stock icons, this one is drawn for Roudix: brand
# logos recoloured into the Roudix tile, Tela / Papirus app icons converted to
# the Roudix palette, Roudix folders, file-type pages, device and category
# icons, and the Roudix logo as `start-here`. See README.md for the details
# and LICENSES.md for the (mixed) licences — the icons converted from Tela /
# Papirus are GPL-3.0.
#
# COSMIC names (tools/add_cosmic.py: symbolic aliases, emblems, preferences-*, file types) are covered too
# (tools/check_cosmic.py reports 0 missing).
#
# UI icons (go-previous, edit-find, audio-volume-*, tray/panel...) are Papirus-Dark /
# Papirus-Light's 16/22/24 px monochrome actions/panel/status sets, embedded as-is
# (tools/add_papirus_ui.py). The theme no longer falls back to Papirus: what it
# did not draw is now in the theme or generated.
#   * folder colours (folder-<colour>[-<type>], user-<colour>-*): derived from the
#     Roudix folders (tools/add_folder_colors.py);
#   * animations, emotes, sync emblems, speaker devices...: copied from Papirus and
#     recoloured (tools/add_papirus_gaps.py);
#   * every other installed app (Zed, Stremio, Helium...): framed at login by
#     `roudix-icons-regen`, which runs the Dux Icons generator (fork in ./dux) in the
#     Roudix tile style into ~/.local/share/icons/Roudix-Auto (Roudix-Light-Auto),
#     the first thing Roudix inherits from. Papirus / Adwaita are only read by
#     the generator as a source of app glyphs.
#
# `importedApps = false` drops the ~700 app icons converted from Tela / Papirus
# (GPL-3.0, see LICENSES.md): those apps are then drawn by the generator too.
#
#   nix build .#roudix-icon-theme   # -> result/share/icons/{Roudix,Roudix-Light}
#
# Regenerate the SVGs (needs Tela, Papirus, simple-icons and lucide-static
# checked out): see tools/build_roudix.py and README.md.
{ lib
, stdenvNoCC
, buildGoModule
, runtimeShell
, python3
, papirus-icon-theme
, adwaita-icon-theme
, importedApps ? true
}:

let
  # Dux Icons (MIT), used as an on-login generator of the Roudix-Auto themes.
  generator = buildGoModule {
    pname = "roudix-icons-auto";
    version = "2.0";
    src = ./dux;
    vendorHash = null;           # the Go module has no dependencies
    subPackages = [ "cmd/dux-icons" ];
    doCheck = false;
    postInstall = "mv $out/bin/dux-icons $out/bin/roudix-icons-auto";
    meta.license = lib.licenses.mit;
  };

  vendorDirs = lib.makeSearchPath "share" [ papirus-icon-theme adwaita-icon-theme ];

  variants = [
    { name = "Roudix-Auto";       palette = ./palettes/auto-dark.json; }
    { name = "Roudix-Light-Auto"; palette = ./palettes/auto-light.json; }
  ];

  # Apps kept in their original colours on the Roudix tile (icon names, case-sensitive).
  # Every other app is "tinted": repainted in tones between the tile and the glyph colour,
  # which keeps its details ("themed", a flat one-colour glyph, loses them).
  colorApps = [
    "dev.noctalia.luciole"
  ];

  # Same tile as the static theme (dark #2a211b / cream #f6ede3, rounded square).
  genWith = out: v: style: ''
    ${generator}/bin/roudix-icons-auto --out "${out}" --name "${v.name}" \
      --palette ${v.palette} --shape rounded --gradient --highlight \
      --app-style ${style} --no-folder-colors || exit 1
  '';

  gen = dir: v: ''
    ${genWith "${dir}/${v.name}" v "tinted"}
    sed -i 's/^Inherits=.*/Inherits=Adwaita,breeze,hicolor/' "${dir}/${v.name}/index.theme"
    tmp=$(mktemp -d)
    ${genWith "$tmp/color" v "color"}
    for app in ${lib.escapeShellArgs colorApps}; do
      for f in "$tmp"/color/*/apps/"$app".svg; do
        [ -e "$f" ] || continue
        cp --remove-destination "$f" "${dir}/${v.name}/''${f#"$tmp"/color/}"
      done
    done
    rm -rf "$tmp"
  '';
in
stdenvNoCC.mkDerivation {
  pname = "roudix-icon-theme";
  version = "2.0";

  src = ./.;

  nativeBuildInputs = lib.optional (!importedApps) python3;

  dontConfigure = true;
  dontBuild = true;

  installPhase = ''
    runHook preInstall

    mkdir -p "$out/share/icons" "$out/bin"
    # -a keeps the alias symlinks (relative, inside the same folder).
    cp -a Roudix Roudix-Light "$out/share/icons/"
    chmod -R u+w "$out/share/icons"
    ${lib.optionalString (!importedApps) ''
      python3 tools/strip_imported_apps.py mapping.json "$out/share/icons"
    ''}
    # Roudix first, then the generated tiles for apps it does not know.
    sed -i 's/^Inherits=.*/Inherits=Roudix-Auto,Adwaita,breeze,hicolor/' \
      "$out/share/icons/Roudix/index.theme"
    sed -i 's/^Inherits=.*/Inherits=Roudix-Light-Auto,Adwaita,breeze,hicolor/' \
      "$out/share/icons/Roudix-Light/index.theme"

    # Run at login (home-manager service) or by hand.
    cat > "$out/bin/roudix-icons-regen" <<'EOF'
    #!${runtimeShell}
    # Frames the apps installed right now, in the Roudix tile style:
    # ~/.local/share/icons/Roudix-Auto and Roudix-Light-Auto. Safe to re-run.
    data=$XDG_DATA_HOME
    [ -n "$data" ] || data=$HOME/.local/share
    # a systemd user service does not always carry the NixOS profile dirs
    export XDG_DATA_DIRS="$XDG_DATA_DIRS:/run/current-system/sw/share:/etc/profiles/per-user/$(id -un)/share:$HOME/.nix-profile/share:/var/lib/flatpak/exports/share:$data/flatpak/exports/share:${vendorDirs}"
    ${lib.concatMapStrings (gen "$data/icons") variants}
    EOF
    chmod +x "$out/bin/roudix-icons-regen"

    runHook postInstall
  '';

  passthru = {
    themeName = "Roudix";
    themeNameLight = "Roudix-Light";
  };

  meta = {
    description = "Native Roudix icon theme (dark and light tiles, orange glyphs), with Dux Icons as fallback for unknown apps";
    # gpl3Only stays even without imported apps: the Papirus UI / gap icons are GPL-3.0 too.
    license = with lib.licenses; [ mit gpl3Only cc0 isc asl20 ];  # asl20: Material marks in ./dux, see dux/NOTICE
    platforms = lib.platforms.all;
    mainProgram = "roudix-icons-regen";
  };
}
