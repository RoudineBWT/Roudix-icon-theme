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
        default = roudix-icon-theme;
      });

      overlays.default = final: _prev: {
        roudix-icon-theme = final.callPackage ./default.nix { };
      };
    };
}
