# Android 补源工具 / Android source tools

The Android app bundles the yt-dlp zipapp and its Python / QuickJS runtimes in the main APK or AAB. Build with `scripts/android.sh`, which stages the SHA-256-pinned upstream inputs using `scripts/android-source-tools.py`. The Android package manager extracts the native executables into the main app's native library directory. The app prepares Python and yt-dlp from its own installed package on first use (or manually in Settings). There is no component APK, runtime download, or sideloading step.

| Component | Version and upstream source | License |
| --- | --- | --- |
| yt-dlp | [2026.11.23](https://github.com/yt-dlp/yt-dlp/tree/696c0673e9e06bf50514a11e6796644771ce330e) | Unlicense |
| yt-dlp-ejs, inside the yt-dlp zipapp | [0.8.0](https://github.com/yt-dlp/ejs/tree/0.8.0) | Unlicense; see the project's notices for bundled solver dependencies |
| Android runtime inputs | [youtubedl-android 0.18.1](https://github.com/yausername/youtubedl-android/tree/d725d5c9a18c3a99a13ee0308bf78275dc310760), Maven module `library` | youtubedl-android is GPL-3.0; the runtime files retain their individual licenses |
| CPython | [3.12.11](https://github.com/python/cpython/tree/v3.12.11); [upstream Android packaging notes](https://github.com/yausername/youtubedl-android/blob/d725d5c9a18c3a99a13ee0308bf78275dc310760/BUILD_PYTHON.md) | PSF license and accompanying terms |
| QuickJS | [2025-04-26](https://bellard.org/quickjs/quickjs-2025-04-26.tar.xz) | MIT |

Android downloads an existing HTTPS AAC/M4A audio-only stream and decodes it with the Android media APIs, without FFmpeg, ffprobe or temporary PCM files.

The Python archive also includes linked libraries and Python modules. The [Termux recipes snapshot](https://github.com/termux/termux-packages/tree/8ddd9a7fc8e06330545487d81bb7591cb40f1aa6) contains matching candidate build recipes, source URLs, patches and package license metadata. It is **not** a verified build manifest for the prebuilt AAR files. [Upstream issue #363](https://github.com/yausername/youtubedl-android/issues/363) tracks the missing provenance. Before making Android builds with this runtime public, obtain the corresponding sources and third-party notices for the shipped runtime files, or replace them with builds whose corresponding sources can be supplied.

Android selects direct HTTPS AAC without fetching HLS or DASH manifests. For local acceptance builds, `MILKFROG_EXPERIMENTAL_EJS_CACHE=1` also stages a patched yt-dlp. It retains one preprocessed player script (up to 8 MiB), keyed by yt-dlp version and player URL. If the cached script cannot solve the current challenge, yt-dlp retries the original player. This does not cache signed URLs. Release builds do not enable this experiment by default.
