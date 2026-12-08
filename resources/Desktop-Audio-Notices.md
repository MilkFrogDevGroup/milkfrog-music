# Desktop AAC playback: third-party notices

MilkFrog Music on Windows, macOS and Linux statically links the following Go modules to read and decode AAC-LC in M4A. Android uses its system media decoder instead.

| Component and corresponding upstream source | License | Included notice |
| --- | --- | --- |
| [tphakala/go-m4a v0.9.0](https://github.com/tphakala/go-m4a/tree/v0.9.0) | MIT | `go-m4a-MIT.txt` |
| [tphakala/go-aac v0.7.2](https://github.com/tphakala/go-aac/tree/v0.7.2), derived from [FFmpeg](https://github.com/FFmpeg/FFmpeg/tree/d09d5afc3aebede25d2d245ee23b75a47ea17c3a) | LGPL-2.1-or-later, with Go-derived code under its own terms | `go-aac-LGPL-2.1.txt`, `go-aac-Go-license.txt` |
| [tphakala/simd v1.16.0](https://github.com/tphakala/simd/tree/v1.16.0) | MIT | `simd-MIT.txt` |

All four platforms use [tphakala/go-mp3 v0.5.0](https://github.com/tphakala/go-mp3/tree/v0.5.0) (MIT; see `go-mp3-MIT.txt`) to encode and play verified downloads.

No local patches are applied to these modules. The app's full source and build scripts are in the [MilkFrog Music repository](https://github.com/MilkFrogDevGroup/milkfrog-music). Use the source tag matching a release, or the exact commit used for a development build. The versions and checksums used to build it are in `go.mod` and `go.sum`.

To relink with a modified decoder, check out the app source and the matching `go-aac` version, modify your local library checkout, then run these commands from the app source directory. Use the Go version specified in the app's `go.mod`:

```sh
go mod edit -replace=github.com/tphakala/go-aac=/absolute/path/to/go-aac
scripts/with-mygo-fix.sh go tool mygo build -platform windows/amd64
```

Use `darwin/arm64` or `linux/amd64` for the corresponding desktop build. The LGPL permits modifying the library and reverse engineering the combined application for debugging those modifications.

## Local file metadata

Music tags are read with github.com/dhowden/tag (BSD-2-Clause).

Copyright 2015, David Howden
All rights reserved.

Redistribution and use in source and binary forms, with or without modification,
are permitted provided that the following conditions are met:

  Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

  Redistributions in binary form must reproduce the above copyright notice, this
  list of conditions and the following disclaimer in the documentation and/or
  other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
