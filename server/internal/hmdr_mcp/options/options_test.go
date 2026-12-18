package options

import (
	"testing"

	cbgenericoptions "github.com/ClessLi/component-base/pkg/generic_server/options"
	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"

	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
)

// TestOptionsCompleteDropsTheMaterializedURLAuthSection verifies the all-zero
// URL authentication section viper leaves from the mcp.url-auth.* flag
// defaults is cleared before the serving defaults fill it, while a configured
// section is kept and rejected by validation.
func TestOptionsCompleteDropsTheMaterializedURLAuthSection(t *testing.T) {
	materialized := NewOptions()
	materialized.MCPServing.URLAuth = &cbgenericoptions.MCPURLAuthOptions{}
	if err := materialized.Complete(); err != nil {
		t.Fatalf("Complete() returned error: %v", err)
	}
	if materialized.MCPServing.URLAuth != nil {
		t.Fatalf("Complete() kept the all-zero URLAuth section: %+v", materialized.MCPServing.URLAuth)
	}
	if errs := materialized.Validate(); len(errs) != 0 {
		t.Fatalf("the default options must be valid, got %v", errs)
	}

	configured := NewOptions()
	configured.MCPServing.URLAuth = &cbgenericoptions.MCPURLAuthOptions{
		PublicBaseURL: "https://mcp.example.com",
	}
	if err := configured.Complete(); err != nil {
		t.Fatalf("Complete() returned error: %v", err)
	}
	if configured.MCPServing.URLAuth == nil {
		t.Fatal("Complete() dropped a configured URLAuth section")
	}
	if errs := configured.Validate(); len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
}

// TestOptionsApplyToKeepsURLAuthDisabledByDefault verifies the server
// configuration never receives the URL authentication section materialized
// from the flag defaults, so the framework keeps the feature off.
func TestOptionsApplyToKeepsURLAuthDisabledByDefault(t *testing.T) {
	options := NewOptions()
	options.MCPServing.URLAuth = &cbgenericoptions.MCPURLAuthOptions{}
	if err := options.Complete(); err != nil {
		t.Fatalf("Complete() returned error: %v", err)
	}

	cfg := genericserver.NewMCPServerConfig[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]()
	if err := options.ApplyTo(cfg); err != nil {
		t.Fatalf("ApplyTo() returned error: %v", err)
	}
	if cfg.URLAuth != nil {
		t.Fatalf("ApplyTo() enabled the framework URLAuth: %+v", cfg.URLAuth)
	}
}
