package options

import (
	"net/http"
	"strings"
	"time"

	"github.com/ClessLi/component-base/pkg/errors"
)

// ClientOptions configures the downstream Heimdallr client shared by the
// store layer.
//
// The MCP service never authenticates on its own: every outbound request is
// sent with the credential of the MCP caller, so nothing about a service
// account belongs here. Only the address of the API server and the transport
// behaviour shared by all callers are configurable.
type ClientOptions struct {
	// BaseURL is the scheme, host and port of the Heimdallr API server.
	BaseURL string `json:"base-url" mapstructure:"base-url"`

	// Timeout bounds one downstream round trip, including reading the body.
	Timeout time.Duration `json:"timeout" mapstructure:"timeout"`

	// Headers are extra HTTP headers set on every downstream request unless
	// the request already carries that header. They must never carry the
	// caller credential, that one comes from the request context only.
	Headers map[string]string `json:"headers" mapstructure:"headers"`
}

// NewClientOptions returns ClientOptions with the documented defaults.
func NewClientOptions() *ClientOptions {
	return &ClientOptions{
		BaseURL: "http://127.0.0.1:8888",
		Timeout: 30 * time.Second,
		Headers: map[string]string{},
	}
}

// Validate reports the invalid client options.
func (o *ClientOptions) Validate() []error {
	errs := make([]error, 0, 3)

	if o.BaseURL == "" {
		errs = append(errs, errors.New("--client.base-url: must not be empty"))
	} else if !strings.HasPrefix(o.BaseURL, "http://") && !strings.HasPrefix(o.BaseURL, "https://") {
		errs = append(errs, errors.Errorf("--client.base-url %q: must start with http:// or https://", o.BaseURL))
	}

	if o.Timeout < 0 {
		errs = append(errs, errors.Errorf("--client.timeout %v: must be greater than or equal to 0", o.Timeout))
	}

	for name := range o.Headers {
		if strings.TrimSpace(name) == "" {
			errs = append(errs, errors.New("--client.headers: header names must not be empty"))
		}
	}

	return errs
}

// Complete fills in the defaults that depend on the other options and hands
// back the completed section, so the assembly can build the downstream client
// in one chain.
func (o *ClientOptions) Complete() *CompletedClientOptions {
	if o == nil {
		return NewClientOptions().Complete()
	}
	if o.Headers == nil {
		o.Headers = map[string]string{}
	}
	return &CompletedClientOptions{ClientOptions: o}
}

// CompletedClientOptions is a ClientOptions with every default applied.
type CompletedClientOptions struct {
	*ClientOptions
}

// ToCompletedConfig resolves the completed section into the configuration the
// assembly builds the shared HTTP client from.
func (co *CompletedClientOptions) ToCompletedConfig() *ClientConfig {
	if co == nil || co.ClientOptions == nil {
		return NewClientOptions().Complete().ToCompletedConfig()
	}
	return &ClientConfig{
		BaseURL: co.BaseURL,
		Timeout: co.Timeout,
		Headers: co.Headers,
	}
}

// ClientConfig is the resolved downstream client configuration: the address of
// the API server and the transport behaviour shared by every caller.
type ClientConfig struct {
	// BaseURL is the scheme, host and port of the Heimdallr API server.
	BaseURL string

	// Timeout bounds one downstream round trip, including reading the body.
	Timeout time.Duration

	// Headers are extra HTTP headers set on every downstream request unless
	// the request already carries that header.
	Headers map[string]string
}

// NewClient builds the shared HTTP client of the store layer.
//
// The same instance serves every request so the keep-alive connection pool is
// shared as well; the store layer builds one downstream client per request on
// top of it, never one transport per request.
func (c *ClientConfig) NewClient() (*http.Client, error) {
	if c == nil || c.BaseURL == "" {
		return nil, errors.New("the Heimdallr base URL of the downstream client is empty")
	}

	transport, ok := http.DefaultTransport.(*http.Transport)
	var roundTripper http.RoundTripper
	if ok {
		roundTripper = transport.Clone()
	} else {
		roundTripper = http.DefaultTransport
	}
	if len(c.Headers) > 0 {
		roundTripper = &staticHeaders{inner: roundTripper, headers: c.Headers}
	}
	return &http.Client{Timeout: c.Timeout, Transport: roundTripper}, nil
}

// staticHeaders stamps the configured headers onto every request that does
// not carry them yet. It never overwrites a header set by the request itself,
// so a per-caller header always wins over the process wide one.
type staticHeaders struct {
	inner   http.RoundTripper
	headers map[string]string
}

// RoundTrip implements http.RoundTripper.
func (s *staticHeaders) RoundTrip(req *http.Request) (*http.Response, error) {
	for name, value := range s.headers {
		if req.Header.Get(name) == "" {
			req.Header.Set(name, value)
		}
	}
	return s.inner.RoundTrip(req)
}

// CloseIdleConnections releases the idle connections of the wrapped
// transport.
func (s *staticHeaders) CloseIdleConnections() {
	if closer, ok := s.inner.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}
