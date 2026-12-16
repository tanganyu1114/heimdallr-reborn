package decoder

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewGetOptionsDecoder decodes the request of the web server tree tool, which
// takes no argument.
func NewGetOptionsDecoder() mcptransportv1.Decoder[wirev1.GetOptionsRequest, mcpapiv1.GetOptionsReq] {
	return DecodeEmpty[wirev1.GetOptionsRequest](mcpapiv1.GetOptionsReq{})
}

// NewGetTextLinesDecoder decodes the request of the whole-configuration text
// tool.
func NewGetTextLinesDecoder() mcptransportv1.Decoder[wirev1.GetTextLinesRequest, mcpapiv1.GetConfigTextLinesReq] {
	return func(_ context.Context, req wirev1.GetTextLinesRequest) (mcpapiv1.GetConfigTextLinesReq, error) {
		return mcpapiv1.GetConfigTextLinesReq{Options: webServerOptions(req.WebServerTarget)}, nil
	}
}

// NewGetContextTextLinesDecoder decodes the request of the one-context text
// tool.
func NewGetContextTextLinesDecoder() mcptransportv1.Decoder[wirev1.GetContextTextLinesRequest, mcpapiv1.GetContextTextLinesReq] {
	return func(_ context.Context, req wirev1.GetContextTextLinesRequest) (mcpapiv1.GetContextTextLinesReq, error) {
		return mcpapiv1.GetContextTextLinesReq{Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions:     webServerOptions(req.WebServerTarget),
			ConfigContextPos:     configContextPos(req.ContextPos),
			OriginalFingerprints: req.OriginalFingerprints,
		}}, nil
	}
}

// NewGetConfigDecoder decodes the request of the parsed-configuration tool.
func NewGetConfigDecoder() mcptransportv1.Decoder[wirev1.GetConfigRequest, mcpapiv1.GetConfigReq] {
	return func(_ context.Context, req wirev1.GetConfigRequest) (mcpapiv1.GetConfigReq, error) {
		return mcpapiv1.GetConfigReq{Options: webServerOptions(req.WebServerTarget)}, nil
	}
}

// NewGetIncludedDecoder decodes the request of the include lookup tool.
func NewGetIncludedDecoder() mcptransportv1.Decoder[wirev1.GetIncludedRequest, mcpapiv1.GetIncludedConfigsReq] {
	return func(_ context.Context, req wirev1.GetIncludedRequest) (mcpapiv1.GetIncludedConfigsReq, error) {
		return mcpapiv1.GetIncludedConfigsReq{Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions:     webServerOptions(req.WebServerTarget),
			ConfigContextPos:     configContextPos(req.ContextPos),
			OriginalFingerprints: req.OriginalFingerprints,
		}}, nil
	}
}

// NewSearchContextPositionsDecoder decodes the request of the position search
// tool.
func NewSearchContextPositionsDecoder() mcptransportv1.Decoder[wirev1.SearchContextPositionsRequest, mcpapiv1.SearchContextPositionsReq] {
	return func(_ context.Context, req wirev1.SearchContextPositionsRequest) (mcpapiv1.SearchContextPositionsReq, error) {
		startingPositions := make([]apiv1.ConfigContextPos, 0, len(req.StartingPositionList))
		for _, position := range req.StartingPositionList {
			startingPositions = append(startingPositions, configContextPos(position))
		}
		return mcpapiv1.SearchContextPositionsReq{Options: apiv1.WebServerConfigContextPosSearchOptions{
			WebServerOptions: webServerOptions(req.WebServerTarget),
			SearchKeywordsMeta: apiv1.SearchKeywordsMeta{
				StartingPositionList: startingPositions,
				Keywords:             req.Keywords,
				IsRegexpRule:         req.IsRegexpRule,
				IsOnlyInCurrent:      req.IsOnlyInCurrent,
			},
			OriginalFingerprints: req.OriginalFingerprints,
		}}, nil
	}
}
