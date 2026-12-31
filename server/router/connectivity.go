package router

import (
	"github.com/tanganyu1114/heimdallr-reborn/server/global"
	cachestore "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_api/store/v1/cache"
)

// connectivityCacheSettings builds the connectivity answer cache settings from
// the server configuration. Every field the configuration leaves out keeps the
// documented default, which keeps the cache switched on when the
// connectivity section is missing altogether.
func connectivityCacheSettings() cachestore.ConnectivitySettings {
	settings := cachestore.DefaultConnectivitySettings()
	cfg := global.GVA_CONFIG.Connectivity
	if cfg.Enabled != nil {
		settings.Enabled = *cfg.Enabled
	}
	if cfg.SuccessTTL > 0 {
		settings.SuccessTTL = cfg.SuccessTTL
	}
	if cfg.FailureTTL > 0 {
		settings.FailureTTL = cfg.FailureTTL
	}
	if cfg.Jitter > 0 {
		settings.Jitter = cfg.Jitter
	}
	if cfg.StaleTolerance > 0 {
		settings.StaleTolerance = cfg.StaleTolerance
	}
	if cfg.MinInterval > 0 {
		settings.MinInterval = cfg.MinInterval
	}
	if cfg.MaxConcurrency > 0 {
		settings.MaxConcurrency = cfg.MaxConcurrency
	}
	if cfg.SweepInterval > 0 {
		settings.SweepInterval = cfg.SweepInterval
	}
	if cfg.HotWindow > 0 {
		settings.HotWindow = cfg.HotWindow
	}
	if cfg.MaxRefreshPerTick > 0 {
		settings.MaxRefreshPerTick = cfg.MaxRefreshPerTick
	}
	if cfg.MaxEntries > 0 {
		settings.MaxEntries = cfg.MaxEntries
	}
	if cfg.ProbeTimeout > 0 {
		settings.ProbeTimeout = cfg.ProbeTimeout
	}
	return settings
}
