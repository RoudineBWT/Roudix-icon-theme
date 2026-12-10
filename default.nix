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
#   * every other installed app (Zed, Stremio, Helium...): drawn at login by
#     `roudix-icons-regen` (tools/regen-icons.sh), which runs the Dux Icons generator (fork
#     in ./dux) into ~/.local/share/icons: the Roudix-Auto fallback plus the selectable
#     Roudix-Tinted / -Themed / -Color variants (and their Roudix-Light twins).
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
, glib
, dconf
, gsettings-desktop-schemas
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

  # Apps kept in their original colours in the tinted themes (icon names, case-sensitive).
  colorApps = [
    "dev.noctalia.luciole"
  ];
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

    # Run at login (home-manager service) or by hand: see tools/regen-icons.sh.
    cat > "$out/bin/roudix-icons-regen" <<EOF
    #!${runtimeShell}
    # Draws the apps installed right now: Roudix[-Light]-{Auto,Tinted,Themed,Color}. Safe to re-run.
    data=\''${XDG_DATA_HOME:-\$HOME/.local/share}
    # a systemd user service does not always carry the NixOS profile dirs
    export XDG_DATA_DIRS="\''${XDG_DATA_DIRS:-}:/run/current-system/sw/share:/etc/profiles/per-user/\$(id -un)/share:\$HOME/.nix-profile/share:/var/lib/flatpak/exports/share:\$data/flatpak/exports/share:${vendorDirs}"
    export GEN=${generator}/bin/roudix-icons-auto THEMES=$out/share/icons PALETTES=${./palettes}
    export COLOR_APPS=${lib.escapeShellArg (lib.concatStringsSep " " colorApps)}
    exec ${runtimeShell} ${./tools/regen-icons.sh} "\$@"
    EOF
    chmod +x "$out/bin/roudix-icons-regen"

    # Run by the Noctalia template (nix/noctalia.nix): Roudix repainted with the live palette.
    cat > "$out/bin/roudix-icons-noctalia" <<EOF
    #!${runtimeShell}
    data=\''${XDG_DATA_HOME:-\$HOME/.local/share}
    export XDG_DATA_DIRS="\''${XDG_DATA_DIRS:-}:/run/current-system/sw/share:/etc/profiles/per-user/\$(id -un)/share:\$HOME/.nix-profile/share:/var/lib/flatpak/exports/share:\$data/flatpak/exports/share:${vendorDirs}"
    export GEN=${generator}/bin/roudix-icons-auto THEMES=$out/share/icons
    export GSETTINGS_SCHEMA_DIR=${gsettings-desktop-schemas}/share/gsettings-schemas/${gsettings-desktop-schemas.name}/glib-2.0/schemas
    export GIO_EXTRA_MODULES=${dconf.lib}/lib/gio/modules GSETTINGS=${glib.bin}/bin/gsettings
    exec ${python3}/bin/python3 ${./tools/noctalia_sync.py}
    EOF
    chmod +x "$out/bin/roudix-icons-noctalia"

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
