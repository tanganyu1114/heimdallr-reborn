package token_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

// TestFromHeaderPrecedence checks the extraction order of the two headers and
// the bearer forms the entry accepts.
func TestFromHeaderPrecedence(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		want   string
		ok     bool
	}{
		{
			name:   "dedicated header wins over the bearer token",
			header: http.Header{token.HeaderName: {"from-header"}, token.AuthorizationHeader: {"Bearer from-bearer"}},
			want:   "from-header",
			ok:     true,
		},
		{
			name:   "bearer token is read when the header is absent",
			header: http.Header{token.AuthorizationHeader: {"Bearer from-bearer"}},
			want:   "from-bearer",
			ok:     true,
		},
		{
			name:   "bearer scheme is case insensitive",
			header: http.Header{token.AuthorizationHeader: {"bEaReR mixed-case"}},
			want:   "mixed-case",
			ok:     true,
		},
		{
			name:   "blank dedicated header falls through to the bearer token",
			header: http.Header{token.HeaderName: {"   "}, token.AuthorizationHeader: {"Bearer fallback"}},
			want:   "fallback",
			ok:     true,
		},
		{
			name:   "empty bearer value is rejected",
			header: http.Header{token.AuthorizationHeader: {"Bearer   "}},
			ok:     false,
		},
		{
			name:   "non bearer authorization is rejected",
			header: http.Header{token.AuthorizationHeader: {"Basic dXNlcjpwYXNz"}},
			ok:     false,
		},
		{
			name: "nil header carries nothing",
			ok:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := token.FromHeader(test.header)
			if ok != test.ok || got != test.want {
				t.Fatalf("FromHeader() = (%q, %t), want (%q, %t)", got, ok, test.want, test.ok)
			}
		})
	}
}

// TestFromServerRequestReadsMetaLast checks that the protocol metadata acts as
// the last resort behind the transport headers.
func TestFromServerRequestReadsMetaLast(t *testing.T) {
	fromHeaders := &mcp.ServerRequest[*mcp.CallToolParams]{
		Params: &mcp.CallToolParams{Meta: mcp.Meta{token.MetaKey: "from-meta"}},
		Extra:  &mcp.RequestExtra{Header: http.Header{token.HeaderName: {"from-header"}}},
	}
	if got, ok := token.FromServerRequest(fromHeaders); !ok || got != "from-header" {
		t.Fatalf("header should win over meta, got (%q, %t)", got, ok)
	}

	metaOnly := &mcp.ServerRequest[*mcp.CallToolParams]{
		Params: &mcp.CallToolParams{Meta: mcp.Meta{token.MetaKey: "  from-meta  "}},
	}
	if got, ok := token.FromServerRequest(metaOnly); !ok || got != "from-meta" {
		t.Fatalf("meta fallback trimmed value = (%q, %t), want (\"from-meta\", true)", got, ok)
	}

	nonStringMeta := &mcp.ServerRequest[*mcp.CallToolParams]{
		Params: &mcp.CallToolParams{Meta: mcp.Meta{token.MetaKey: 42}},
	}
	if _, ok := token.FromServerRequest(nonStringMeta); ok {
		t.Fatal("non string meta value must not be accepted")
	}

	if _, ok := token.FromServerRequest[*mcp.CallToolParams](nil); ok {
		t.Fatal("nil request must carry no token")
	}
}

// TestContextRoundTrip checks the context carrier of the credential.
func TestContextRoundTrip(t *testing.T) {
	ctx := context.Background()

	if _, ok := token.FromContext(token.WithContext(ctx, "")); ok {
		t.Fatal("an empty token must leave the context untouched")
	}

	value, ok := token.FromContext(token.WithContext(ctx, "caller-token"))
	if !ok || value != "caller-token" {
		t.Fatalf("FromContext() = (%q, %t), want (\"caller-token\", true)", value, ok)
	}
}

// TestRequire reports the dedicated error code and the guidance text of a
// missing credential, and returns the credential when it is present.
func TestRequire(t *testing.T) {
	if _, err := token.Require(context.Background()); err == nil {
		t.Fatal("Require() must fail without a credential")
	} else {
		if !code.IsCode(err, code.ErrAuthTokenMissing) {
			t.Fatalf("Require() error = %v, want code %d", err, code.ErrAuthTokenMissing)
		}
		// The external text of an error code is the fixed sentence of the
		// document, so the guidance travels as the cause of the coded error.
		cause := code.Cause(err)
		if cause == nil || !strings.Contains(cause.Error(), "authorization page") ||
			!strings.Contains(cause.Error(), "personal API key") {
			t.Fatalf("the cause of the Require() error %q must point at the authorization page sign-in", err)
		}
	}

	value, err := token.Require(token.WithContext(context.Background(), "present"))
	if err != nil || value != "present" {
		t.Fatalf("Require() = (%q, %v), want (\"present\", nil)", value, err)
	}
}

// TestFingerprint checks that the cache key digest is stable, short and never
// exposes the raw credential.
func TestFingerprint(t *testing.T) {
	if got, want := token.Fingerprint(""), probe.AnonymousCaller; got != want {
		t.Fatalf("Fingerprint(\"\") = %q, want %q", got, want)
	}

	first := token.Fingerprint("a-very-secret-token")
	second := token.Fingerprint("a-very-secret-token")
	other := token.Fingerprint("another-token")

	if first != second {
		t.Fatalf("Fingerprint() must be deterministic: %q != %q", first, second)
	}
	if first == other {
		t.Fatalf("different credentials must not share a fingerprint: %q", first)
	}
	if len(first) != 16 {
		t.Fatalf("Fingerprint() length = %d, want 16", len(first))
	}
	if strings.Contains(first, "secret") || first == "a-very-secret-token" {
		t.Fatalf("Fingerprint() %q leaks the raw credential", first)
	}
}

// TestWithSDKContext checks the context handed to the SDK constructor.
func TestWithSDKContext(t *testing.T) {
	ctx := token.WithSDKContext(context.Background(), "sdk-token")
	if got, _ := ctx.Value(mwauthv1.RequestTokenKey).(string); got != "sdk-token" {
		t.Fatalf("SDK context token = %q, want \"sdk-token\"", got)
	}
}
