// Package local is the store implementation of the Heimdallr MCP service.
//
// It is the only package of the service that reaches the Heimdallr API server,
// and it does so through the client SDK of the project only: no direct HTTP
// call and no database access. The package is free of the options package; the
// server assembly resolves the configuration and injects the shared HTTP
// client, the base URL and the connectivity cache.
//
// Every call builds a fresh SDK client bound to the context of its caller,
// because the services of the SDK capture the context they are built with.
// Caching a client instance would send the credential of one caller with the
// request of another.
package local

import (
	"net/http"

	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"

	"github.com/ClessLi/component-base/pkg/errors"
)

// storeFactory owns the pieces the domain accessors share and hands out one
// accessor per domain.
type storeFactory struct {
	clients *clientBuilder
	answers *ConnectivityAnswers
}

// NewStoreFactory builds the store layer on top of the Heimdallr client SDK.
//
// The HTTP client, the base URL and the connectivity cache come from the
// server assembly instead of the options package: the store needs a working
// transport, the address of the API server and one cache shared by every
// call, not the configuration surface behind them. The store only borrows the
// client: the assembly owns it and releases it, so no accessor closes it.
//
// A nil cache is accepted: every connectivity check then runs as a plain
// probe, still bounded by the probe gate only when a cache was injected.
func NewStoreFactory(baseURL string, httpClient *http.Client, answers *ConnectivityAnswers) (storev1.Factory, error) {
	if httpClient == nil {
		return nil, errors.New("the HTTP client of the store is nil")
	}

	return &storeFactory{
		clients: &clientBuilder{httpClient: httpClient, baseURL: baseURL},
		answers: answers,
	}, nil
}

// AgentInfos returns the agent inventory accessor.
func (f *storeFactory) AgentInfos() storev1.AgentInfoStore {
	return &agentInfoReader{owner: f}
}

// Groups returns the group accessor.
func (f *storeFactory) Groups() storev1.GroupStore {
	return &groupReader{owner: f}
}

// Hosts returns the host accessor.
func (f *storeFactory) Hosts() storev1.HostStore {
	return &hostReader{owner: f}
}

// WebServerConfigs returns the configuration accessor.
func (f *storeFactory) WebServerConfigs() storev1.WebServerConfigStore {
	return &webServerConfigAccess{owner: f}
}

// WebServerStatistics returns the statistics and probe accessor.
func (f *storeFactory) WebServerStatistics() storev1.WebServerStatisticsStore {
	return &webServerStatisticsAccess{owner: f}
}

// WebServerBinCMDs returns the binary command accessor.
func (f *storeFactory) WebServerBinCMDs() storev1.WebServerBinCMDStore {
	return &webServerBinCMDAccess{owner: f}
}
