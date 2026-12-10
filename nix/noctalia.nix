# Home Manager module: keep Roudix-Noctalia in step with the Noctalia (v5) palette.
self:
{ config, lib, pkgs, ... }:
let
  cfg = config.programs.roudix-icons.noctalia;
in
{
  options.programs.roudix-icons.noctalia = {
    enable = lib.mkEnableOption "the Roudix-Noctalia icon theme, repainted when the Noctalia palette changes";
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.roudix-icon-theme;
      defaultText = lib.literalExpression "roudix-icon-theme";
      description = "Roudix icon theme package providing roudix-icons-noctalia.";
    };
  };

  config = lib.mkIf cfg.enable {
    home.packages = [ cfg.package ];

    xdg.configFile."noctalia/templates/roudix-icons.tmpl".text = ''
      mode={{mode}}
      tile={{colors.surface_container.default.hex}}
      tile_high={{colors.surface_container_highest.default.hex}}
      primary={{colors.primary.default.hex}}
      on_surface={{colors.on_surface.default.hex}}
    '';

    xdg.configFile."noctalia/52-roudix-icons.toml".text = ''
      [theme.templates.user.roudix_icons]
      input_path  = "~/.config/noctalia/templates/roudix-icons.tmpl"
      output_path = "~/.config/noctalia/generated/roudix-icons.conf"
      post_hook   = "${cfg.package}/bin/roudix-icons-noctalia"
    '';

    # First build, so the theme can be selected before the first palette change.
    home.activation.roudixIconsNoctalia = lib.hm.dag.entryAfter [ "writeBoundary" ] ''
      run ${cfg.package}/bin/roudix-icons-noctalia || true
    '';
  };
}
