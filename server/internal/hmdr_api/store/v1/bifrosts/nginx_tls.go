package bifrosts

import (
	"regexp"
	"strings"

	v1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"

	nginx_context "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context_type"
)

// maxAncestorDepth bounds the walk up the context tree, so a malformed tree
// cannot turn the lookup into an endless loop.
const maxAncestorDepth = 32

// walkAncestors visits ctx and its ancestors, nearest first, stopping as soon
// as visit reports true or the tree ends.
func walkAncestors(ctx nginx_context.Context, visit func(nginx_context.Context) bool) {
	for depth := 0; ctx != nil && depth < maxAncestorDepth; depth++ {
		if visit(ctx) {
			return
		}
		father := ctx.Father()
		if father == nil || father == ctx {
			return
		}
		ctx = father
	}
}

// collectProxyTLSClient summarizes the client side mutual TLS of one proxied
// service. The given context is the parent of the proxy_pass context; the walk
// keeps the nearest enabled level that declares proxy_ssl_certificate or
// proxy_ssl_certificate_key, following the nginx inheritance rule that a level
// declaring any proxy_ssl_* directive overrides the levels above. Only the
// certificate and key file paths are reported.
func collectProxyTLSClient(proxyPassFatherCtx nginx_context.Context) *v1.ProxyTLSClientConfig {
	cfg := &v1.ProxyTLSClientConfig{}
	walkAncestors(proxyPassFatherCtx, func(ctx nginx_context.Context) bool {
		switch ctx.Type() {
		case context_type.TypeLocation, context_type.TypeIf, context_type.TypeServer,
			context_type.TypeHttp, context_type.TypeStream:
			if ctx.IsEnabled() {
				certs := directiveParams(ctx, "proxy_ssl_certificate")
				keys := directiveParams(ctx, "proxy_ssl_certificate_key")
				if len(certs) > 0 || len(keys) > 0 {
					cfg.Enabled = true
					cfg.Certificate = certs
					cfg.CertificateKey = keys
					return true
				}
			}
		}
		return false
	})
	return cfg
}

// collectServerTLS summarizes the HTTPS configuration of one HTTP server. The
// server counts as HTTPS when a listen directive of the server carries the ssl
// flag or the server declares ssl on. Only the certificate and key file paths
// are reported, falling back to the parent http context when the server
// declares neither.
func collectServerTLS(srvCtx, httpCtx nginx_context.Context) *v1.ServerTLSConfig {
	cfg := &v1.ServerTLSConfig{}
	if srvCtx == nil || srvCtx.Type() != context_type.TypeServer || !srvCtx.IsEnabled() {
		return cfg
	}
	if !serverServesHTTPS(srvCtx) {
		return cfg
	}

	certs := directiveParams(srvCtx, "ssl_certificate")
	keys := directiveParams(srvCtx, "ssl_certificate_key")
	if len(certs) == 0 && len(keys) == 0 &&
		httpCtx != nil && httpCtx.Type() == context_type.TypeHttp && httpCtx.IsEnabled() {
		certs = directiveParams(httpCtx, "ssl_certificate")
		keys = directiveParams(httpCtx, "ssl_certificate_key")
	}
	if len(certs) == 0 && len(keys) == 0 {
		return cfg
	}
	cfg.Enabled = true
	cfg.Certificate = certs
	cfg.CertificateKey = keys
	return cfg
}

// collectServerTLSForProxyPass finds the HTTP server above a proxy_pass and
// summarizes the server TLS of that server. Stream servers do not serve
// server side HTTPS here and hand back an empty summary.
func collectServerTLSForProxyPass(proxyPassCtx nginx_context.Context) *v1.ServerTLSConfig {
	cfg := &v1.ServerTLSConfig{}
	if proxyPassCtx == nil {
		return cfg
	}
	walkAncestors(proxyPassCtx.Father(), func(ctx nginx_context.Context) bool {
		if ctx.Type() != context_type.TypeServer {
			return false
		}
		httpCtx := ctx.Father()
		if httpCtx == nil || httpCtx.Type() != context_type.TypeHttp {
			return true
		}
		cfg = collectServerTLS(ctx, httpCtx)
		return true
	})
	return cfg
}

// serverServesHTTPS reports whether a server context serves HTTPS.
func serverServesHTTPS(srvCtx nginx_context.Context) bool {
	for _, params := range directiveParams(srvCtx, "listen") {
		for _, field := range strings.Fields(params) {
			if field == "ssl" {
				return true
			}
		}
	}
	for _, params := range directiveParams(srvCtx, "ssl") {
		if strings.EqualFold(strings.TrimSpace(params), "on") {
			return true
		}
	}
	return false
}

// directiveParams returns the params of the enabled direct child directives of
// one context that carry the given name, in declaration order.
func directiveParams(ctx nginx_context.Context, name string) []string {
	if ctx == nil || !ctx.IsEnabled() {
		return nil
	}
	params := make([]string, 0)
	next := ctx.ChildrenPosSet().QueryAll(nginx_context.NewKeyWordsByType(context_type.TypeDirective).
		SetCascaded(false).
		SetRegexpMatchingValue(`^` + regexp.QuoteMeta(name) + `\s+`).
		SetSkipQueryFilter(nginx_context.SkipDisabledCtxFilterFunc)).
		Map(
			func(pos nginx_context.Pos) (nginx_context.Pos, error) {
				// Keep the position untouched, so a malformed target is skipped
				// instead of aborting the whole query.
				if target := pos.Target(); target != nil && target.Error() == nil {
					if directive, ok := target.(*local.Directive); ok {
						if value := normalizeDirectiveParam(directive.Params); value != "" {
							params = append(params, value)
						}
					}
				}

				return pos, nil
			},
		)
	if next.Error() != nil {
		return nil
	}
	return params
}

// normalizeDirectiveParam trims a directive parameter and drops the outer
// quoting nginx accepts around file paths.
func normalizeDirectiveParam(param string) string {
	value := strings.TrimSpace(param)
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			value = strings.TrimSpace(value[1 : len(value)-1])
		}
	}
	return value
}
