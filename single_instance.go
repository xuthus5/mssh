package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	singleInstanceUniqueID = "io.github.xuthus5.mssh"
	singleInstanceExitCode = 0
)

type mainWindowActivator struct {
	app        atomic.Pointer[application.App]
	pending    atomic.Bool
	ready      atomic.Bool
	showWindow func(*application.App) bool
}

func newMainWindowActivator() *mainWindowActivator {
	return &mainWindowActivator{showWindow: showMainWindow}
}

func (a *mainWindowActivator) bind(wailsApp *application.App) {
	if wailsApp != nil {
		a.app.Store(wailsApp)
	}
}

func (a *mainWindowActivator) requestActivation() {
	a.pending.Store(true)
	a.activate()
}

func (a *mainWindowActivator) markReady() {
	a.ready.Store(true)
	a.activate()
}

func (a *mainWindowActivator) activate() bool {
	if !a.ready.Load() {
		return false
	}
	if !a.pending.Swap(false) {
		return false
	}
	wailsApp := a.app.Load()
	if wailsApp == nil || !a.showWindow(wailsApp) {
		a.pending.Store(true)
		return false
	}
	return true
}

func (a *mainWindowActivator) singleInstanceOptions() *application.SingleInstanceOptions {
	return &application.SingleInstanceOptions{
		UniqueID: singleInstanceUniqueID,
		ExitCode: singleInstanceExitCode,
		OnSecondInstanceLaunch: func(application.SecondInstanceData) {
			a.requestActivation()
		},
	}
}
