# Shared app resources

- `logo.png`: original supplied frog artwork, kept unchanged.
- `milkfrog.png`: 1024×1024 RGBA app icon. Rebuild with
  `python3 scripts/make-app-icon.py` from the repository root (requires FFmpeg
  and FFprobe). The script removes only edge-connected white padding, crops the
  artwork to a square and retains its rounded corners as transparency.
  `mygo.json` selects it for packaged apps, including macOS. Android playback
  notifications reuse the packaged application icon (while keeping the song's
  cover as album artwork); the old record icon
  files and `icon/` generator are retained as legacy artwork.
- `glow-atlas.png`: original 896×896 particle sprite sheet, shared by desktop
  lyrics and the phone mini player. `resources.GlowAtlas()` loads it once;
  `resources.GlowFrame()` selects its 21 diffusion frames. Keep the source alpha
  and animation frames unchanged. Provenance and permission are recorded in
  `docs/lyrics-island.md`.
