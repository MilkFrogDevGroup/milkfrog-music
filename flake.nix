{
  description = "Nix flake for MilkFrog Music, a third-party NetEase Cloud Music client built with MyGo";

  # This is a private repository. Fetch it from a local clone, over SSH, or
  # with a gh token (see the NixOS section of README.md).
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = {
    self,
    nixpkgs,
  }: let
    systems = [
      "x86_64-linux"
      "aarch64-linux"
    ];

    forAllSystems = nixpkgs.lib.genAttrs systems;
    pkgsFor = system: nixpkgs.legacyPackages.${system};
  in {
    packages = forAllSystems (
      system: let
        package = (pkgsFor system).callPackage ./nix/package.nix {};
      in {
        default = package;
        rookie-music = package; # Compatibility with existing flake consumers.
        milkfrog-music = package;
      }
    );

    apps = forAllSystems (system: {
      default = {
        type = "app";
        program = nixpkgs.lib.getExe self.packages.${system}.default;
        meta.description = "Run MilkFrog Music";
      };
    });

    checks = forAllSystems (system: {
      inherit (self.packages.${system}) default;
    });

    devShells = forAllSystems (
      system: let
        pkgs = pkgsFor system;
        package = self.packages.${system}.default;
      in {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go
            gopls
            gotools
            alejandra
          ];

          # MyGo loads GTK and the rest with purego, so `go tool mygo dev`
          # needs them on LD_LIBRARY_PATH too.
          buildInputs = package.passthru.runtimeLibs;
          shellHook = ''
            export LD_LIBRARY_PATH="${pkgs.lib.makeLibraryPath package.passthru.runtimeLibs}''${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
          '';
        };
      }
    );

    formatter = forAllSystems (system: (pkgsFor system).alejandra);

    overlays.default = final: _prev: {
      rookie-music = final.callPackage ./nix/package.nix {};
    };

    nixosModules.default = import ./nix/module.nix {inherit self;};
  };
}
