{self}: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.milkfrog-music;
  system = pkgs.stdenv.hostPlatform.system;
in {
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

    youtubeSupport = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = ''
        Whether to install yt-dlp and Deno for the YouTube audio fallback.
        FFmpeg is not needed to play a directly downloaded AAC track.
      '';
    };
  };

  config = lib.mkIf cfg.enable {
    environment.systemPackages =
      [cfg.package]
      ++ lib.optionals cfg.youtubeSupport [
        pkgs.yt-dlp
        pkgs.deno
      ];

    services.gnome.gnome-keyring.enable = lib.mkDefault cfg.enableKeyring;
  };
}
