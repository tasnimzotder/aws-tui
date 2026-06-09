package app

import (
	"time"

	"tasnim.dev/aws-tui/internal/plugin"
)

// resolvePollSeconds returns the auto-refresh interval in seconds for the
// active plugin, honoring its PollConfig (active vs idle cadence). It falls
// back to def when there is no active plugin, the plugin is unknown, or it has
// no configured interval.
func resolvePollSeconds(reg *plugin.Registry, activeID string, def int) int {
	if reg == nil || activeID == "" {
		return def
	}
	p := reg.Get(activeID)
	if p == nil {
		return def
	}
	d := plugin.ResolveInterval(p.PollConfig())
	if d <= 0 {
		return def
	}
	if secs := int(d / time.Second); secs >= 1 {
		return secs
	}
	return 1
}
