# Generates the on-login themes in $DATA/icons. Called by roudix-icons-regen (see default.nix).
#
#   <base>-Auto    fallback of the static theme: apps it does not draw (tinted), Roudix folders
#   <base>-Tinted  every installed app in tones of orange, details kept
#   <base>-Themed  every installed app as a flat one-colour glyph
#   <base>-Color   every installed app in its original colours
# with <base> = Roudix (dark tiles) or Roudix-Light (cream tiles). The last three inherit <base>
# for everything else (folders, file types, interface icons).
#
# Environment: GEN (generator), THEMES (static themes), PALETTES, COLOR_APPS (space separated),
#              DATA (optional, default $XDG_DATA_HOME or ~/.local/share)
#
# Does nothing when neither the theme nor the installed apps changed; --force redraws anyway.
set -eu
DATA=${DATA:-${XDG_DATA_HOME:-$HOME/.local/share}}

generate() { # <name> <palette> <style>
  "$GEN" --out "$DATA/icons/$1" --name "$1" --palette "$PALETTES/$2.json" \
    --shape rounded --gradient --highlight --app-style "$3" --no-folder-colors
}

inherit() { # <name> <parents>
  sed -i "s/^Inherits=.*/Inherits=$2/" "$DATA/icons/$1/index.theme"
}

repaint_grey() { # <name> <colour> : grey symbolic glyphs would be unreadable on the tile
  find "$DATA/icons/$1/scalable/apps" -maxdepth 1 -type f -name '*.svg' ! -name 'dev.duxlabs*' \
    -exec sed -i -E "s/#(444444|444|241f31|2e3436|bebebe)\\b/$2/Ig" {} +
}

keep_colour() { # <name> <palette> : apps listed in COLOR_APPS keep their original colours
  [ -n "${COLOR_APPS:-}" ] || return 0
  tmp=$(mktemp -d)
  "$GEN" --out "$tmp/color" --name color --palette "$PALETTES/$2.json" \
    --shape rounded --gradient --highlight --app-style color --no-folder-colors >/dev/null
  for app in $COLOR_APPS; do
    for f in "$tmp"/color/*/apps/"$app".svg; do
      [ -e "$f" ] || continue
      cp --remove-destination "$f" "$DATA/icons/$1/${f#"$tmp"/color/}"
    done
  done
  rm -rf "$tmp"
}

fingerprint() { # theme version (store paths, options) + installed apps and the icon each one names
  printf '%s\n' "$0" "$GEN" "$THEMES" "$PALETTES" "${COLOR_APPS:-}"
  printf '%s\n' "$DATA:${XDG_DATA_DIRS:-}" | tr ':' '\n' | awk 'NF && !seen[$0]++' | while IFS= read -r dir; do
    for f in "$dir"/applications/*.desktop "$dir"/applications/*/*.desktop; do
      [ -f "$f" ] || continue
      printf '%s %s\n' "${f##*/applications/}" "$(sed -n '/^Icon=/{p;q}' "$f")"
    done
  done | LC_ALL=C sort -u
}

stamp_file=$DATA/icons/.roudix-icons.stamp
stamp=$(fingerprint | sha256sum | cut -d' ' -f1)
if [ "${1:-}" != --force ] && [ "$(cat "$stamp_file" 2>/dev/null || true)" = "$stamp" ]; then
  complete=1
  for base in Roudix Roudix-Light; do
    for kind in Auto Tinted Themed Color; do
      [ -f "$DATA/icons/$base-$kind/index.theme" ] || complete=
    done
  done
  if [ -n "$complete" ]; then
    echo "roudix-icons-regen: nothing changed"
    exit 0
  fi
fi

for base in Roudix Roudix-Light; do
  case $base in
    Roudix) palette=auto-dark;  glyph='#FF8C42' ;;
    *)      palette=auto-light; glyph='#E0661A' ;;
  esac

  # fallback theme, with the Roudix folders instead of the generated ones
  auto=$base-Auto
  generate "$auto" "$palette" tinted
  inherit "$auto" "Adwaita,breeze,hicolor"
  keep_colour "$auto" "$palette"
  rm -rf "$DATA/icons/$auto"/*/places
  mkdir -p "$DATA/icons/$auto/scalable"
  cp -a "$THEMES/$base/scalable/places" "$DATA/icons/$auto/scalable/places"
  chmod -R u+w "$DATA/icons/$auto/scalable/places"

  # selectable variants: only the apps, the rest comes from the static theme
  for style in tinted themed color; do
    case $style in tinted) name=$base-Tinted ;; themed) name=$base-Themed ;; color) name=$base-Color ;; esac
    generate "$name" "$palette" "$style"
    inherit "$name" "$base,Adwaita,breeze,hicolor"
    case $style in
      tinted) keep_colour "$name" "$palette" ;;
      themed) repaint_grey "$name" "$glyph" ;;
    esac
    find "$DATA/icons/$name" -mindepth 2 -maxdepth 2 -type d ! -name apps -exec rm -rf {} +
  done
done

# written last: an interrupted run is redone next time
printf '%s\n' "$stamp" > "$stamp_file"
