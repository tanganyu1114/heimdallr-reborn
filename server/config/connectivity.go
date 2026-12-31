package config

import "time"

// Connectivity configures the process local connectivity answer cache of the
// heimdallr api server.
//
// Every missing field falls back to the built-in default. Enabled is a
// pointer, so a configuration file that omits it keeps the cache switched on,
// which is the documented default.
type Connectivity struct {
	Enabled           *bool         `mapstructure:"enabled" json:"enabled" yaml:"enabled"`
	SuccessTTL        time.Duration `mapstructure:"success-ttl" json:"success-ttl" yaml:"success-ttl"`
	FailureTTL        time.Duration `mapstructure:"failure-ttl" json:"failure-ttl" yaml:"failure-ttl"`
	Jitter            float64       `mapstructure:"jitter" json:"jitter" yaml:"jitter"`
	StaleTolerance    time.Duration `mapstructure:"stale-tolerance" json:"stale-tolerance" yaml:"stale-tolerance"`
	MinInterval       time.Duration `mapstructure:"min-interval" json:"min-interval" yaml:"min-interval"`
	MaxConcurrency    int           `mapstructure:"max-concurrency" json:"max-concurrency" yaml:"max-concurrency"`
	SweepInterval     time.Duration `mapstructure:"sweep-interval" json:"sweep-interval" yaml:"sweep-interval"`
	HotWindow         time.Duration `mapstructure:"hot-window" json:"hot-window" yaml:"hot-window"`
	MaxRefreshPerTick int           `mapstructure:"max-refresh-per-tick" json:"max-refresh-per-tick" yaml:"max-refresh-per-tick"`
	MaxEntries        int           `mapstructure:"max-entries" json:"max-entries" yaml:"max-entries"`
	ProbeTimeout      time.Duration `mapstructure:"probe-timeout" json:"probe-timeout" yaml:"probe-timeout"`
}
