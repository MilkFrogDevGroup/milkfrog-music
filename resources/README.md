# Shared app resources

- `milkfrog.svg`: the app logo, and the only artwork an icon is drawn from.
  Hand it to anything that needs the logo at another size.
- `milkfrog.png`: 1024×1024 RGBA app icon, rendered from the SVG with the
  rounded corners macOS gives one. Rebuild it, and the website's icons and
  `internal/app/tray/tray.png` with it, by running
  `python3 scripts/make-icons.py` from the repository root (needs resvg, or
  nix, and Pillow). `mygo.json` selects it for packaged apps, including macOS.
  Android playback notifications reuse the packaged application icon (while
  keeping the song's cover as album artwork). The menu bar's template icon is
  the one raster here that is not rendered from the SVG: `go run ./icon/tray`
  draws it, black on transparent, from signed distances.
- `glow-atlas.png`: original 896×896 particle sprite sheet, shared by desktop
  lyrics and the phone mini player. `resources.GlowAtlas()` loads it once;
  `resources.GlowFrame()` selects its 21 diffusion frames. Keep the source alpha
  and animation frames unchanged. Provenance and permission are recorded in
  `docs/lyrics-island.md`.
