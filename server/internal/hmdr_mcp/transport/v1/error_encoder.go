package v1

import (
	"context"
	"fmt"
	"strings"
	"time"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/component-base/pkg/errors"
	mcpcontrolv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/control/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fallbackCoder is the code published when a failure carries none of the
// documented codes of the service.
var fallbackCoder = errors.ParseCoder(code.WithCode(code.ErrBackendError,
	"the tool failed without a documented error code"))

// retryableHTTPStatuses are the HTTP statuses that mean "the backend is busy
// or briefly unavailable, ask again".
var retryableHTTPStatuses = map[int]bool{408: true, 429: true, 503: true}

// NewToolErrorEncoder renders a tools/call failure as a tool error frame.
//
// The frame keeps the error code, the namespace, the reference to the error
// code document and whether a retry may help in the _meta of the result, where
// a model can read them, instead of burying them in a protocol error string.
// The content carries the same facts as one readable sentence for clients that
// only show the content.
func NewToolErrorEncoder() mcpcontrolv1.ToolErrorEncoder {
	return func(_ context.Context, req *mcp.CallToolRequest, err error) *mcp.CallToolResult {
		coder := resolveCoder(err)
		tool := ""
		if req != nil {
			tool = req.Params.Name
		}

		meta := mcp.Meta{
			mcpapiv1.MetaKeyErrorCode:      coder.Code(),
			mcpapiv1.MetaKeyErrorNamespace: coder.Namespace(),
			mcpapiv1.MetaKeyErrorReference: coder.Reference(),
			mcpapiv1.MetaKeyRetryable:      retryableHTTPStatuses[coder.HTTPStatus()],
		}
		if delay, ok := retryAfter(err); ok {
			meta[mcpapiv1.MetaKeyRetryAfter] = delay.String()
		}

		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: failureText(tool, coder, err)},
			},
			Meta: meta,
		}
	}
}

// resolveCoder returns the coder of a failure, falling back to the generic
// backend failure of the service.
//
// It walks the whole chain: the transport handler wraps the failure of a tool
// with its own message, so the coded error is never the top level one.
func resolveCoder(err error) errors.Coder {
	if err == nil {
		return fallbackCoder
	}
	var coder errors.Coder
	if errors.As(err, &coder) && coder.Namespace() == code.Namespace {
		return coder
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return errors.ParseCoder(code.WithCode(code.ErrBackendUnavailable,
			"the Heimdallr backend did not answer in time"))
	}
	return fallbackCoder
}

// failureText builds the readable content of a tool error frame.
func failureText(tool string, coder errors.Coder, err error) string {
	subject := "the Heimdallr call"
	if tool != "" {
		subject = tool
	}
	return fmt.Sprintf("%s failed: %s (code %s:%d). %s",
		subject, coder.String(), coder.Namespace(), coder.Code(), chainDetails(err))
}

// chainDetails reports every message of the failure chain that the external
// text of an error code cannot carry.
//
// The chain is walked instead of read at the top: the handler wraps the
// failure of a tool with its own message, the coded wrapper repeats the fixed
// text of the error code document, and the reason itself ("page_size 999:
// must not exceed 200") sits deeper, on the cause of the coded wrapper.
func chainDetails(err error) string {
	parts := make([]string, 0, 3)
	seen := make(map[string]bool, 3)
	for current := err; current != nil; current = errors.Unwrap(current) {
		message := strings.TrimSpace(current.Error())
		if message == "" || seen[message] {
			continue
		}
		seen[message] = true
		parts = append(parts, message)
	}
	return strings.Join(parts, " | ")
}

// retryAfter reports the retry delay carried by a throttled failure.
//
// The delay is attached by the probe gate of the probe package to the cause of
// the coded error. That cause type is private to the probe package, so the
// chain is walked through its RetryAfter method instead.
func retryAfter(err error) (time.Duration, bool) {
	for err != nil {
		if carrier, ok := err.(interface{ RetryAfter() time.Duration }); ok {
			return carrier.RetryAfter(), true
		}
		err = errors.Unwrap(err)
	}
	return 0, false
}
