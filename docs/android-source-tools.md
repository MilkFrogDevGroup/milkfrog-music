# Android 补源工具 / Android source tools

The optional APK `milkfrog-source-tools-<abi>.apk` contains no MilkFrog application code. It carries yt-dlp and the native runtimes used only by the YouTube fallback. `scripts/android-source-tools.py` records the exact binary inputs, their SHA-256 digests and how they are repackaged. The standard Android package installer extracts the native executables from the separately signed APK. Do not install this APK instead of the main app.

| Component | Version and upstream source | License |
| --- | --- | --- |
| yt-dlp | [2026.11.23](https://github.com/yt-dlp/yt-dlp/tree/696c0673e9e06bf50514a11e6796644771ce330e) | Unlicense |
| yt-dlp-ejs, inside the yt-dlp zipapp | [0.8.0](https://github.com/yt-dlp/ejs/tree/0.8.0) | Unlicense; see the project's notices for bundled solver dependencies |
| Android runtime inputs | [youtubedl-android 0.18.1](https://github.com/yausername/youtubedl-android/tree/d725d5c9a18c3a99a13ee0308bf78275dc310760), Maven modules `library` and `ffmpeg` | youtubedl-android is GPL-3.0; the runtime files retain their individual licenses |
| FFmpeg and ffprobe | [7.1.1](https://github.com/FFmpeg/FFmpeg/tree/n7.1.1); [upstream Android packaging notes](https://github.com/yausername/youtubedl-android/blob/d725d5c9a18c3a99a13ee0308bf78275dc310760/BUILD_FFMPEG.md) | GPL-3.0-or-later as built (`--enable-gpl --enable-version3`) |
| CPython | [3.12.11](https://github.com/python/cpython/tree/v3.12.11); [upstream Android packaging notes](https://github.com/yausername/youtubedl-android/blob/d725d5c9a18c3a99a13ee0308bf78275dc310760/BUILD_PYTHON.md) | PSF license and accompanying terms |
| QuickJS | [2025-04-26](https://bellard.org/quickjs/quickjs-2025-04-26.tar.xz) | MIT |

The Python and FFmpeg archives also include linked libraries and Python modules. The [Termux recipes snapshot](https://github.com/termux/termux-packages/tree/8ddd9a7fc8e06330545487d81bb7591cb40f1aa6) contains matching candidate build recipes, source URLs, patches and package license metadata. It is **not** a verified build manifest for the prebuilt AAR files. [Upstream issue #363](https://github.com/yausername/youtubedl-android/issues/363) tracks the missing provenance. Before making the optional APKs public, obtain the corresponding sources and third-party notices for the shipped runtime files, or replace them with builds whose corresponding sources can be supplied.
