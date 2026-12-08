`desktop-fragmented.m4a` and `desktop-mono.m4a` are synthetic AAC-LC audio,
not songs or files downloaded from YouTube. Regenerate with FFmpeg:

```sh
ffmpeg -f lavfi -i 'aevalsrc=0.35*sin(2*PI*(250*t+350*t*t))|0.20*sin(2*PI*(190*t+250*t*t)):s=44100:d=0.86' -c:a aac -b:a 96k -aac_pns 0 -movflags +empty_moov+default_base_moof+frag_keyframe -frag_duration 110000 -brand dash desktop-fragmented.m4a
ffmpeg -f lavfi -i 'sine=frequency=440:duration=0.33:sample_rate=44100' -c:a aac -b:a 64k -aac_pns 0 desktop-mono.m4a
```

The first has multiple MP4 fragments and two different channels, with AAC
noise substitution disabled so a seek can be compared to linear playback.
The second has a priming edit and a partial last frame.

`tagged-mono.m4a` is the same generated `desktop-mono.m4a` audio, remuxed with Chinese title/artist/album, track 3/8 and the project tray icon as embedded PNG artwork for download tag round-trip tests.
