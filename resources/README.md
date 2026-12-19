# Shared app resources

- `milkfrog.svg`: the year-round logo used by the website.
- `milkfrog.png`: 1024×1024 RGBA app artwork for 0.4, with transparent
  rounded corners. Replace this PNG directly when changing the seasonal icon.
  `python3 scripts/make-icons.py` resizes it for `internal/app/tray/tray.png`
  and rebuilds the website's icons separately from the SVG (needs resvg or
  nix, and Pillow). `mygo.json` selects it for packaged apps, including macOS.
  Android playback notifications reuse the packaged application icon (while
  keeping the song's cover as album artwork). `go run ./icon/tray` separately draws
  the menu bar's template icon in black on transparent from signed distances.
- `glow-atlas.png`: original 896×896 particle sprite sheet, shared by desktop
  lyrics and the phone mini player. `resources.GlowAtlas()` loads it once;
  `resources.GlowFrame()` selects its 21 diffusion frames. Keep the source alpha
  and animation frames unchanged. Provenance and permission are recorded in
  `docs/lyrics-island.md`.
