package main

import (
 "context"
 "encoding/json"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "time"
)

// verifyYouTubeAudio downloads an audio-only stream, then asks Android to decode
// real PCM samples. Neither a successful import nor a file extension is enough.
func verifyYouTubeAudio(ctx context.Context, env toolEnvironment, url string, inspect func(string) (string, error)) (string, error) {
 dir, err := os.MkdirTemp(env.Cache, "youtube-audio-")
 if err != nil { return "", err }
 defer os.RemoveAll(dir)
 root := filepath.Join(env.Root, "current")
 ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
 defer cancel()
 cmd := exec.CommandContext(ctx, filepath.Join(env.Native, "libpython.so"), filepath.Join(root, "youtube_audio.py"), "--url", strings.TrimSpace(url), "--output", dir, "--quickjs", filepath.Join(env.Native, "libqjs.so"))
 cmd.Env = toolCommandEnv(env, root)
 out, diagnostic := &limitedOutput{}, &limitedOutput{}
 cmd.Stdout, cmd.Stderr = out, diagnostic
 if err = cmd.Run(); err != nil {
  return "", fmt.Errorf("音轨下载失败：%w · %s", err, strings.TrimSpace(string(diagnostic.b)))
 }
 var audio struct {
  Path string `json:"path"`
  Codec string `json:"acodec"`
  Video string `json:"vcodec"`
  Bytes int64 `json:"bytes"`
 }
 if err = json.Unmarshal(out.b, &audio); err != nil { return "", fmt.Errorf("音轨结果无效：%w", err) }
 if filepath.Dir(audio.Path) != dir || audio.Video != "none" || audio.Bytes <= 0 { return "", fmt.Errorf("音轨结果不符合独立音频要求") }
 if err = ctx.Err(); err != nil { return "", err }
 raw, err := inspect(audio.Path)
 if err != nil { return "", fmt.Errorf("Android 解码失败：%w", err) }
 var decoded struct {
  MIME string `json:"mime"`
  PCM int64 `json:"decoded_pcm_bytes"`
  Audio int `json:"audio_tracks"`
  Video int `json:"video_tracks"`
 }
 if err = json.Unmarshal([]byte(raw), &decoded); err != nil { return "", err }
 if decoded.PCM <= 0 || decoded.Audio != 1 || decoded.Video != 0 { return "", fmt.Errorf("未解码出独立音频") }
 return fmt.Sprintf("独立音轨验证通过 · %s · %.1f KiB\nAndroid %s 解码成功 · %d 字节 PCM\n无视频轨道，未调用 FFmpeg", audio.Codec, float64(audio.Bytes)/1024, decoded.MIME, decoded.PCM), nil
}
