package app

import (
	"context"
	"encoding/base64"
	"image"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/qqmusic"
)

// RunQQValidation opens an opt-in account check while native playback is being qualified.
func RunQQValidation() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v := &qrLoginDialog{auth: &qqmusic.Auth{}, ctx: ctx}
	mygo.App.WhenReady(func() {
		v.win = mygo.NewWindow(mygo.WindowOptions{Title: "奶蛙音乐 · QQ 音乐扫码验证", Width: 420, Height: 430, Content: ui.View(v.view)})
		v.start()
	})
	mygo.App.OnWindowAllClosed(mygo.App.Quit)
	return mygo.App.Run()
}

type qrLoginDialog struct {
	name       string
	interval   time.Duration
	ctx        context.Context
	auth       source.AuthService
	win        *mygo.Window
	confirmed  func(*source.User)
	generation int
	cancel     context.CancelFunc
	image      *ui.Bitmap
	message    string
	retry      bool
}

func (v *qrLoginDialog) provider() string {
	if v.name != "" {
		return v.name
	}
	return "QQ 音乐"
}
func (v *qrLoginDialog) view(c *ui.Context) {
	ui.Column(c).Fill().Center().Gap(14).Children(func() {
		ui.Text(c, v.provider()+"扫码登录").FontSize(22).Bold()
		if v.image != nil {
			ui.Image(c, v.image).Size(220, 220).Fit(ui.Contain)
		}
		ui.Text(c, v.message)
		if v.retry && ui.Button(c.Key("refresh"), "刷新二维码").Clicked() {
			v.start()
		}
	})
}
func (v *qrLoginDialog) start() {
	if v.cancel != nil {
		v.cancel()
	}
	ctx, cancel := context.WithCancel(v.ctx)
	v.cancel = cancel
	v.generation++
	gen := v.generation
	v.image = nil
	v.retry = false
	v.message = "正在连接 " + v.provider() + "…"
	post := func(f func()) {
		v.win.Update(func() {
			if v.generation == gen {
				f()
			}
		})
	}
	go func() {
		defer cancel()
		ch, err := v.auth.Begin(ctx, source.AuthQRCode)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			post(func() { v.message = err.Error(); v.retry = true })
			return
		}
		img, _, err := image.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(ch.Payload)))
		if err != nil {
			post(func() { v.message = "二维码图片无效"; v.retry = true })
			return
		}
		post(func() {
			v.image = ui.NewBitmap(img)
			v.showPoll(source.LoginPoll{State: source.AuthPending})
		})
		interval := v.interval
		if interval == 0 {
			interval = 350 * time.Millisecond
		}
		tick := time.NewTicker(interval)
		defer tick.Stop()
		last := source.LoginPoll{State: source.AuthPending}
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			if !ch.ExpiresAt.IsZero() && time.Now().After(ch.ExpiresAt) {
				post(func() { v.image = nil; v.message = "二维码已过期"; v.retry = true })
				return
			}
			state, err := v.auth.Poll(ctx, ch.ID)
			if err != nil {
				if ctx.Err() == nil {
					post(func() { v.message = err.Error(); v.retry = true })
				}
				return
			}
			if state.State == last.State && state.Message == last.Message {
				continue
			}
			last = state
			post(func() { v.showPoll(state) })
			if state.State != source.AuthScanned && state.State != source.AuthPending {
				return
			}
		}
	}()
}

func (v *qrLoginDialog) showPoll(state source.LoginPoll) {
	v.retry = false
	if state.State != source.AuthPending {
		v.image = nil
	}
	switch state.State {
	case source.AuthPending:
		v.message = state.Message
		if v.message == "" {
			v.message = "请使用 " + v.provider() + " App 扫码并确认"
		}
	case source.AuthScanned:
		v.message = "已扫码，请在手机上确认"
		if state.Message != "" {
			v.message, v.retry = state.Message, true
		}
	case source.AuthConfirmed:
		v.message = "已验证账号：" + state.User.Name
		if v.confirmed != nil {
			v.confirmed(state.User)
		}
	case source.AuthExpired:
		v.message = "二维码已过期"
		v.retry = true
	default:
		v.message = state.Message
		v.retry = true
	}
}
