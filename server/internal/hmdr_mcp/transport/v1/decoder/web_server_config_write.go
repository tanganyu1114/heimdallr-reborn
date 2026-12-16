package decoder

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// newContextUpdateOptions assembles the options shared by the context write
// tools.
func newContextUpdateOptions[
	T apiv1.CloneConfigContextMeta | apiv1.NewConfigContextMeta | apiv1.ConfigContextEnabledStateMeta,
](
	target wirev1.WebServerTarget, position wirev1.ContextPos, targetContext T, disableTheTarget bool,
	fingerprints map[string]string,
) apiv1.WebServerConfigContextUpdateOptions[T] {
	return apiv1.WebServerConfigContextUpdateOptions[T]{
		WebServerOptions: webServerOptions(target),
		TargetConfigContextOptions: apiv1.TargetConfigContextOptions[T]{
			Position:      configContextPos(position),
			TargetContext: targetContext,
		},
		DisableTheTarget:     disableTheTarget,
		OriginalFingerprints: fingerprints,
	}
}

// cloneDescription names the context a clone tool copies.
func cloneDescription(position wirev1.ContextPos) apiv1.CloneConfigContextMeta {
	return apiv1.CloneConfigContextMeta{ConfigContextPos: configContextPos(position)}
}

// NewInsertWithCloneDecoder decodes the request of the clone-insert write.
func NewInsertWithCloneDecoder() mcptransportv1.Decoder[wirev1.InsertWithCloneRequest, mcpapiv1.InsertWithCloneReq] {
	return func(_ context.Context, req wirev1.InsertWithCloneRequest) (mcpapiv1.InsertWithCloneReq, error) {
		return mcpapiv1.InsertWithCloneReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				cloneDescription(req.CloneContext), req.DisableTheTarget, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}

// NewInsertWithNewDecoder decodes the request of the new-context insert write.
func NewInsertWithNewDecoder() mcptransportv1.Decoder[wirev1.InsertWithNewRequest, mcpapiv1.InsertWithNewReq] {
	return func(_ context.Context, req wirev1.InsertWithNewRequest) (mcpapiv1.InsertWithNewReq, error) {
		return mcpapiv1.InsertWithNewReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				newContextMeta(req.NewContext), req.DisableTheTarget, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}

// NewRemoveDecoder decodes the request of the context delete write.
func NewRemoveDecoder() mcptransportv1.Decoder[wirev1.RemoveRequest, mcpapiv1.RemoveReq] {
	return func(_ context.Context, req wirev1.RemoveRequest) (mcpapiv1.RemoveReq, error) {
		return mcpapiv1.RemoveReq{
			Options: apiv1.WebServerConfigTargetContextOptions{
				WebServerOptions:     webServerOptions(req.WebServerTarget),
				ConfigContextPos:     configContextPos(req.Position),
				OriginalFingerprints: req.OriginalFingerprints,
			},
			Confirm: req.Confirm,
		}, nil
	}
}

// NewUpdateConfigDecoder decodes the request of the whole-configuration write.
func NewUpdateConfigDecoder() mcptransportv1.Decoder[wirev1.UpdateConfigRequest, mcpapiv1.UpdateConfigReq] {
	return func(_ context.Context, req wirev1.UpdateConfigRequest) (mcpapiv1.UpdateConfigReq, error) {
		return mcpapiv1.UpdateConfigReq{
			Options: apiv1.WebServerConfigUpdateOptions{
				WebServerOptions:     webServerOptions(req.WebServerTarget),
				Data:                 []byte(req.Data),
				OriginalFingerprints: req.OriginalFingerprints,
			},
			Confirm: req.Confirm,
		}, nil
	}
}

// NewModifyContextValueDecoder decodes the request of the context-value
// rewrite.
func NewModifyContextValueDecoder() mcptransportv1.Decoder[wirev1.ModifyContextValueRequest, mcpapiv1.ModifyContextValueReq] {
	return func(_ context.Context, req wirev1.ModifyContextValueRequest) (mcpapiv1.ModifyContextValueReq, error) {
		return mcpapiv1.ModifyContextValueReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				newContextMeta(req.NewContext), req.DisableTheTarget, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}

// NewModifyWithCloneDecoder decodes the request of the clone-overwrite write.
func NewModifyWithCloneDecoder() mcptransportv1.Decoder[wirev1.ModifyWithCloneRequest, mcpapiv1.ModifyWithCloneReq] {
	return func(_ context.Context, req wirev1.ModifyWithCloneRequest) (mcpapiv1.ModifyWithCloneReq, error) {
		return mcpapiv1.ModifyWithCloneReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				cloneDescription(req.CloneContext), req.DisableTheTarget, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}

// NewChangeEnabledStateDecoder decodes the request of the enable/disable
// write.
func NewChangeEnabledStateDecoder() mcptransportv1.Decoder[wirev1.ChangeEnabledStateRequest, mcpapiv1.ChangeContextEnabledStateReq] {
	return func(_ context.Context, req wirev1.ChangeEnabledStateRequest) (mcpapiv1.ChangeContextEnabledStateReq, error) {
		return mcpapiv1.ChangeContextEnabledStateReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				apiv1.ConfigContextEnabledStateMeta{Enabled: req.Enabled}, false, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}

// NewModifyWithNewDecoder decodes the request of the new-context overwrite
// write.
func NewModifyWithNewDecoder() mcptransportv1.Decoder[wirev1.ModifyWithNewRequest, mcpapiv1.ModifyWithNewReq] {
	return func(_ context.Context, req wirev1.ModifyWithNewRequest) (mcpapiv1.ModifyWithNewReq, error) {
		return mcpapiv1.ModifyWithNewReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				newContextMeta(req.NewContext), req.DisableTheTarget, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}

// NewMoveDecoder decodes the request of the context move write.
func NewMoveDecoder() mcptransportv1.Decoder[wirev1.MoveRequest, mcpapiv1.MoveReq] {
	return func(_ context.Context, req wirev1.MoveRequest) (mcpapiv1.MoveReq, error) {
		return mcpapiv1.MoveReq{
			Options: newContextUpdateOptions(req.WebServerTarget, req.Position,
				cloneDescription(req.MovedContext), false, req.OriginalFingerprints),
			Confirm: req.Confirm,
		}, nil
	}
}
