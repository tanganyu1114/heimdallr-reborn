package encoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// webServerTreeResponse converts the tree to its wire form.
func webServerTreeResponse(resp mcpapiv1.GetOptionsResp) wirev1.GetOptionsResponse {
	options := make([]wirev1.GroupMetaView, 0, len(resp.Options))
	for _, group := range resp.Options {
		hosts := make([]*wirev1.HostMetaView, 0, len(group.Children))
		for _, host := range group.Children {
			webServers := make([]*wirev1.WebServerMetaView, 0, len(host.Children))
			for _, webServer := range host.Children {
				webServers = append(webServers, &wirev1.WebServerMetaView{
					Label: webServer.Label,
					Value: webServer.Value,
				})
			}
			hosts = append(hosts, &wirev1.HostMetaView{
				Label:    host.Label,
				Value:    host.Value,
				Children: webServers,
			})
		}
		options = append(options, wirev1.GroupMetaView{
			Label:    group.Label,
			Value:    group.Value,
			Children: hosts,
		})
	}
	return wirev1.GetOptionsResponse{Options: options}
}

// NewGetOptionsEncoder encodes the answer of the web server tree tool.
func NewGetOptionsEncoder() mcptransportv1.Encoder[mcpapiv1.GetOptionsResp, wirev1.GetOptionsResponse] {
	return func(_ context.Context, resp mcpapiv1.GetOptionsResp) (wirev1.GetOptionsResponse, error) {
		return webServerTreeResponse(resp), nil
	}
}

// NewGetConfigEncoder encodes the answer of the parsed-configuration tool.
func NewGetConfigEncoder() mcptransportv1.Encoder[mcpapiv1.GetConfigResp, wirev1.GetConfigResponse] {
	return func(_ context.Context, resp mcpapiv1.GetConfigResp) (wirev1.GetConfigResponse, error) {
		return wirev1.GetConfigResponse{
			Config:               resp.Config,
			OriginalFingerprints: resp.Fingerprints,
		}, nil
	}
}

// NewGetIncludedEncoder encodes the answer of the include lookup tool.
func NewGetIncludedEncoder() mcptransportv1.Encoder[mcpapiv1.IncludedConfigsResp, wirev1.IncludedResponse] {
	return func(_ context.Context, resp mcpapiv1.IncludedConfigsResp) (wirev1.IncludedResponse, error) {
		return wirev1.IncludedResponse{Paths: resp.Paths}, nil
	}
}

// NewSearchContextPositionsEncoder encodes the answer of the position search
// tool.
func NewSearchContextPositionsEncoder() mcptransportv1.Encoder[mcpapiv1.SearchContextPositionsResp, wirev1.SearchContextPositionsResponse] {
	return func(_ context.Context, resp mcpapiv1.SearchContextPositionsResp) (wirev1.SearchContextPositionsResponse, error) {
		positions := make([]wirev1.ContextPos, 0, len(resp.Positions))
		for _, position := range resp.Positions {
			positions = append(positions, wirev1.ContextPos{
				Config:         position.Config,
				ContextPosPath: position.ContextPosPath,
			})
		}
		return wirev1.SearchContextPositionsResponse{Positions: positions}, nil
	}
}
