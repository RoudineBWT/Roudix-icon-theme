#!/usr/bin/env bash
# Usage: ./migrate.sh <repo Roudix> <dossier du nouveau repo>
# Copie le thème actuel (pkgs/roudix-icon-theme) + ce squelette dans le nouveau repo.
set -euo pipefail

ROUDIX="${1:?chemin du repo Roudix}"
DST="${2:?dossier du nouveau repo}"
THEME="$ROUDIX/pkgs/roudix-icon-theme"
HERE="$(cd "$(dirname "$0")" && pwd)"

[ -d "$THEME/Roudix" ] || { echo "introuvable : $THEME/Roudix" >&2; exit 1; }
[ -e "$DST/Roudix" ]   && { echo "$DST contient déjà le thème, abandon" >&2; exit 1; }

mkdir -p "$DST/.github/workflows" "$DST/assets/palette" "$DST/assets/logo"

# Thème + tools + README/LICENSES (cp -a garde les symlinks d'alias)
cp -a "$THEME/." "$DST/"

# Squelette : écrase l'ancien default.nix
cp "$HERE/flake.nix" "$HERE/default.nix" "$HERE/.gitignore" "$DST/"
cp "$HERE/.github/workflows/build.yml" "$DST/.github/workflows/"

# Palette + logo lus par les scripts de tools/ (ils les cherchaient dans le monorepo)
cp "$ROUDIX/assets/palette/Roudix.json"  "$DST/assets/palette/"
cp "$ROUDIX/assets/logo/roudix-logo.svg" "$DST/assets/logo/"
sed -i 's#"\.\.", "\.\.", "\.\.", "assets", "palette"#"..", "assets", "palette"#' "$DST"/tools/add_*.py

echo "ok -> $DST"
echo "ensuite : cd $DST && nix flake lock && git init -b main && git add -A && git commit -m 'Import roudix-icon-theme'"
