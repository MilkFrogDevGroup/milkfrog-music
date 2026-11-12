# Bundled typefaces

JetBrains Mono Regular, pinned to upstream tag **v2.304** (not a latest-version claim).

- Source: https://github.com/JetBrains/JetBrainsMono/tree/v2.304
- Font: fonts/ttf/JetBrainsMono-Regular.ttf, unmodified.
- SHA-256: a0bf60ef0f83c5ed4d7a75d45838548b1f6873372dfac88f71804491898d138f
- License: SIL Open Font License 1.1; full text in ../../../../resources/JetBrainsMono-OFL.txt.
- The font is embedded in this app, not installed on the system. The license ships alongside built executables via MyGo resources.
- Latin/numbers use JetBrains Mono; Chinese/Japanese fall through to embedded LXGW WenKai, then Windows fallback for missing glyphs.

## LXGW WenKai Regular v1.530

- Official source: https://github.com/lxgw/LxgwWenKai/releases/tag/v1.530
- Asset: LXGWWenKai-Regular.ttf, unmodified (25,928,940 bytes).
- SHA-256: 2d73eea94ad808999d90c0000c239a84a33b09d4bc6ab6c5b8bbf1eda8a7fc8b
- License: SIL Open Font License 1.1, full upstream text in ../../../../resources/LXGWWenKai-OFL.txt.
- Embedded privately; not installed on the OS. Regular weight 400.
- The reviewed prototype checked cmap from this exact file: hiragana U+3041–3096, katakana U+30A1–30FA, Chinese/Japanese sample kanji, punctuation and prolonged sound mark.
- This verifies those ranges/samples, not every Japanese character or locale-specific kanji form. Upstream notes its kana are customized and recommends original Klee One for Japanese typesetting.
