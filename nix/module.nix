{self}: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.milkfrog-music;
  system = pkgs.stdenv.hostPlatform.system;
in {
  imports = [
    # The built-in engine needs no external tools, so the option went away.
    # Keeping it as a removal turns a hard eval error into a readable message.
    (lib.mkRemovedOptionModule ["programs" "milkfrog-music" "youtubeSupport"]
      "YouTube fallback needs no external tools any more; remove the option.")
  ];

  options.programs.milkfrog-music = {
    enable = lib.mkEnableOption "the MilkFrog Music desktop client";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${system}.default;
      defaultText = lib.literalExpression "inputs.milkfrog-music.packages.${system}.default";
      description = "The MilkFrog Music package to install.";
    };

    enableKeyring = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = ''
        Whether to enable GNOME Keyring, which provides the Secret Service
        that the app keeps the NetEase login session in. Disable this if
        another Secret Service provider (such as KWallet) is already in use.
      '';
    };

  };

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [cfg.package];

    services.gnome.gnome-keyring.enable = lib.mkDefault cfg.enableKeyring;
  };
}
