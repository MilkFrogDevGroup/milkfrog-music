package subsonic

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"time"

	"milkfrog-music/internal/transfer"
)

// This is an optional, same-origin extension, not part of the Subsonic API.
func (c *Client) CheckUpload(ctx context.Context) error { return c.Upload(ctx, nil) }

var errUploadConnection = errors.New("私人库上传连接中断")

func (c *Client) Upload(ctx context.Context, f *os.File) error {
	err := c.upload(ctx, f)
	// PUT is content-addressed: even if the first acknowledgement was lost,
	// resending the same bytes never publishes a second copy.
	if errors.Is(err, errUploadConnection) && ctx.Err() == nil && c.lifetime.Err() == nil {
		transfer.Report(ctx, transfer.Progress{Retrying: true})
		return c.upload(ctx, f)
	}
	return err
}

func (c *Client) upload(ctx context.Context, f *os.File) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	stop := context.AfterFunc(c.lifetime, cancel)
	defer stop()
	c.mu.Lock()
	secret, blocked := c.secret, c.blocked
	c.mu.Unlock()
	if secret == "" || blocked || c.lifetime.Err() != nil {
		return errors.New("请重新登录私人音乐库")
	}
	auth := url.Values{}
	if c.cfg.Key {
		auth.Set("apiKey", secret)
	} else {
		var salt [12]byte
		rand.Read(salt[:])
		s := hex.EncodeToString(salt[:])
		auth.Set("u", c.cfg.Username)
		auth.Set("s", s)
		auth.Set("t", fmt.Sprintf("%x", md5.Sum([]byte(secret+s))))
	}
	var body io.Reader
	var sum string
	var n int64
	method := "HEAD"
	if f != nil {
		method = "PUT"
		st, err := f.Stat()
		if err != nil || st.Size() <= 0 || st.Size() > 256<<20 {
			return errors.New("文件为空或超过 256 MB")
		}
		n = st.Size()
		hash := sha256.New()
		if size, err := io.Copy(hash, io.NewSectionReader(f, 0, n)); err != nil || size != n {
			return errors.New("读取待上传文件失败")
		}
		sum = hex.EncodeToString(hash.Sum(nil))
		body = io.NewSectionReader(f, 0, n)
	}
	ctx, touch, done := transfer.Watch(ctx, "私人库连接或传输超过 45 秒无进展，请重试")
	defer done()
	if f != nil {
		body = transfer.Meter(ctx, body, n, touch)
		progressCtx := ctx
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				touch()
				transfer.Report(progressCtx, transfer.Progress{Done: n, Total: n, Confirming: true})
			}
		}})
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.Base+"/milkfrog/upload", body)
	if err != nil {
		return errors.New("音乐库地址无效")
	}
	req.Header.Set("Authorization", "MilkFrog "+base64.RawURLEncoding.EncodeToString([]byte(auth.Encode())))
	req.Header.Set("User-Agent", "MilkFrog/1.0")
	req.Header.Set("X-Milkfrog-SHA256", sum)
	req.ContentLength = n
	res, err := c.uploader.Do(req)
	if err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		var ne net.Error
		var op *net.OpError
		switch {
		case errors.As(err, &ne) && ne.Timeout():
			return fmt.Errorf("%w（网络超时）", errUploadConnection)
		case errors.As(err, &op):
			return fmt.Errorf("%w（%s）", errUploadConnection, op.Op)
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return fmt.Errorf("%w（对端关闭连接）", errUploadConnection)
		}
		return errors.New("无法建立私人库上传连接，请检查网络和证书")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return errors.New("账号未获私人库上传权限")
	case 413:
		return errors.New("歌曲超过服务器上传限制")
	case 422:
		return errors.New("音频格式或完整性校验失败")
	case 507:
		return errors.New("私人库空间不足")
	case 429, 503:
		return errors.New("私人库繁忙，请稍后重试")
	case 502, 504:
		return errors.New("私人库网关未收到确认，请检查后重试")
	}
	if res.StatusCode >= 500 {
		return fmt.Errorf("私人库服务异常（HTTP %d）", res.StatusCode)
	}
	if res.Header.Get("X-Milkfrog-Upload") != "1" {
		return errors.New("此服务器未启用奶蛙上传服务")
	}
	if res.StatusCode != http.StatusNoContent || f != nil && res.Header.Get("X-Milkfrog-SHA256") != sum {
		return errors.New("服务器未确认保存歌曲")
	}
	return nil
}
