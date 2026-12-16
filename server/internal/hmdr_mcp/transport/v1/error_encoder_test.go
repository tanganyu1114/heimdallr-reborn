package v1

import (
	"context"
	"strings"
	"testing"
	"time"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// callRequest builds the request of one tool call.
func callRequest(tool string) *mcp.CallToolRequest {
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: tool}}
}

// failureTextOf returns the readable content of an error frame.
func failureTextOf(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil {
		t.Fatal("got no error frame")
	}
	if !result.IsError {
		t.Fatal("got a success frame, want an error frame")
	}
	if len(result.Content) != 1 {
		t.Fatalf("got %d content items, want 1", len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("got content %T, want text content", result.Content[0])
	}
	return text.Text
}

// TestToolErrorEncoderPublishesTheDocumentedCode verifies every failure of the
// service reaches the client as a tool error frame that carries the code, the
// namespace, the reference and the retry advice of the _meta contract.
func TestToolErrorEncoderPublishesTheDocumentedCode(t *testing.T) {
	encode := NewToolErrorEncoder()
	request := callRequest(mcpapiv1.ToolWebServerConfigRemove)

	tests := []struct {
		name          string
		err           error
		wantCode      int
		wantRetryable bool
	}{
		{
			name:     "a missing confirmation is not retryable",
			err:      code.WrapC(code.New("the confirm argument is missing"), code.ErrConfirmRequired, "the write needs a confirmation"),
			wantCode: code.ErrConfirmRequired,
		},
		{
			name:     "a missing credential is not retryable",
			err:      code.WrapC(code.New("no token"), code.ErrAuthTokenMissing, "the call carries no credential"),
			wantCode: code.ErrAuthTokenMissing,
		},
		{
			name:          "a throttled probe is retryable",
			err:           code.WrapC(code.New("the gate refused"), code.ErrProbeThrottled, "the probe budget is exhausted"),
			wantCode:      code.ErrProbeThrottled,
			wantRetryable: true,
		},
		{
			name:          "an unreachable backend is retryable",
			err:           code.WrapC(code.New("dial tcp: connection refused"), code.ErrBackendUnavailable, "the backend is down"),
			wantCode:      code.ErrBackendUnavailable,
			wantRetryable: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := encode(context.Background(), request, tc.err)

			text := failureTextOf(t, result)
			if !strings.Contains(text, mcpapiv1.ToolWebServerConfigRemove) {
				t.Fatalf("got %q, want the tool name", text)
			}
			if got := result.Meta[mcpapiv1.MetaKeyErrorCode]; got != tc.wantCode {
				t.Fatalf("got error code %v, want %v", got, tc.wantCode)
			}
			if got := result.Meta[mcpapiv1.MetaKeyErrorNamespace]; got != code.Namespace {
				t.Fatalf("got namespace %v, want %v", got, code.Namespace)
			}
			if got, ok := result.Meta[mcpapiv1.MetaKeyErrorReference].(string); !ok || got == "" {
				t.Fatalf("got reference %v, want the error code document", result.Meta[mcpapiv1.MetaKeyErrorReference])
			}
			if got := result.Meta[mcpapiv1.MetaKeyRetryable]; got != tc.wantRetryable {
				t.Fatalf("got retryable %v, want %v", got, tc.wantRetryable)
			}
			if _, ok := result.Meta[mcpapiv1.MetaKeyRetryAfter]; ok {
				t.Fatal("got a retry delay on a failure that carries none")
			}
		})
	}
}

// retryDelayedError carries the retry delay of a throttled probe, like the one
// the probe gate of the probe package attaches to its failure.
type retryDelayedError struct {
	delay time.Duration
}

// Error implements the error interface.
func (e retryDelayedError) Error() string { return "the probe budget is exhausted" }

// RetryAfter reports how long the caller has to wait before probing again.
func (e retryDelayedError) RetryAfter() time.Duration { return e.delay }

// TestToolErrorEncoderPublishesTheRetryDelay verifies the delay the probe
// package attaches to the cause of a throttled failure reaches the client,
// even though the carrier type is private to the probe package.
func TestToolErrorEncoderPublishesTheRetryDelay(t *testing.T) {
	encode := NewToolErrorEncoder()
	request := callRequest(mcpapiv1.ToolWebServerStatisticsConnectivityCheck)

	err := code.WrapC(retryDelayedError{delay: 1500 * time.Millisecond},
		code.ErrProbeThrottled, "the probe gate refused the probe")

	result := encode(context.Background(), request, err)

	if got, want := result.Meta[mcpapiv1.MetaKeyRetryAfter], (1500 * time.Millisecond).String(); got != want {
		t.Fatalf("got retry-after %v, want %v", got, want)
	}
	if got := result.Meta[mcpapiv1.MetaKeyRetryable]; got != true {
		t.Fatalf("got retryable %v, want true", got)
	}
	if text := failureTextOf(t, result); !strings.Contains(text, "the probe budget is exhausted") {
		t.Fatalf("got %q, want the cause of the coded failure", text)
	}
}

// foreignCoder is a coded failure of another code space, the kind of failure a
// caller must never read as a code of this service.
type foreignCoder struct{}

// Error implements the error interface.
func (foreignCoder) Error() string { return "a foreign failure" }

// Code implements the coder interface.
func (foreignCoder) Code() int { return 1 }

// String implements the coder interface.
func (foreignCoder) String() string { return "a foreign failure" }

// Reference implements the coder interface.
func (foreignCoder) Reference() string { return "https://example.com/errors" }

// Namespace implements the coder interface.
func (foreignCoder) Namespace() string { return "SomeoneElse" }

// HTTPStatus implements the coder interface.
func (foreignCoder) HTTPStatus() int { return 500 }

// TestToolErrorEncoderFallsBackToTheDocumentedDefaults verifies a failure that
// carries no code of the service still reaches the client as a documented one.
func TestToolErrorEncoderFallsBackToTheDocumentedDefaults(t *testing.T) {
	encode := NewToolErrorEncoder()
	request := callRequest(mcpapiv1.ToolGroupGet)

	t.Run("a failure without a code", func(t *testing.T) {
		result := encode(context.Background(), request, code.New("something broke"))

		if got := result.Meta[mcpapiv1.MetaKeyErrorCode]; got != code.ErrBackendError {
			t.Fatalf("got error code %v, want %v", got, code.ErrBackendError)
		}
		if got := result.Meta[mcpapiv1.MetaKeyRetryable]; got != false {
			t.Fatalf("got retryable %v, want false", got)
		}
		if got, ok := result.Meta[mcpapiv1.MetaKeyErrorReference].(string); !ok || got == "" {
			t.Fatalf("got reference %v, want the error code document", result.Meta[mcpapiv1.MetaKeyErrorReference])
		}
	})

	t.Run("a failure of another namespace", func(t *testing.T) {
		result := encode(context.Background(), request, foreignCoder{})

		if got := result.Meta[mcpapiv1.MetaKeyErrorCode]; got != code.ErrBackendError {
			t.Fatalf("got error code %v, want %v", got, code.ErrBackendError)
		}
		if got := result.Meta[mcpapiv1.MetaKeyErrorNamespace]; got != code.Namespace {
			t.Fatalf("got namespace %v, want %v", got, code.Namespace)
		}
	})

	t.Run("an expired deadline", func(t *testing.T) {
		result := encode(context.Background(), request, context.DeadlineExceeded)

		if got := result.Meta[mcpapiv1.MetaKeyErrorCode]; got != code.ErrBackendUnavailable {
			t.Fatalf("got error code %v, want %v", got, code.ErrBackendUnavailable)
		}
		if got := result.Meta[mcpapiv1.MetaKeyRetryable]; got != true {
			t.Fatalf("got retryable %v, want true", got)
		}
	})

	t.Run("a request the transport could not read", func(t *testing.T) {
		result := encode(context.Background(), nil, code.New("something broke"))

		if text := failureTextOf(t, result); !strings.Contains(text, "the Heimdallr call") {
			t.Fatalf("got %q, want the generic subject of a failure without a tool name", text)
		}
	})
}
