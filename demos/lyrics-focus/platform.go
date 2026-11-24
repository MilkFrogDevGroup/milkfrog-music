package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/egoist/mygo"
	"rookie-music/demos/lyrics-focus/toolruntime"
	"time"
)

func (a *demo) bindPlatform(w *mygo.Window) {
	plugin := mygo.Native("lyricsDemoMedia")
	a.platformRefresh = func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var colors systemColors
			if plugin.Call(ctx, "systemColors", nil, &colors) == nil {
				w.Update(func() { a.systemColors = colors })
			}
		}()
	}
	a.platformRefresh()
	w.OnFocus(a.platformRefresh)
	var cancelInstall context.CancelFunc
	a.toolsAction = func(op string, mirror bool) {
		if op == "cancel" {
			if cancelInstall != nil {
				cancelInstall()
			}
			return
		}
		if a.tools.Busy {
			return
		}
		a.tools = toolState{Busy: true, Stage: "准备工具环境"}
		ctx, cancel := context.WithCancel(context.Background())
		cancelInstall = cancel
		go func() {
			defer cancel()
			result, err := func() (toolState, error) {
				native, err := toolruntime.NewRuntime()
				if err != nil {
					return toolState{}, err
				}
				raw, err := native.Environment()
				if err != nil {
					return toolState{}, err
				}
				var env toolEnvironment
				if err = json.Unmarshal([]byte(raw), &env); err != nil {
					return toolState{}, err
				}
				if err = recoverTools(env.Root); err != nil {
					return toolState{}, err
				}
				if op == "status" {
					return installedTools(ctx, env)
				}
				return installTools(ctx, env, mirror, func(state toolState) { w.Update(func() { a.tools = state }) })
			}()
			if err != nil {
				result = toolState{Stage: "安装未完成，可重试", Error: err.Error()}
				if errors.Is(err, context.Canceled) {
					result = toolState{Stage: "安装已取消"}
				}
			}
			w.Update(func() { a.tools = result; cancelInstall = nil })
		}()
	}
	a.toolsAction("status", true)
	mygo.App.OnQuit(func() {
		if cancelInstall != nil {
			cancelInstall()
		}
	})
}
