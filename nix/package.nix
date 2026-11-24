{
  lib,
  buildGoModule,
  wrapGAppsHook3,
  copyDesktopItems,
  makeDesktopItem,
  gtk3,
  gdk-pixbuf,
  pango,
  cairo,
  glib,
  atk,
  libsecret,
  libpulseaudio,
  alsa-lib,
  libayatana-appindicator,
  libdbusmenu-gtk3,
  libX11,
  libepoxy,
  libGL,
  gtk-layer-shell,
  gsettings-desktop-schemas,
  hicolor-icon-theme,
  source ? lib.cleanSource ../.,
}: let
  app = builtins.fromJSON (builtins.readFile "${source}/mygo.json");
  pname = app.slug;

  # MyGo loads these at run time with purego instead of linking them, so a
  # plain RPATH is not enough: the wrapper puts them on LD_LIBRARY_PATH.
  runtimeLibs = [
    gtk3
    gdk-pixbuf
    pango
    cairo
    glib
    atk
    libsecret
    libpulseaudio
    alsa-lib
    libayatana-appindicator
    libdbusmenu-gtk3
    libX11
    libepoxy
    libGL
    gtk-layer-shell
  ];
in
  buildGoModule {
    inherit pname;
    src = source;
    version = app.version;

    # Updated with `nix build` after a dependency change; see the README.
    vendorHash = "sha256-52gVpgeF0NmKRHqQKlX/fmrV6SVPCKDz7k8snHUmGeM=";

    env.CGO_ENABLED = "0";

    # Only the app's main package, not icon/, scripts/sherpa/ and the like.
    subPackages = ["."];
    tags = ["mygo_noinspector"];

    # The same metadata `mygo build` links into a release build. Updates are
    # deliberately left out: Nix owns the installation.
    ldflags = [
      "-s"
      "-w"
      "-X"
      "github.com/egoist/mygo.production=1"
      "-X"
      "github.com/egoist/mygo.packageVersion=${app.version}"
      "-X"
      "github.com/egoist/mygo.packageIdentifier=${app.identifier}"
      "-X"
      (lib.escapeShellArg "github.com/egoist/mygo.packageName=${app.name}")
    ];

    nativeBuildInputs = [
      wrapGAppsHook3
      copyDesktopItems
    ];

    buildInputs =
      runtimeLibs
      ++ [
        gsettings-desktop-schemas
        hicolor-icon-theme
      ];

    desktopItems = [
      (makeDesktopItem {
        name = pname;
        desktopName = app.name;
        comment = app.linux.comment or "第三方网易云音乐桌面客户端";
        exec = pname;
        icon = pname;
        categories = app.linux.categories or ["AudioVideo" "Audio" "Player"];
        terminal = false;
      })
    ];

    postInstall = ''
      # Go keeps the module name for imports; installed binaries use the app slug.
      mv $out/bin/rookie-music $out/bin/${pname}
      test -x $out/bin/${pname}
      install -Dm644 ${source}/resources/milkfrog.png \
        $out/share/icons/hicolor/1024x1024/apps/${pname}.png
    '';

    preFixup = ''
      gappsWrapperArgs+=(
        --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath runtimeLibs}"
      )
    '';

    # The suite includes GUI and live-network tests that the build sandbox
    # cannot run.
    doCheck = false;

    passthru.runtimeLibs = runtimeLibs;

    meta = {
      description = "Third-party NetEase Cloud Music desktop client built with MyGo";
      homepage = "https://github.com/Beriholic/rookie-music";
      license = lib.licenses.agpl3Only;
      mainProgram = pname;
      platforms = [
        "x86_64-linux"
        "aarch64-linux"
      ];
    };
  }
