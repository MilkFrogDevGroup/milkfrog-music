{
  lib,
  stdenv,
  buildGoModule,
  pkgs,
  source ? lib.cleanSource ../.,
}: let
  app = builtins.fromJSON (builtins.readFile "${source}/mygo.json");
  pname = app.slug;

  # MyGo loads these at run time with purego instead of linking them, so a
  # plain RPATH is not enough: the wrapper puts them on LD_LIBRARY_PATH. The
  # macOS build takes its frameworks from the system and needs none of them.
  runtimeLibs = with pkgs; [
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
  buildGoModule ({
      inherit pname;
      src = source;
      version = app.version;

      # Updated with `nix build` after a dependency change; every platform
      # asks for the same module set, so one hash covers them all.
      vendorHash = "sha256-JLfFSdyjdmwvp493Kr5HgGKrC4Gj877BF6ZMqejui+Y=";

      # Patch the vendored source after configurePhase has copied goModules.
      #
      # buildGoModule hands this hook to the fixed-output go-modules
      # derivation as well, and there it runs at the top of buildPhase --
      # before `go mod vendor` has created vendor/, so the chmod would fail
      # with "No such file or directory" and no vendorHash to show for it.
      # Cleared below in overrideModAttrs: the modules derivation only has to
      # record the pristine module set, patching happens in the real build.
      preBuild = ''
        chmod -R u+w vendor/github.com/egoist/mygo
        for fix in patches/*.patch; do
          patch --batch --fuzz=0 -d vendor/github.com/egoist/mygo -p1 < "$fix"
        done
      '';

      env.CGO_ENABLED = "0";

      postInstall =
        ''
          mkdir -p $out/share/licenses/${pname}
          install -m644 ${source}/resources/{Desktop-Audio-Notices.md,go-aac-*.txt,go-m4a-MIT.txt,go-mp3-MIT.txt,simd-MIT.txt} \
            $out/share/licenses/${pname}/
        ''
        + lib.optionalString stdenv.hostPlatform.isLinux ''
          test -x $out/bin/${pname}
          install -Dm644 ${source}/resources/milkfrog.png \
            $out/share/icons/hicolor/1024x1024/apps/${pname}.png
        '';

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

      # The suite includes GUI and live-network tests that the build sandbox
      # cannot run.
      doCheck = false;

      # `preBuild` above is meaningless in the modules derivation (see there);
      # blank it out, and keep the Linux-only library list in the same
      # attribute because `//` merges passthru shallowly.
      passthru =
        {
          overrideModAttrs = _final: _previous: {
            preBuild = "";
          };
        }
        // lib.optionalAttrs stdenv.hostPlatform.isLinux {
          inherit runtimeLibs;
        };

      meta = {
        description = "Third-party NetEase Cloud Music desktop client built with MyGo";
        homepage = "https://github.com/MilkFrogDevGroup/milkfrog-music";
        license = lib.licenses.agpl3Only;
        mainProgram = pname;
        platforms = [
          "x86_64-linux"
          "aarch64-linux"
          "x86_64-darwin"
          "aarch64-darwin"
        ];
      };
    }
    // lib.optionalAttrs stdenv.hostPlatform.isLinux {
      nativeBuildInputs = [
        pkgs.wrapGAppsHook3
        pkgs.copyDesktopItems
      ];

      buildInputs =
        runtimeLibs
        ++ [
          pkgs.gsettings-desktop-schemas
          pkgs.hicolor-icon-theme
        ];

      desktopItems = [
        (pkgs.makeDesktopItem {
          name = pname;
          desktopName = app.name;
          comment = app.linux.comment or "第三方网易云音乐桌面客户端";
          exec = pname;
          icon = pname;
          categories = app.linux.categories or ["AudioVideo" "Audio" "Player"];
          terminal = false;
        })
      ];

      preFixup = ''
        gappsWrapperArgs+=(
          --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath runtimeLibs}"
        )
      '';
    })
