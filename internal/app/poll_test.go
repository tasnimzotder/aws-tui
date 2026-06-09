package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tasnim.dev/aws-tui/internal/config"
	"tasnim.dev/aws-tui/internal/plugin"
)

func newTestApp(reg *plugin.Registry) *App {
	return New(AppConfig{Registry: reg, Config: &config.Config{AutoRefreshInterval: 15}})
}

func TestApp_NavigateSetsPerPluginInterval(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.Add(&fakePlugin{id: "ec2", listTitle: "EC2", poll: plugin.PollConfig{IdleInterval: 60 * time.Second}})
	a := newTestApp(reg)

	a.Update(paletteNavigateMsg{pluginID: "ec2"})

	assert.Equal(t, "ec2", a.activePluginID)
	assert.Equal(t, 60, a.refreshCountdown, "countdown should reflect the plugin's PollConfig")
}

func TestApp_TickPausesUnderOverlay(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.Add(&fakePlugin{id: "ec2", listTitle: "EC2"})
	a := newTestApp(reg)
	a.Update(paletteNavigateMsg{pluginID: "ec2"}) // depth 2 (in a service view)

	a.refreshCountdown = 1
	a.palette.Open()
	a.Update(tickMsg(time.Now()))

	assert.Equal(t, 1, a.refreshCountdown, "countdown is frozen while an overlay is open")
}

func TestApp_TickDoesNotRefreshAtDashboard(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.Add(&fakePlugin{id: "ec2", listTitle: "EC2"})
	a := newTestApp(reg)

	a.refreshCountdown = 1 // still at dashboard root (depth 1)
	a.Update(tickMsg(time.Now()))

	assert.Equal(t, 1, a.refreshCountdown, "no auto-refresh countdown at the dashboard root")
}

func TestResolvePollSeconds(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.Add(&fakePlugin{id: "ec2", poll: plugin.PollConfig{IdleInterval: 60 * time.Second}})
	reg.Add(&fakePlugin{id: "cost", poll: plugin.PollConfig{IdleInterval: time.Hour}})

	const def = 15

	t.Run("honors the active plugin's idle interval", func(t *testing.T) {
		assert.Equal(t, 60, resolvePollSeconds(reg, "ec2", def))
		assert.Equal(t, 3600, resolvePollSeconds(reg, "cost", def))
	})

	t.Run("falls back to default with no active plugin", func(t *testing.T) {
		assert.Equal(t, def, resolvePollSeconds(reg, "", def))
	})

	t.Run("falls back to default for an unknown plugin", func(t *testing.T) {
		assert.Equal(t, def, resolvePollSeconds(reg, "nope", def))
	})

	t.Run("uses active interval when the plugin reports activity", func(t *testing.T) {
		reg2 := plugin.NewRegistry()
		reg2.Add(&fakePlugin{id: "ec2", poll: plugin.PollConfig{
			IdleInterval:   60 * time.Second,
			ActiveInterval: 5 * time.Second,
			IsActive:       func() bool { return true },
		}})
		assert.Equal(t, 5, resolvePollSeconds(reg2, "ec2", def))
	})
}
