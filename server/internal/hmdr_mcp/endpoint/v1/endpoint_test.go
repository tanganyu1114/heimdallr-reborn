package v1

import (
	"context"
	"errors"
	"reflect"
	"testing"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"

	gomock "go.uber.org/mock/gomock"
)

// TestEndpointsForwardToTheService verifies every domain endpoint hands its
// request to the matching service method and returns the answer unchanged.
func TestEndpointsForwardToTheService(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := svcv1.NewMockFactory(ctrl)

	agentInfos := svcv1.NewMockAgentInfoService(ctrl)
	groups := svcv1.NewMockGroupService(ctrl)
	hosts := svcv1.NewMockHostService(ctrl)
	configs := svcv1.NewMockWebServerConfigService(ctrl)
	statistics := svcv1.NewMockWebServerStatisticsService(ctrl)
	binCMDs := svcv1.NewMockWebServerBinCMDService(ctrl)

	service.EXPECT().AgentInfos().Return(agentInfos).AnyTimes()
	service.EXPECT().Groups().Return(groups).AnyTimes()
	service.EXPECT().Hosts().Return(hosts).AnyTimes()
	service.EXPECT().WebServerConfigs().Return(configs).AnyTimes()
	service.EXPECT().WebServerStatistics().Return(statistics).AnyTimes()
	service.EXPECT().WebServerBinCMDs().Return(binCMDs).AnyTimes()

	endpoints := NewEndpoints(service)
	ctx := context.Background()

	t.Run("agent info get", func(t *testing.T) {
		want := mcpapiv1.AgentInventory{
			Groups: []mcpapiv1.GroupInfoView{{
				Name:  "group-a",
				Hosts: []mcpapiv1.HostInfoView{{Name: "host-a"}},
			}},
		}
		agentInfos.EXPECT().Get(gomock.Any(), mcpapiv1.AgentInfoGetReq{}).Return(want, nil)

		got, err := endpoints.AgentInfos().Get()(ctx, mcpapiv1.AgentInfoGetReq{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("group list", func(t *testing.T) {
		request := mcpapiv1.GroupListReq{Page: 2, PageSize: 50}
		want := mcpapiv1.GroupListResp{
			TotalCount: 1,
			Items:      []mcpapiv1.GroupView{{Name: "group-a"}},
		}
		groups.EXPECT().List(gomock.Any(), request).Return(want, nil)

		got, err := endpoints.Groups().List()(ctx, request)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("host get", func(t *testing.T) {
		want := mcpapiv1.HostGetResp{Host: mcpapiv1.HostView{ID: 3, Name: "host-a"}}
		hosts.EXPECT().Get(gomock.Any(), mcpapiv1.HostGetReq{ID: 3}).Return(want, nil)

		got, err := endpoints.Hosts().Get()(ctx, mcpapiv1.HostGetReq{ID: 3})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("config remove", func(t *testing.T) {
		request := mcpapiv1.RemoveReq{
			Options: apiv1.WebServerConfigTargetContextOptions{
				WebServerOptions:     apiv1.WebServerOptions{ServerName: "web-01"},
				ConfigContextPos:     apiv1.ConfigContextPos{Config: "nginx.conf", ContextPosPath: []int{0, 1}},
				OriginalFingerprints: nil,
			},
			Confirm: true,
		}
		want := mcpapiv1.WriteResp{ServerName: "web-01", Operation: "remove", Succeeded: true}
		configs.EXPECT().Remove(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, got mcpapiv1.RemoveReq) (mcpapiv1.WriteResp, error) {
				if !reflect.DeepEqual(got, request) {
					t.Errorf("the service received %+v, want %+v", got, request)
				}
				return want, nil
			})

		got, err := endpoints.WebServerConfigs().Remove()(ctx, request)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("statistics connectivity check", func(t *testing.T) {
		request := mcpapiv1.ConnectivityCheckReq{
			Options: apiv1.ConnectivityCheckOfProxiedServersRequestOptions{
				WebServerOptions: apiv1.WebServerOptions{ServerName: "web-01"},
				ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
			},
		}
		want := mcpapiv1.ConnectivityCheckResp{
			Info: mcpapiv1.ProxyServiceInfoView{ServerName: "web-01", ServerPort: 80, Location: "/api"},
		}
		statistics.EXPECT().ConnectivityCheckOfProxyService(gomock.Any(), request).Return(want, nil)

		got, err := endpoints.WebServerStatistics().ConnectivityCheckOfProxyService()(ctx, request)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("bin cmd exec", func(t *testing.T) {
		request := mcpapiv1.BinCMDExecReq{
			Options: apiv1.WebServerBinCMDExecRequest{
				WebServerOptions: apiv1.WebServerOptions{ServerName: "web-01"},
				Args:             []string{"nginx", "-t"},
			},
			Confirm: true,
		}
		want := mcpapiv1.BinCMDExecResp{Successful: true, Stdout: "ok"}
		binCMDs.EXPECT().Exec(gomock.Any(), request).Return(want, nil)

		got, err := endpoints.WebServerBinCMDs().Execute()(ctx, request)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

// TestEndpointsPropagateServiceErrors verifies an endpoint adds no wrapping of
// its own to the failure of the service.
func TestEndpointsPropagateServiceErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := svcv1.NewMockFactory(ctrl)
	groups := svcv1.NewMockGroupService(ctrl)
	service.EXPECT().Groups().Return(groups).AnyTimes()

	boom := errors.New("the service refused the call")
	groups.EXPECT().Get(gomock.Any(), gomock.Any()).Return(mcpapiv1.GroupGetResp{}, boom)

	_, err := NewEndpoints(service).Groups().Get()(context.Background(), mcpapiv1.GroupGetReq{ID: 1})
	if !errors.Is(err, boom) {
		t.Fatalf("expected the service error unchanged, got %v", err)
	}
}

// TestEndpointsFactoryAccessorsAreWired verifies every domain accessor of the
// factory returns its endpoints.
func TestEndpointsFactoryAccessorsAreWired(t *testing.T) {
	endpoints := NewEndpoints(nil)

	if endpoints.AgentInfos() == nil ||
		endpoints.Groups() == nil ||
		endpoints.Hosts() == nil ||
		endpoints.WebServerConfigs() == nil ||
		endpoints.WebServerStatistics() == nil ||
		endpoints.WebServerBinCMDs() == nil {
		t.Fatal("every domain accessor must return its endpoints")
	}
}
