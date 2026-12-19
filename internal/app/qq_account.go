package app

import (
	"context"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

func (a *app) loadQQAccount() {
	a.qqAccountGen++
	gen := a.qqAccountGen
	a.qqAccountLoading = true
	a.qqAccountErr = ""
	reg := source.DefaultRegistry()
	go func() {
		ctx := context.Background()
		var status source.AuthStatus
		var lists []source.Playlist
		src, err := reg.Lookup(ctx, source.SourceQQMusic)
		if err == nil {
			if reader, ok := src.(interface {
				AccountOverview(context.Context) (source.AuthStatus, []source.Playlist, error)
			}); ok {
				status, lists, err = reader.AccountOverview(ctx)
			} else if auth := src.Auth(); auth != nil {
				status, err = auth.Status(ctx)
			}
		}
		a.post(func() {
			if gen != a.qqAccountGen {
				return
			}
			a.qqAccountLoading = false
			if err != nil {
				a.qqAccountErr = "账号资料加载失败"
				a.qqMine = nil
			} else {
				if a.qqUser == nil || status.User == nil || a.qqUser.Ref != status.User.Ref {
					a.qqHearts = nil
				}
				a.qqUser = status.User
				a.qqMine = catalogPlaylistsFromSource(&catalogIDs{}, lists)
			}
			a.invalidateSettings()
		})
	}()
}

func (a *app) openQQLogin() {
	src, err := source.DefaultRegistry().Lookup(context.Background(), source.SourceQQMusic)
	if err != nil {
		a.toast = "QQ 音乐暂不可用"
		return
	}
	if a.providerLogin != nil {
		a.providerLogin.generation++
		a.providerLogin.cancel()
	}
	v := &qrLoginDialog{ctx: context.Background(), auth: src.Auth(), win: a.win}
	a.login = loginState{open: true, gen: a.login.gen + 1}
	a.providerLogin = v
	v.confirmed = func(u *source.User) {
		a.phoneNow.playlists = false
		a.qqMine = nil
		a.qqHearts = nil
		a.qqUser = u
		a.login.open = false
		a.loadQQAccount()
		a.invalidateSettings()
		a.reloadQQCatalog()
	}
	v.start()
}
func (a *app) reloadQQCatalog() {
	if source.DefaultRegistry().ActiveID() == source.SourceQQMusic {
		a.catalogGen++
		a.resetSourceCatalog()
		a.loadHome()
		if a.route.page != pageHome && a.route.page != pageDaily {
			a.load(a.route)
		}
	}
}

func (a *app) qqAccountRow(c *ui.Context) {
	p := a.palette(c)
	name, avatar := "登录 QQ 音乐", ""
	if a.qqUser != nil {
		name, avatar = a.qqUser.Name, a.qqUser.AvatarURL
	}
	b := ui.ButtonBase(c.Key("qq-account")).Label(name).Height(40).PaddingX(8).Gap(10).Radius(10).AlignItems(ui.Center).Justify(ui.Start)
	if b.Hovered() || b.Pressed() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		a.avatar(c, avatar, 26, p.Press)
		ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
	})
	if b.Clicked() {
		a.openSettingsAt(settingsAccount)
	}
}

func (a *app) logoutQQ() {
	src, err := source.DefaultRegistry().Lookup(context.Background(), source.SourceQQMusic)
	if err != nil {
		a.toast = "QQ 音乐暂不可用"
		return
	}
	a.qqAccountGen++
	a.qqAccountLoading = true
	go func() {
		err := src.Auth().Logout(context.Background())
		a.post(func() {
			a.qqAccountGen++
			a.qqAccountLoading = false
			if err != nil {
				a.toast = "退出 QQ 音乐失败"
			} else {
				a.phoneNow.playlists = false
				a.qqHearts = nil
				a.qqMine, a.qqUser, a.qqAccountErr = nil, nil, ""
				a.reloadQQCatalog()
			}
			a.invalidateSettings()
		})
	}()
}
