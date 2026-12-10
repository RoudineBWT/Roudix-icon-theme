{
  description = "Roudix icon theme (Roudix / Roudix-Light)";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = f:
        nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (pkgs: rec {
        roudix-icon-theme = pkgs.callPackage ./default.nix { };
        # Same themes without the ~700 app icons converted from Tela / Papirus
        # (GPL-3.0): those apps are drawn at login by roudix-icons-regen (Dux).
        roudix-icon-theme-no-imports = pkgs.callPackage ./default.nix { importedApps = false; };
        default = roudix-icon-theme;
      });

      homeManagerModules.noctalia = import ./nix/noctalia.nix self;

      overlays.default = final: _prev: {
        roudix-icon-theme = final.callPackage ./default.nix { };
        roudix-icon-theme-no-imports = final.callPackage ./default.nix { importedApps = false; };
      };
    };
}
