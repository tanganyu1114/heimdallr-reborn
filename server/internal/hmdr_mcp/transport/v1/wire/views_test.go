package wire

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestTLSViews_PublishBilingualSchemaDescriptions verifies every field of the
// TLS summaries carries its kebab-case JSON name and a description in both
// languages, the way the SDK derives the published schema.
func TestTLSViews_PublishBilingualSchemaDescriptions(t *testing.T) {
	types := []struct {
		name   string
		typ    reflect.Type
		fields map[string]string
	}{
		{
			name: "ProxyServiceInfoView",
			typ:  reflect.TypeOf(ProxyServiceInfoView{}),
			fields: map[string]string{
				"ProxyTLSClient": "proxy-tls-client",
				"ServerTLS":      "server-tls",
			},
		},
		{
			name: "ProxyTLSClientView",
			typ:  reflect.TypeOf(ProxyTLSClientView{}),
			fields: map[string]string{
				"Enabled":        "enabled",
				"Certificate":    "certificate",
				"CertificateKey": "certificate-key",
			},
		},
		{
			name: "ServerTLSView",
			typ:  reflect.TypeOf(ServerTLSView{}),
			fields: map[string]string{
				"Enabled":        "enabled",
				"Certificate":    "certificate",
				"CertificateKey": "certificate-key",
			},
		},
	}

	for _, entry := range types {
		t.Run(entry.name, func(t *testing.T) {
			for fieldName, wantJSONName := range entry.fields {
				field, found := entry.typ.FieldByName(fieldName)
				if !found {
					t.Fatalf("%s misses the field %s", entry.name, fieldName)
				}
				if jsonName := strings.Split(field.Tag.Get("json"), ",")[0]; jsonName != wantJSONName {
					t.Errorf("%s.%s json name = %q, want %q", entry.name, fieldName, jsonName, wantJSONName)
				}
				description := field.Tag.Get("jsonschema")
				parts := strings.SplitN(description, "\n\n中文：", 2)
				if len(parts) != 2 {
					t.Fatalf("%s.%s description is not bilingual: %q", entry.name, fieldName, description)
				}
				if strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
					t.Errorf("%s.%s description leaves one language empty: %q", entry.name, fieldName, description)
				}
			}
		})
	}
}

// TestTLSViews_MarshalUnderKebabCaseKeys pins the JSON shape of the TLS
// summaries a client reads.
func TestTLSViews_MarshalUnderKebabCaseKeys(t *testing.T) {
	view := ProxyServiceInfoView{
		ProxyTLSClient: &ProxyTLSClientView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/client.crt"},
			CertificateKey: []string{"/etc/nginx/tls/client.key"},
		},
		ServerTLS: &ServerTLSView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/server.crt"},
			CertificateKey: []string{"/etc/nginx/tls/server.key"},
		},
	}

	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal the view: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal the view: %v", err)
	}
	for _, key := range []string{"proxy-tls-client", "server-tls"} {
		summary, ok := fields[key].(map[string]any)
		if !ok {
			t.Fatalf("the view misses the %q object: %s", key, raw)
		}
		for _, wantKey := range []string{"enabled", "certificate", "certificate-key"} {
			if _, found := summary[wantKey]; !found {
				t.Errorf("the %q summary misses the %q key: %v", key, wantKey, summary)
			}
		}
	}

	// A summary without paths publishes only its enabled flag, and an absent
	// summary is omitted from the answer.
	disabled, err := json.Marshal(ProxyServiceInfoView{ServerTLS: &ServerTLSView{}})
	if err != nil {
		t.Fatalf("marshal the disabled view: %v", err)
	}
	var disabledFields map[string]any
	if err := json.Unmarshal(disabled, &disabledFields); err != nil {
		t.Fatalf("unmarshal the disabled view: %v", err)
	}
	if _, found := disabledFields["proxy-tls-client"]; found {
		t.Errorf("the view with an absent client summary carries its key: %s", disabled)
	}
	serverTLS, ok := disabledFields["server-tls"].(map[string]any)
	if !ok {
		t.Fatalf("server-tls = %T, want an object: %s", disabledFields["server-tls"], disabled)
	}
	if len(serverTLS) != 1 || serverTLS["enabled"] != false {
		t.Errorf("the disabled server summary = %v, want only enabled=false", serverTLS)
	}
}
