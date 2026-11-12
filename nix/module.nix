{self}: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.mygo-cloudmusic;
  system = pkgs.stdenv.hostPlatform.system;
in {
  options.programs.mygo-cloudmusic = {
    enable = lib.mkEnableOption "the MyGo 云音乐 desktop client";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${system}.default;
      defaultText = lib.literalExpression "inputs.mygo-cloudmusic.packages.${system}.default";
      description = "The MyGo 云音乐 package to install.";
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
        Whether to install yt-dlp and ffmpeg, which the app uses as a
        fallback source when a song is unavailable on NetEase.
      '';
    };
  };

  config = lib.mkIf cfg.enable {
    environment.systemPackages =
      [cfg.package]
      ++ lib.optionals cfg.youtubeSupport [
        pkgs.yt-dlp
        pkgs.ffmpeg
      ];

    services.gnome.gnome-keyring.enable = lib.mkDefault cfg.enableKeyring;
  };
}
