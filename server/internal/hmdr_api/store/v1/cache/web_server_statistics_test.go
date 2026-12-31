package cache

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	metav1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_api/store/v1"

	bifrostv1 "github.com/ClessLi/bifrost/api/bifrost/v1"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
	"go.uber.org/mock/gomock"
)

const statisticsTestConfigPath = "C:\\config_test\\nginx.conf"

// statisticsFixture holds one HTTP and one stream proxied service together
// with the answers the decorated store hands back for them.
type statisticsFixture struct {
	opts         metav1.WebServerOptions
	httpPos      metav1.ConfigContextPos
	streamPos    metav1.ConfigContextPos
	httpSocket   *local.Socket
	streamSocket *local.Socket
	httpCheck    metav1.ProxyServiceInfo
	streamCheck  metav1.ProxyServiceInfo
}

func newStatisticsFixture() *statisticsFixture {
	fixture := &statisticsFixture{
		opts:      metav1.WebServerOptions{GroupID: 1, HostID: 2, ServerName: "web-a"},
		httpPos:   metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{3, 1}},
		streamPos: metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{4, 1}},
		httpSocket: &local.Socket{
			IPv4: "127.0.0.1", Port: 8080,
			TCPConnectivity: bifrostv1.NetUnknown, UDPConnectivity: bifrostv1.NetUnknown,
		},
		streamSocket: &local.Socket{
			IPv4: "10.0.0.22", Port: 22,
			TCPConnectivity: bifrostv1.NetUnknown, UDPConnectivity: bifrostv1.NetUnknown,
		},
	}
	// The snapshot sockets carry a UDP state even for HTTP on purpose: the
	// decorator must copy the TCP state only for an HTTP proxied service.
	fixture.httpCheck = metav1.ProxyServiceInfo{
		ServerName: "http.example.test", ServerPort: 80, Location: "/api",
		ProxyOriginalURL: "http://127.0.0.1:8080", ProxyProtocol: "HTTP",
		ProxyAddress: []local.ProxiedAddress{{
			DomainName: "127.0.0.1", Port: 8080,
			Sockets: []*local.Socket{{
				IPv4: "127.0.0.1", Port: 8080,
				TCPConnectivity: bifrostv1.NetReachable, UDPConnectivity: bifrostv1.NetReachable,
			}},
		}},
		ContextPos: fixture.httpPos,
		ProxyTLSClient: &metav1.ProxyTLSClientConfig{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/client.crt"},
			CertificateKey: []string{"/etc/nginx/tls/client.key"},
		},
		ServerTLS: &metav1.ServerTLSConfig{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/server.crt"},
			CertificateKey: []string{"/etc/nginx/tls/server.key"},
		},
	}
	fixture.streamCheck = metav1.ProxyServiceInfo{
		ServerPort: 2222, ProxyOriginalURL: "tcp.example.test:22", ProxyProtocol: "TCP/UDP",
		ProxyAddress: []local.ProxiedAddress{{
			DomainName: "tcp.example.test", Port: 22,
			Sockets: []*local.Socket{{
				IPv4: "10.0.0.22", Port: 22,
				TCPConnectivity: bifrostv1.NetUnreachable, UDPConnectivity: bifrostv1.NetReachable,
			}},
		}},
		ContextPos:     fixture.streamPos,
		ProxyTLSClient: &metav1.ProxyTLSClientConfig{},
		ServerTLS:      &metav1.ServerTLSConfig{},
	}
	return fixture
}

// rows lists the proxied services as the decorated store reads them: the
// sockets are shared with the parsed configuration, as in production, so any
// write of the decorator onto them shows up on the fixture.
func (f *statisticsFixture) rows() []metav1.ProxyServiceInfo {
	return []metav1.ProxyServiceInfo{
		{
			ServerName: "http.example.test", ServerPort: 80, Location: "/api",
			ProxyOriginalURL: "http://127.0.0.1:8080", ProxyProtocol: "HTTP",
			ProxyAddress: []local.ProxiedAddress{{
				DomainName: "127.0.0.1", Port: 8080,
				Sockets: []*local.Socket{f.httpSocket},
			}},
			ContextPos:     f.httpPos,
			ProxyTLSClient: &metav1.ProxyTLSClientConfig{},
			ServerTLS:      &metav1.ServerTLSConfig{},
		},
		{
			ServerPort: 2222, ProxyOriginalURL: "tcp.example.test:22", ProxyProtocol: "TCP/UDP",
			ProxyAddress: []local.ProxiedAddress{{
				DomainName: "tcp.example.test", Port: 22,
				Sockets: []*local.Socket{f.streamSocket},
			}},
			ContextPos:     f.streamPos,
			ProxyTLSClient: &metav1.ProxyTLSClientConfig{},
			ServerTLS:      &metav1.ServerTLSConfig{},
		},
	}
}

// newStatisticsMocks builds the decorated backend with its statistics store
// already wired into the factory.
func newStatisticsMocks(t *testing.T) (*storev1.MockFactory, *storev1.MockWebServerStatisticsStore) {
	t.Helper()
	ctrl := gomock.NewController(t)
	factory := storev1.NewMockFactory(ctrl)
	stats := storev1.NewMockWebServerStatisticsStore(ctrl)
	factory.EXPECT().WebServerStatistics().AnyTimes().Return(stats)
	return factory, stats
}

// newStatisticsTestCacheStore decorates the given backend and closes the
// connectivity cache when the test ends.
func newStatisticsTestCacheStore(t *testing.T, next storev1.Factory, settings ConnectivitySettings) *cacheStore {
	t.Helper()
	decorated := GetCacheStore(next, time.Minute, settings)
	cacheStore, ok := decorated.(*cacheStore)
	if !ok {
		t.Fatalf("GetCacheStore() = %T, want *cacheStore", decorated)
	}
	t.Cleanup(func() { cacheStore.connectivity().Close() })
	return cacheStore
}

func assertProxyRowSockets(
	t *testing.T, rows []metav1.ProxyServiceInfo,
	httpTCP, httpUDP, streamTCP, streamUDP bifrostv1.NetworkConnectivity,
) {
	t.Helper()
	if len(rows) != 2 {
		t.Fatalf("GetProxyServiceInfo() returned %d rows, want 2", len(rows))
	}
	assertRowSocket(t, rows[0], httpTCP, httpUDP)
	assertRowSocket(t, rows[1], streamTCP, streamUDP)
}

func assertRowSocket(t *testing.T, row metav1.ProxyServiceInfo, tcp, udp bifrostv1.NetworkConnectivity) {
	t.Helper()
	if len(row.ProxyAddress) != 1 || len(row.ProxyAddress[0].Sockets) != 1 {
		t.Fatalf("the %q row carries unexpected addresses: %+v", row.ProxyProtocol, row.ProxyAddress)
	}
	socket := row.ProxyAddress[0].Sockets[0]
	if socket.TCPConnectivity != tcp || socket.UDPConnectivity != udp {
		t.Fatalf("the %q row socket = (%d, %d), want (%d, %d)",
			row.ProxyProtocol, socket.TCPConnectivity, socket.UDPConnectivity, tcp, udp)
	}
}

func Test_webServerStatisticsStore_GetProxyServiceInfo_NeverProbes(t *testing.T) {
	fixture := newStatisticsFixture()
	factory, stats := newStatisticsMocks(t)
	cacheStore := newStatisticsTestCacheStore(t, factory, connectivityTestSettings(newFakeConnectivityClock(), nil))
	decorated := cacheStore.WebServerStatistics()

	// No ConnectivityCheckOfProxyService expectation: the list must neither
	// probe nor ask the decorated store for a check.
	stats.EXPECT().GetProxyServiceInfo(gomock.Any(), fixture.opts).Times(2).DoAndReturn(
		func(context.Context, metav1.WebServerOptions) ([]metav1.ProxyServiceInfo, error) {
			return fixture.rows(), nil
		},
	)

	for i := 0; i < 2; i++ {
		rows, err := decorated.GetProxyServiceInfo(context.Background(), fixture.opts)
		if err != nil {
			t.Fatalf("call %d: GetProxyServiceInfo() error = %v", i, err)
		}
		assertProxyRowSockets(
			t, rows,
			bifrostv1.NetUnknown, bifrostv1.NetUnknown,
			bifrostv1.NetUnknown, bifrostv1.NetUnknown,
		)
	}
	if got := cacheStore.connectivity().entryCount(); got != 0 {
		t.Fatalf("GetProxyServiceInfo() remembered %d answers, want 0", got)
	}
}

func Test_webServerStatisticsStore_ConnectivityCheckOfProxyService_CachesAndListFillsSockets(t *testing.T) {
	fixture := newStatisticsFixture()
	factory, stats := newStatisticsMocks(t)
	clock := newFakeConnectivityClock()
	cacheStore := newStatisticsTestCacheStore(t, factory, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SuccessTTL = time.Minute
	}))
	decorated := cacheStore.WebServerStatistics()

	stats.EXPECT().GetProxyServiceInfo(gomock.Any(), fixture.opts).Times(3).DoAndReturn(
		func(context.Context, metav1.WebServerOptions) ([]metav1.ProxyServiceInfo, error) {
			return fixture.rows(), nil
		},
	)
	stats.EXPECT().ConnectivityCheckOfProxyService(gomock.Any(), fixture.opts, fixture.httpPos).Times(1).Return(fixture.httpCheck, nil)
	stats.EXPECT().ConnectivityCheckOfProxyService(gomock.Any(), fixture.opts, fixture.streamPos).Times(1).Return(fixture.streamCheck, nil)

	// Before any check the list carries the unanswered sockets.
	rows, err := decorated.GetProxyServiceInfo(context.Background(), fixture.opts)
	if err != nil {
		t.Fatalf("the first GetProxyServiceInfo() error = %v", err)
	}
	assertProxyRowSockets(
		t, rows,
		bifrostv1.NetUnknown, bifrostv1.NetUnknown,
		bifrostv1.NetUnknown, bifrostv1.NetUnknown,
	)

	// The HTTP check is cached, so its second call runs no probe; the Times(1)
	// expectation above proves the decorator never asked the backend twice.
	checked, err := decorated.ConnectivityCheckOfProxyService(context.Background(), fixture.opts, fixture.httpPos)
	if err != nil {
		t.Fatalf("the HTTP ConnectivityCheckOfProxyService() error = %v", err)
	}
	if !reflect.DeepEqual(checked, fixture.httpCheck) {
		t.Fatalf("the HTTP check = %+v, want %+v", checked, fixture.httpCheck)
	}
	cached, err := decorated.ConnectivityCheckOfProxyService(context.Background(), fixture.opts, fixture.httpPos)
	if err != nil {
		t.Fatalf("the cached HTTP ConnectivityCheckOfProxyService() error = %v", err)
	}
	if !reflect.DeepEqual(cached, fixture.httpCheck) {
		t.Fatalf("the cached HTTP check = %+v, want %+v", cached, fixture.httpCheck)
	}

	// The list fills the remembered TCP state of the HTTP service and leaves
	// its UDP state alone, since the HTTP check covers TCP only.
	rows, err = decorated.GetProxyServiceInfo(context.Background(), fixture.opts)
	if err != nil {
		t.Fatalf("the second GetProxyServiceInfo() error = %v", err)
	}
	assertProxyRowSockets(
		t, rows,
		bifrostv1.NetReachable, bifrostv1.NetUnknown,
		bifrostv1.NetUnknown, bifrostv1.NetUnknown,
	)
	if fixture.httpSocket.TCPConnectivity != bifrostv1.NetUnknown || fixture.httpSocket.UDPConnectivity != bifrostv1.NetUnknown {
		t.Fatalf("the decorator wrote the remembered state into the parsed configuration: %+v", *fixture.httpSocket)
	}

	// The stream check covers TCP and UDP, and the list fills both.
	checked, err = decorated.ConnectivityCheckOfProxyService(context.Background(), fixture.opts, fixture.streamPos)
	if err != nil {
		t.Fatalf("the stream ConnectivityCheckOfProxyService() error = %v", err)
	}
	if !reflect.DeepEqual(checked, fixture.streamCheck) {
		t.Fatalf("the stream check = %+v, want %+v", checked, fixture.streamCheck)
	}
	rows, err = decorated.GetProxyServiceInfo(context.Background(), fixture.opts)
	if err != nil {
		t.Fatalf("the third GetProxyServiceInfo() error = %v", err)
	}
	assertProxyRowSockets(
		t, rows,
		bifrostv1.NetReachable, bifrostv1.NetUnknown,
		bifrostv1.NetUnreachable, bifrostv1.NetReachable,
	)
	if fixture.streamSocket.TCPConnectivity != bifrostv1.NetUnknown || fixture.streamSocket.UDPConnectivity != bifrostv1.NetUnknown {
		t.Fatalf("the decorator wrote the remembered state into the parsed configuration: %+v", *fixture.streamSocket)
	}
}

func Test_webServerStatisticsStore_ExportProxyServiceInfoToExcel_PassesThrough(t *testing.T) {
	fixture := newStatisticsFixture()
	factory, stats := newStatisticsMocks(t)
	cacheStore := newStatisticsTestCacheStore(t, factory, connectivityTestSettings(newFakeConnectivityClock(), nil))
	decorated := cacheStore.WebServerStatistics()

	// No ConnectivityCheckOfProxyService expectation: exporting reads the
	// configuration only and must never probe.
	workbook := []byte("workbook-bytes")
	stats.EXPECT().ExportProxyServiceInfoToExcel(gomock.Any(), fixture.opts).Times(1).Return(workbook, nil)

	got, err := decorated.ExportProxyServiceInfoToExcel(context.Background(), fixture.opts)
	if err != nil {
		t.Fatalf("ExportProxyServiceInfoToExcel() error = %v", err)
	}
	if !bytes.Equal(got, workbook) {
		t.Fatalf("ExportProxyServiceInfoToExcel() = %q, want the workbook of the decorated store", got)
	}
	if entries := cacheStore.connectivity().entryCount(); entries != 0 {
		t.Fatalf("ExportProxyServiceInfoToExcel() remembered %d answers, want 0", entries)
	}
}

func Test_cacheStore_ReleaseConfigCache_InvalidatesRememberedConnectivity(t *testing.T) {
	fixture := newStatisticsFixture()
	factory, stats := newStatisticsMocks(t)
	clock := newFakeConnectivityClock()
	cacheStore := newStatisticsTestCacheStore(t, factory, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SuccessTTL = time.Minute
	}))
	decorated := cacheStore.WebServerStatistics()

	stats.EXPECT().ConnectivityCheckOfProxyService(gomock.Any(), fixture.opts, fixture.httpPos).Times(2).Return(fixture.httpCheck, nil)

	if _, err := decorated.ConnectivityCheckOfProxyService(context.Background(), fixture.opts, fixture.httpPos); err != nil {
		t.Fatalf("the first ConnectivityCheckOfProxyService() error = %v", err)
	}
	// A second check inside the fresh lifetime is served from the cache, so
	// the decorated store stays at one call.
	if _, err := decorated.ConnectivityCheckOfProxyService(context.Background(), fixture.opts, fixture.httpPos); err != nil {
		t.Fatalf("the cached ConnectivityCheckOfProxyService() error = %v", err)
	}

	cacheStore.ReleaseConfigCache(fixture.opts)
	if got := cacheStore.connectivity().entryCount(); got != 0 {
		t.Fatalf("ReleaseConfigCache() kept %d answers, want 0", got)
	}

	// The next check probes again, which the Times(2) expectation proves.
	if _, err := decorated.ConnectivityCheckOfProxyService(context.Background(), fixture.opts, fixture.httpPos); err != nil {
		t.Fatalf("the check after the write error = %v", err)
	}
}

func Test_webServerConfigStore_WritesInvalidateRememberedConnectivity(t *testing.T) {
	fixture := newStatisticsFixture()
	opts := fixture.opts
	fingerprints := utilsV3.ConfigFingerprints{statisticsTestConfigPath: "fingerprint"}
	cloneContextMeta := metav1.TargetConfigContextOptions[metav1.CloneConfigContextMeta]{
		Position: metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{0}},
		TargetContext: metav1.CloneConfigContextMeta{
			ConfigContextPos: metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{1}},
		},
	}
	newContextMeta := metav1.TargetConfigContextOptions[metav1.NewConfigContextMeta]{
		Position: metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{0}},
		TargetContext: metav1.NewConfigContextMeta{
			Enabled: true, ContextValue: "server {}",
		},
	}
	enabledStateMeta := metav1.TargetConfigContextOptions[metav1.ConfigContextEnabledStateMeta]{
		Position: metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{0}},
		TargetContext: metav1.ConfigContextEnabledStateMeta{
			Enabled: false,
		},
	}
	removePos := metav1.ConfigContextPos{Config: statisticsTestConfigPath, ContextPosPath: []int{2}}
	configData := []byte("{}")

	tests := []struct {
		name  string
		write func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error
	}{
		{
			name: "InsertWithClone",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().InsertWithClone(gomock.Any(), opts, fingerprints, cloneContextMeta, false).Return(nil)
				return store.InsertWithClone(context.Background(), opts, fingerprints, cloneContextMeta, false)
			},
		},
		{
			name: "InsertWithNew",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().InsertWithNew(gomock.Any(), opts, fingerprints, newContextMeta, false).Return(nil)
				return store.InsertWithNew(context.Background(), opts, fingerprints, newContextMeta, false)
			},
		},
		{
			name: "Remove",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().Remove(gomock.Any(), opts, fingerprints, removePos).Return(nil)
				return store.Remove(context.Background(), opts, fingerprints, removePos)
			},
		},
		{
			name: "UpdateConfig",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().UpdateConfig(gomock.Any(), opts, fingerprints, configData).Return(nil)
				return store.UpdateConfig(context.Background(), opts, fingerprints, configData)
			},
		},
		{
			name: "ModifyWithClone",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().ModifyWithClone(gomock.Any(), opts, fingerprints, cloneContextMeta).Return(nil)
				return store.ModifyWithClone(context.Background(), opts, fingerprints, cloneContextMeta)
			},
		},
		{
			name: "ModifyWithNew",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().ModifyWithNew(gomock.Any(), opts, fingerprints, newContextMeta).Return(nil)
				return store.ModifyWithNew(context.Background(), opts, fingerprints, newContextMeta)
			},
		},
		{
			name: "ChangeContextEnabledState",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().ChangeContextEnabledState(gomock.Any(), opts, fingerprints, enabledStateMeta).Return(nil)
				return store.ChangeContextEnabledState(context.Background(), opts, fingerprints, enabledStateMeta)
			},
		},
		{
			name: "ModifyContextValue",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().ModifyContextValue(gomock.Any(), opts, fingerprints, newContextMeta).Return(nil)
				return store.ModifyContextValue(context.Background(), opts, fingerprints, newContextMeta)
			},
		},
		{
			name: "Move",
			write: func(store storev1.WebServerConfigStore, mock *storev1.MockWebServerConfigStore) error {
				mock.EXPECT().Move(gomock.Any(), opts, fingerprints, cloneContextMeta, false).Return(nil)
				return store.Move(context.Background(), opts, fingerprints, cloneContextMeta, false)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			factory := storev1.NewMockFactory(ctrl)
			stats := storev1.NewMockWebServerStatisticsStore(ctrl)
			configStore := storev1.NewMockWebServerConfigStore(ctrl)
			factory.EXPECT().WebServerStatistics().AnyTimes().Return(stats)
			factory.EXPECT().WebServerConfigs().AnyTimes().Return(configStore)
			cacheStore := newStatisticsTestCacheStore(t, factory, connectivityTestSettings(newFakeConnectivityClock(), nil))

			stats.EXPECT().ConnectivityCheckOfProxyService(gomock.Any(), opts, fixture.httpPos).Times(1).Return(fixture.httpCheck, nil)
			if _, err := cacheStore.WebServerStatistics().ConnectivityCheckOfProxyService(context.Background(), opts, fixture.httpPos); err != nil {
				t.Fatalf("ConnectivityCheckOfProxyService() error = %v", err)
			}
			if got := cacheStore.connectivity().entryCount(); got != 1 {
				t.Fatalf("the cache remembered %d answers, want 1", got)
			}

			if err := tt.write(cacheStore.WebServerConfigs(), configStore); err != nil {
				t.Fatalf("%s() error = %v", tt.name, err)
			}
			if got := cacheStore.connectivity().entryCount(); got != 0 {
				t.Fatalf("%s() kept %d connectivity answers, want 0", tt.name, got)
			}
		})
	}
}

func Test_cacheStore_Close_StopsConnectivitySweep(t *testing.T) {
	ctrl := gomock.NewController(t)
	factory := storev1.NewMockFactory(ctrl)
	factory.EXPECT().Close().Times(1).Return(nil)
	decorated := GetCacheStore(factory, time.Minute, connectivityTestSettings(newFakeConnectivityClock(), func(s *ConnectivitySettings) {
		s.SweepInterval = 5 * time.Millisecond
	}))
	cacheStore, ok := decorated.(*cacheStore)
	if !ok {
		t.Fatalf("GetCacheStore() = %T, want *cacheStore", decorated)
	}
	conn := cacheStore.connectivity()

	if err := cacheStore.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	select {
	case <-conn.doneCh:
	default:
		t.Fatal("Close() returned while the connectivity sweep still runs")
	}
}

func Test_cacheStore_HandBuiltReleaseConfigCacheToleratesMissingConnectivity(t *testing.T) {
	cacheStore := &cacheStore{
		cache: &groupsCache{
			cache:  make(map[uint]*hostsCache),
			locker: &sync.RWMutex{},
		},
	}
	// The hand built store carries no connectivity settings, so the lazily
	// built cache stays disabled and every call must remain safe.
	cacheStore.ReleaseConfigCache(metav1.WebServerOptions{GroupID: 1, HostID: 2, ServerName: "web-a"})
	conn := cacheStore.connectivity()
	if conn == nil {
		t.Fatal("connectivity() = nil on a hand built store")
	}
	t.Cleanup(conn.Close)
	if got := conn.entryCount(); got != 0 {
		t.Fatalf("the disabled cache remembered %d answers, want 0", got)
	}
}

func Test_webServerOptions_CarriesNoConnectivityOption(t *testing.T) {
	optionsType := reflect.TypeOf(metav1.WebServerOptions{})
	for i := 0; i < optionsType.NumField(); i++ {
		field := optionsType.Field(i)
		descriptor := strings.ToLower(field.Name + " " + field.Tag.Get("json") + " " + field.Tag.Get("form"))
		if strings.Contains(descriptor, "connectivity") {
			t.Fatalf("WebServerOptions carries the connectivity option %q", field.Name)
		}
	}
}

func Test_connectivityChecksUDP(t *testing.T) {
	tests := []struct {
		protocol string
		want     bool
	}{
		{protocol: "HTTP", want: false},
		{protocol: "http", want: false},
		{protocol: "HTTPS", want: false},
		{protocol: " https ", want: false},
		{protocol: "TCP/UDP", want: true},
		{protocol: "", want: true},
	}
	for _, tt := range tests {
		if got := connectivityChecksUDP(tt.protocol); got != tt.want {
			t.Errorf("connectivityChecksUDP(%q) = %t, want %t", tt.protocol, got, tt.want)
		}
	}
}
