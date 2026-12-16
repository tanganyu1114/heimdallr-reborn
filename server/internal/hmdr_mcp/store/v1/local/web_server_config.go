package local

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration"
	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
)

// webServerConfigAccess reads and writes the nginx configuration of one web
// server.
//
// Every successful write drops the cached connectivity answers of the server:
// the proxied services of a configuration that changed are not the ones that
// were probed before.
type webServerConfigAccess struct {
	owner *storeFactory
}

// GetOptions reads the group, host and web server tree the other tools point
// their target at.
func (a *webServerConfigAccess) GetOptions(ctx context.Context) ([]apiv1.BifrostGroupMeta, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) ([]apiv1.BifrostGroupMeta, error) {
		return c.WebServerConfigs().GetOptions()
	})
}

// GetConfigTextLines reads the whole configuration as text lines.
func (a *webServerConfigAccess) GetConfigTextLines(
	ctx context.Context, opts *apiv1.WebServerOptions,
) (string, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) (string, error) {
		return c.WebServerConfigs().GetConfigTextLines(opts)
	})
}

// GetContextTextLines reads one context of the configuration as text lines.
func (a *webServerConfigAccess) GetContextTextLines(
	ctx context.Context, opts *apiv1.WebServerConfigTargetContextOptions,
) (string, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) (string, error) {
		return c.WebServerConfigs().GetContextTextLines(opts)
	})
}

// GetConfig reads the whole configuration as a parsed tree together with the
// fingerprints the write tools have to send back.
func (a *webServerConfigAccess) GetConfig(
	ctx context.Context, opts *apiv1.WebServerOptions,
) (configuration.NginxConfig, utilsV3.ConfigFingerprints, error) {
	client, err := a.owner.clients.build(ctx)
	if err != nil {
		return nil, utilsV3.ConfigFingerprints{}, err
	}
	ngconf, fingerprints, err := client.WebServerConfigs().GetConfig(opts)
	if err != nil {
		return nil, utilsV3.ConfigFingerprints{}, mapSDKError(err)
	}
	return ngconf, fingerprints, nil
}

// GetIncludedConfigs reads the include paths reachable from one context.
func (a *webServerConfigAccess) GetIncludedConfigs(
	ctx context.Context, opts *apiv1.WebServerConfigTargetContextOptions,
) ([]string, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) ([]string, error) {
		return c.WebServerConfigs().GetIncludedConfigs(opts)
	})
}

// SearchContextPositions locates the contexts matching the keywords.
func (a *webServerConfigAccess) SearchContextPositions(
	ctx context.Context, opts *apiv1.WebServerConfigContextPosSearchOptions,
) ([]apiv1.ConfigContextPos, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) ([]apiv1.ConfigContextPos, error) {
		return c.WebServerConfigs().SearchContextPositions(opts)
	})
}

// InsertWithClone inserts a copy of an existing context.
func (a *webServerConfigAccess) InsertWithClone(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.InsertWithClone(opts)
	})
}

// InsertWithNew inserts a newly described context.
func (a *webServerConfigAccess) InsertWithNew(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.InsertWithNew(opts)
	})
}

// Remove deletes one context.
func (a *webServerConfigAccess) Remove(
	ctx context.Context, opts *apiv1.WebServerConfigTargetContextOptions,
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.Remove(opts)
	})
}

// UpdateConfig replaces the whole configuration of one web server.
func (a *webServerConfigAccess) UpdateConfig(
	ctx context.Context, opts *apiv1.WebServerConfigUpdateOptions,
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.UpdateConfig(opts)
	})
}

// ModifyContextValue rewrites the value of one context.
func (a *webServerConfigAccess) ModifyContextValue(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.ModifyContextValue(opts)
	})
}

// ModifyWithClone overwrites one context with a copy of another.
func (a *webServerConfigAccess) ModifyWithClone(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.ModifyWithClone(opts)
	})
}

// ChangeContextEnabledState enables or disables one context.
func (a *webServerConfigAccess) ChangeContextEnabledState(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.ConfigContextEnabledStateMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.ChangeContextEnabledState(opts)
	})
}

// ModifyWithNew overwrites one context with a newly described one.
func (a *webServerConfigAccess) ModifyWithNew(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.ModifyWithNew(opts)
	})
}

// Move relocates one context.
func (a *webServerConfigAccess) Move(
	ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta],
) error {
	return a.apply(ctx, opts.ServerName, func(s svcclientv1.WebServerConfigService) error {
		return s.Move(opts)
	})
}

// apply runs one configuration write through a fresh client and drops the
// cached connectivity answers of the server once the write went through.
func (a *webServerConfigAccess) apply(
	ctx context.Context, server string, write func(svcclientv1.WebServerConfigService) error,
) error {
	client, err := a.owner.clients.build(ctx)
	if err != nil {
		return err
	}
	if err := write(client.WebServerConfigs()); err != nil {
		return mapSDKError(err)
	}
	a.owner.answers.Invalidate(server)
	return nil
}
