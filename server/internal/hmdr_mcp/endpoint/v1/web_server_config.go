package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// webServerConfigEndpoints serves the nginx configuration of the web servers.
type webServerConfigEndpoints struct {
	factory *endpointsFactory
}

// GetOptions returns the endpoint of the configuration tree read.
func (e *webServerConfigEndpoints) GetOptions() Endpoint[mcpapiv1.GetOptionsReq, mcpapiv1.GetOptionsResp] {
	return func(ctx context.Context, req mcpapiv1.GetOptionsReq) (mcpapiv1.GetOptionsResp, error) {
		return e.factory.service.WebServerConfigs().GetOptions(ctx, req)
	}
}

// GetConfigTextLines returns the endpoint of the configuration text read.
func (e *webServerConfigEndpoints) GetConfigTextLines() Endpoint[mcpapiv1.GetConfigTextLinesReq, mcpapiv1.TextLinesResp] {
	return func(ctx context.Context, req mcpapiv1.GetConfigTextLinesReq) (mcpapiv1.TextLinesResp, error) {
		return e.factory.service.WebServerConfigs().GetConfigTextLines(ctx, req)
	}
}

// GetContextTextLines returns the endpoint of the context text read.
func (e *webServerConfigEndpoints) GetContextTextLines() Endpoint[mcpapiv1.GetContextTextLinesReq, mcpapiv1.TextLinesResp] {
	return func(ctx context.Context, req mcpapiv1.GetContextTextLinesReq) (mcpapiv1.TextLinesResp, error) {
		return e.factory.service.WebServerConfigs().GetContextTextLines(ctx, req)
	}
}

// GetConfig returns the endpoint of the parsed configuration read.
func (e *webServerConfigEndpoints) GetConfig() Endpoint[mcpapiv1.GetConfigReq, mcpapiv1.GetConfigResp] {
	return func(ctx context.Context, req mcpapiv1.GetConfigReq) (mcpapiv1.GetConfigResp, error) {
		return e.factory.service.WebServerConfigs().GetConfig(ctx, req)
	}
}

// GetIncludedConfigs returns the endpoint of the include lookup.
func (e *webServerConfigEndpoints) GetIncludedConfigs() Endpoint[mcpapiv1.GetIncludedConfigsReq, mcpapiv1.IncludedConfigsResp] {
	return func(ctx context.Context, req mcpapiv1.GetIncludedConfigsReq) (mcpapiv1.IncludedConfigsResp, error) {
		return e.factory.service.WebServerConfigs().GetIncludedConfigs(ctx, req)
	}
}

// SearchContextPositions returns the endpoint of the position search.
func (e *webServerConfigEndpoints) SearchContextPositions() Endpoint[mcpapiv1.SearchContextPositionsReq, mcpapiv1.SearchContextPositionsResp] {
	return func(ctx context.Context, req mcpapiv1.SearchContextPositionsReq) (mcpapiv1.SearchContextPositionsResp, error) {
		return e.factory.service.WebServerConfigs().SearchContextPositions(ctx, req)
	}
}

// InsertWithClone returns the endpoint of the clone insert.
func (e *webServerConfigEndpoints) InsertWithClone() Endpoint[mcpapiv1.InsertWithCloneReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.InsertWithCloneReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().InsertWithClone(ctx, req)
	}
}

// InsertWithNew returns the endpoint of the new insert.
func (e *webServerConfigEndpoints) InsertWithNew() Endpoint[mcpapiv1.InsertWithNewReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.InsertWithNewReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().InsertWithNew(ctx, req)
	}
}

// Remove returns the endpoint of the context removal.
func (e *webServerConfigEndpoints) Remove() Endpoint[mcpapiv1.RemoveReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.RemoveReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().Remove(ctx, req)
	}
}

// UpdateConfig returns the endpoint of the whole configuration write.
func (e *webServerConfigEndpoints) UpdateConfig() Endpoint[mcpapiv1.UpdateConfigReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.UpdateConfigReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().UpdateConfig(ctx, req)
	}
}

// ModifyContextValue returns the endpoint of the context value write.
func (e *webServerConfigEndpoints) ModifyContextValue() Endpoint[mcpapiv1.ModifyContextValueReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.ModifyContextValueReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().ModifyContextValue(ctx, req)
	}
}

// ModifyWithClone returns the endpoint of the clone overwrite.
func (e *webServerConfigEndpoints) ModifyWithClone() Endpoint[mcpapiv1.ModifyWithCloneReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.ModifyWithCloneReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().ModifyWithClone(ctx, req)
	}
}

// ChangeContextEnabledState returns the endpoint of the enable state write.
func (e *webServerConfigEndpoints) ChangeContextEnabledState() Endpoint[mcpapiv1.ChangeContextEnabledStateReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.ChangeContextEnabledStateReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().ChangeContextEnabledState(ctx, req)
	}
}

// ModifyWithNew returns the endpoint of the new overwrite.
func (e *webServerConfigEndpoints) ModifyWithNew() Endpoint[mcpapiv1.ModifyWithNewReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.ModifyWithNewReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().ModifyWithNew(ctx, req)
	}
}

// Move returns the endpoint of the context relocation.
func (e *webServerConfigEndpoints) Move() Endpoint[mcpapiv1.MoveReq, mcpapiv1.WriteResp] {
	return func(ctx context.Context, req mcpapiv1.MoveReq) (mcpapiv1.WriteResp, error) {
		return e.factory.service.WebServerConfigs().Move(ctx, req)
	}
}
