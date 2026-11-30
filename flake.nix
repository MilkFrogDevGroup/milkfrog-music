{
  description = "Nix flake for MilkFrog Music, a third-party NetEase Cloud Music client built with MyGo";

  # The repository is public: fetch it straight from GitHub
  # (see the Nix section of README.md).
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = {
    self,
    nixpkgs,
  }: let
    systems = [
      "x86_64-linux"
      "aarch64-linux"
      "x86_64-darwin"
      "aarch64-darwin"
    ];

    forAllSystems = nixpkgs.lib.genAttrs systems;
    pkgsFor = system: nixpkgs.legacyPackages.${system};
  in {
    packages = forAllSystems (
      system: let
        package = (pkgsFor system).callPackage ./nix/package.nix {};
      in {
        default = package;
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
        default = pkgs.mkShell ({
          packages = with pkgs; [
            go
            gopls
            gotools
            alejandra
          ];
        } // pkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
          # MyGo loads GTK and the rest with purego, so `go tool mygo dev`
          # needs them on LD_LIBRARY_PATH too. macOS takes its frameworks
          # from the system.
          buildInputs = package.passthru.runtimeLibs;
          shellHook = ''
            export LD_LIBRARY_PATH="${pkgs.lib.makeLibraryPath package.passthru.runtimeLibs}''${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
          '';
        });
      }
    );

    formatter = forAllSystems (system: (pkgsFor system).alejandra);

    overlays.default = final: _prev: {
      milkfrog-music = final.callPackage ./nix/package.nix {};
    };

    nixosModules.default = import ./nix/module.nix {inherit self;};
  };
}
