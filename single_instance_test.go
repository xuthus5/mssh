package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestSingleInstanceOptionsUseStableIdentity(t *testing.T) {
	activator := newMainWindowActivator()
	options := activator.singleInstanceOptions()

	require.NotNil(t, options)
	assert.Equal(t, "io.github.xuthus5.mssh", options.UniqueID)
	assert.Equal(t, 0, options.ExitCode)
	require.NotNil(t, options.OnSecondInstanceLaunch)

	options.OnSecondInstanceLaunch(application.SecondInstanceData{})
	assert.True(t, activator.pending.Load())
}

func TestMainWindowActivatorRetriesUntilWindowIsReady(t *testing.T) {
	wailsApp := new(application.App)
	windowReady := false
	calls := 0
	activator := newMainWindowActivator()
	activator.showWindow = func(candidate *application.App) bool {
		calls++
		return windowReady && candidate == wailsApp
	}
	activator.bind(wailsApp)

	activator.requestActivation()
	assert.True(t, activator.pending.Load())
	assert.Equal(t, 0, calls)

	activator.markReady()
	assert.True(t, activator.pending.Load())
	assert.Equal(t, 1, calls)

	windowReady = true
	assert.True(t, activator.activate())
	assert.False(t, activator.pending.Load())
	assert.Equal(t, 2, calls)

	assert.False(t, activator.activate())
	assert.Equal(t, 2, calls)
}

func TestMainWindowActivatorWaitsForApplicationBinding(t *testing.T) {
	wailsApp := new(application.App)
	activator := newMainWindowActivator()
	activator.showWindow = func(candidate *application.App) bool { return candidate == wailsApp }

	activator.requestActivation()
	assert.True(t, activator.pending.Load())
	assert.False(t, activator.activate())

	activator.markReady()
	assert.True(t, activator.pending.Load())

	activator.bind(nil)
	assert.False(t, activator.activate())

	activator.bind(wailsApp)
	assert.True(t, activator.activate())
	assert.False(t, activator.pending.Load())
}

func TestShowMainWindowWithoutApplication(t *testing.T) {
	assert.False(t, showMainWindow(nil))
}
