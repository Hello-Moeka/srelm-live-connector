package main

import (
	"fmt"

	"lockchain-base/internal/live"
)

func (a *App) StartQrLogin() (live.AuthView, error) {
	a.liveLifecycleMu.Lock()
	defer a.liveLifecycleMu.Unlock()
	a.stopLive()
	if a.auth == nil {
		return live.AuthView{}, fmt.Errorf("B站登录组件未初始化")
	}
	view, err := a.auth.StartQrLogin(a.ctxOrBackground())
	if err == nil {
		a.appendLog("已生成 B站登录二维码")
	}
	return view, err
}

func (a *App) PollQrLogin() (live.AuthView, error) {
	if a.auth == nil {
		return live.AuthView{}, fmt.Errorf("B站登录组件未初始化")
	}
	view, err := a.auth.PollQrLogin(a.ctxOrBackground())
	if err == nil && view.Phase == live.QrPhaseSuccess {
		a.emitSnapshot()
		a.autoConnectSavedLive()
	}
	return view, err
}

func (a *App) GetBilibiliAuth() (live.AuthView, error) {
	if a.auth == nil {
		return live.AuthView{}, fmt.Errorf("B站登录组件未初始化")
	}
	return a.auth.AuthStatus(), nil
}

func (a *App) RestoreBilibiliSession() (live.AuthView, error) {
	a.liveLifecycleMu.Lock()
	a.stopLive()
	if a.auth == nil {
		a.liveLifecycleMu.Unlock()
		return live.AuthView{}, fmt.Errorf("B站登录组件未初始化")
	}
	view := a.auth.Restore(a.ctxOrBackground())
	shouldAutoConnect := view.Phase == live.QrPhaseSuccess
	a.liveLifecycleMu.Unlock()
	// autoConnectSavedLive eventually calls ConnectLive, which takes the same
	// lifecycle lock. Never call it while that lock is held.
	if shouldAutoConnect {
		a.autoConnectSavedLive()
	}
	a.emitSnapshot()
	return view, nil
}

func (a *App) LogoutBilibili() (live.AuthView, error) {
	a.liveLifecycleMu.Lock()
	defer a.liveLifecycleMu.Unlock()
	a.stopLive()
	if a.auth == nil {
		return live.AuthView{}, fmt.Errorf("B站登录组件未初始化")
	}
	view, err := a.auth.Logout()
	if err == nil {
		a.appendLog("已退出 B站登录")
	}
	a.emitSnapshot()
	return view, err
}
