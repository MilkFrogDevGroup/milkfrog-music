# Stems

Pro mode's 分轨 pane separates the song that plays into four or six
instruments on the device, and mixes them live: a volume, a mute and a
solo for each stem, no upload. A stem saves as a WAV, or all of them as a
zip. Nothing is cached: a separation lives in a scratch directory for as
long as its song plays, and the next listening starts it again.

- **Four stems**: drums, bass, other, vocals.
- **Six stems**: those and guitar and piano.

## Model and runtime

Both are htdemucs's, exported to ONNX as fp16 weights:
`htdemucs_fp16weights.onnx` (four, 166 MB) and
`htdemucs_6s_fp16weights.onnx` (six, 136 MB), from
`huggingface.co/StemSplitio`, with `hf-mirror.com` as a fallback. The runtime
is ONNX Runtime 1.28.2, downloaded from Microsoft's official `v1.28.2`
release archive for the platform (through `gh-proxy.com` or `ghproxy.net`
when GitHub is not reachable directly),
unpacked and checked, and loaded with purego (no cgo), so a first
separation needs the network once.

A big file is fetched as six ranged requests at once, each piece resuming
from where it stopped, and put back together through the same sha256 check
as a single-stream download. A transfer that goes quiet for 30 seconds is
dropped and resumes on the next attempt; a server that ignores ranges falls
back to one stream.

A Linux or Windows x64 build can run the CUDA build of the same runtime
instead (the `gpu_cuda12` archive, about 450 MB, with its provider beside
the library), on the first GPU: the 实验性功能's 分轨 group has a
`GPU 加速（NVIDIA）` switch for it, shown everywhere and disabled where
the machine has no NVIDIA driver. The first GPU separation also downloads
the CUDA 12, cuDNN 9 and NVRTC libraries the provider needs (about 2 GB in
all), beside the runtime and its provider in `lib/gpu`: nothing has to be
installed on the machine. The NVIDIA driver itself supplies `nvcuda` /
`libcuda`; other GPUs have no CUDA. When the session cannot be made or
cannot run the model on the GPU, the separation downloads the CPU runtime
if it is missing and starts over on it, and the switch turns itself off.
The CPU runtime stays in `lib` and the GPU one in `lib/gpu`, so a Windows
process that has loaded the GPU `onnxruntime.dll` can still load the CPU
one without replacing a loaded file. macOS has no CUDA: its CoreML
provider ran the model slower than the CPU in a measurement, so an Apple
machine always uses the CPU.

The model takes 7.8 s at 44.1 kHz (`SegmentFrames = 343980`): `Separate`
cuts the song into those, overlaps them by a quarter and adds them back
with a linear window, so nothing is lost at the seams.

## Memory

One separation holds about 5 GB: the runtime's arena does not give it
back. It therefore runs in a child process — the app re-running itself as
`stems-worker` — which exits when the song is done. The app only decodes the mix (48 kHz to
44.1 kHz, streamed) and reads the child's JSON progress lines.

## Files

| Where | What |
| --- | --- |
| `userData/stems/` | the model, and the CPU runtime in `lib/` with the GPU runtime in `lib/gpu/`, downloaded once |
| the system's temp directory, `milkfrog-stems-*` | a separation's WAVs and `meta.json`, deleted when the song changes or the app quits |
| `internal/stems` | the model, the runtime, the separation and the worker |
| `internal/player/stems.go` | `StemMix` and the stream that mixes the WAVs as the player reads them |
| `internal/app/ui_stems.go` | the pane: progress, the mixer, the mode |
| `internal/app/stems_export.go` | saving one stem or all of them |

A song's stems play in place of its stream, so a mixer move reaches the
next read; `SetStemMix(nil)` goes back to the song itself. Changing the
song drops the mix, and so does a separation the listener leaves.

A mute and a solo keep the stem's level: `Level` is what the slider sets,
`Gain` what goes into the mix, and a soloed stem silences the others
without touching them. The pane's 分轨 switch in 实验性功能 takes the tab
out of Pro mode. Nothing is kept: the stems of the song go into a scratch
directory, which a song change or a quit deletes, so listening again
separates again and no room is held for songs no longer playing.

## Limits

- Desktop only: the Android/iOS builds leave the stems package, pane,
  downloader, worker and player mixer out at compile time, so no part of
  the feature is packed into a mobile build. The pane is also hidden on an
  Intel Mac, which Microsoft stopped building this version's runtime for.
- The song has to play, or be a local file, before it can be separated.
- About 15 seconds per song on an M1 Pro, 5 GB of RAM while it runs.
