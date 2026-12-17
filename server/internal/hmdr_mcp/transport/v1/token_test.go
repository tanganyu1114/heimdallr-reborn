package v1

import (
	"context"
	"net/http"
	"testing"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

// TestTokenGuardAcceptsExplicitAndSessionCredentials verifies the resource
// guard prefers an explicit token, accepts a session credential injected into
// the context and keeps refusing a request that carries neither.
func TestTokenGuardAcceptsExplicitAndSessionCredentials(t *testing.T) {
	t.Run("explicit header token", func(t *testing.T) {
		downstream := &recordingNext{}
		header := http.Header{token.HeaderName: {"header-token"}}
		req := newAuthResourceRead(nil, "heimdallr://agents", header, nil)

		if _, err := NewTokenGuard()(downstream.handle)(context.Background(), resourcesReadMethod, req); err != nil {
			t.Fatalf("guard error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
		got, ok := token.FromContext(downstream.calls[0].ctx)
		if !ok || got != "header-token" {
			t.Fatalf("downstream token = (%q, %t), want (\"header-token\", true)", got, ok)
		}
	})

	t.Run("session credential in the context", func(t *testing.T) {
		downstream := &recordingNext{}
		ctx := token.WithContext(context.Background(), "session-token")
		req := newAuthResourceRead(nil, "heimdallr://agents", nil, nil)

		if _, err := NewTokenGuard()(downstream.handle)(ctx, resourcesReadMethod, req); err != nil {
			t.Fatalf("guard error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
		got, ok := token.FromContext(downstream.calls[0].ctx)
		if !ok || got != "session-token" {
			t.Fatalf("downstream token = (%q, %t), want (\"session-token\", true)", got, ok)
		}
	})

	t.Run("explicit token wins over the session credential", func(t *testing.T) {
		downstream := &recordingNext{}
		ctx := token.WithContext(context.Background(), "session-token")
		header := http.Header{token.AuthorizationHeader: {"Bearer explicit-bearer"}}
		req := newAuthResourceRead(nil, "heimdallr://agents", header, nil)

		if _, err := NewTokenGuard()(downstream.handle)(ctx, resourcesReadMethod, req); err != nil {
			t.Fatalf("guard error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
		got, ok := token.FromContext(downstream.calls[0].ctx)
		if !ok || got != "explicit-bearer" {
			t.Fatalf("downstream token = (%q, %t), want (\"explicit-bearer\", true)", got, ok)
		}
	})

	t.Run("no credential", func(t *testing.T) {
		downstream := &recordingNext{}
		req := newAuthResourceRead(nil, "heimdallr://agents", nil, nil)

		result, err := NewTokenGuard()(downstream.handle)(context.Background(), resourcesReadMethod, req)
		if result != nil {
			t.Fatalf("guard result = %#v, want nil", result)
		}
		if !code.IsCode(err, code.ErrAuthTokenMissing) {
			t.Fatalf("guard error = %v, want code %d", err, code.ErrAuthTokenMissing)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("tool call passes through", func(t *testing.T) {
		downstream := &recordingNext{}
		req := newAuthToolCall(nil, mcpapiv1.ToolGroupGet, nil, nil)

		if _, err := NewTokenGuard()(downstream.handle)(context.Background(), toolsCallMethod, req); err != nil {
			t.Fatalf("guard error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
		if _, found := token.FromContext(downstream.calls[0].ctx); found {
			t.Fatal("the guard must leave a tool call context untouched")
		}
	})
}

// TestTokenEnricherKeepsSessionCredential verifies the tool enricher installs
// the meta holder and keeps a session credential already injected by the outer
// middleware, while an explicit token still overrides it.
func TestTokenEnricherKeepsSessionCredential(t *testing.T) {
	enricher := NewTokenEnricher()

	t.Run("keeps the session credential", func(t *testing.T) {
		ctx := token.WithContext(context.Background(), "session-token")
		req := newAuthToolCall(nil, mcpapiv1.ToolGroupGet, nil, nil)

		enriched, err := enricher(ctx, req)
		if err != nil {
			t.Fatalf("enricher error = %v, want nil", err)
		}
		if mcpapiv1.MetaHolderFromContext(enriched) == nil {
			t.Fatal("the enricher must install a meta holder")
		}
		got, ok := token.FromContext(enriched)
		if !ok || got != "session-token" {
			t.Fatalf("enriched token = (%q, %t), want (\"session-token\", true)", got, ok)
		}
	})

	t.Run("explicit token overrides the session credential", func(t *testing.T) {
		ctx := token.WithContext(context.Background(), "session-token")
		header := http.Header{token.HeaderName: {"explicit-token"}}
		req := newAuthToolCall(nil, mcpapiv1.ToolGroupGet, header, nil)

		enriched, err := enricher(ctx, req)
		if err != nil {
			t.Fatalf("enricher error = %v, want nil", err)
		}
		got, ok := token.FromContext(enriched)
		if !ok || got != "explicit-token" {
			t.Fatalf("enriched token = (%q, %t), want (\"explicit-token\", true)", got, ok)
		}
	})

	t.Run("no token at all", func(t *testing.T) {
		req := newAuthToolCall(nil, mcpapiv1.ToolGroupGet, nil, nil)

		enriched, err := enricher(context.Background(), req)
		if err != nil {
			t.Fatalf("enricher error = %v, want nil", err)
		}
		if mcpapiv1.MetaHolderFromContext(enriched) == nil {
			t.Fatal("the enricher must install a meta holder")
		}
		if _, found := token.FromContext(enriched); found {
			t.Fatal("the enricher must not invent a credential")
		}
	})
}
