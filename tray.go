package main

import (
	"context"
	_ "embed"
	"sync"

	"fyne.io/systray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed build/trayicon.png
var trayIconBytes []byte

func (a *App) getAppContext() context.Context {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	return a.ctx
}

func (a *App) isTrayAvailable() bool {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()
	return a.trayAvailable && !a.trayShutdown
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.trayQuitting.Load() || !a.isTrayAvailable() {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}

func (a *App) startTray() {
	if a.getAppContext() == nil {
		return
	}

	a.trayMu.Lock()
	if a.trayShutdown {
		a.trayMu.Unlock()
		return
	}
	a.trayMu.Unlock()

	if !isTrayHostAvailable() {
		a.trayMu.Lock()
		a.trayAvailable = false
		a.trayMu.Unlock()
		return
	}

	var stopOnce sync.Once
	done := make(chan struct{})
	startDone := make(chan struct{})

	showWindow := func() {
		if c := a.getAppContext(); c != nil {
			runtime.WindowShow(c)
			runtime.WindowUnminimise(c)
		}
	}

	// Register tap callback before starting the D-Bus loop so ItemIsMenu is exported deterministically.
	systray.SetOnTapped(showWindow)

	start, end := systray.RunWithExternalLoop(
		func() {
			systray.SetIcon(trayIconBytes)
			systray.SetTitle("gitProt")
			systray.SetTooltip("gitProt — Workspace Git & Cofre Local")

			mShow := systray.AddMenuItem("Abrir gitProt", "Mostrar a janela do gitProt")
			mLock := systray.AddMenuItem("Bloquear cofre", "Bloquear o cofre local imediatamente")
			systray.AddSeparator()
			mQuit := systray.AddMenuItem("Sair", "Encerrar o gitProt completamente")

			go func() {
				for {
					select {
					case <-done:
						return
					case _, ok := <-mShow.ClickedCh:
						if !ok {
							return
						}
						showWindow()
					case _, ok := <-mLock.ClickedCh:
						if !ok {
							return
						}
						_, _ = a.LockVault()
					case _, ok := <-mQuit.ClickedCh:
						if !ok {
							return
						}
						a.trayQuitting.Store(true)
						if c := a.getAppContext(); c != nil {
							runtime.Quit(c)
						}
						return
					}
				}
			}()
		},
		func() {
			stopOnce.Do(func() {
				close(done)
			})
		},
	)

	a.trayMu.Lock()
	if a.trayShutdown {
		a.trayMu.Unlock()
		stopOnce.Do(func() {
			close(done)
		})
		return
	}
	a.trayAvailable = true
	a.trayStop = func() {
		<-startDone
		stopOnce.Do(func() {
			close(done)
		})
		defer func() {
			_ = recover()
		}()
		end()
	}
	a.trayMu.Unlock()

	go func() {
		defer close(startDone)
		start()
	}()
}

func (a *App) stopTray() {
	a.trayMu.Lock()
	a.trayShutdown = true
	a.trayAvailable = false
	stop := a.trayStop
	a.trayStop = nil
	a.trayMu.Unlock()
	if stop != nil {
		stop()
	}
}
