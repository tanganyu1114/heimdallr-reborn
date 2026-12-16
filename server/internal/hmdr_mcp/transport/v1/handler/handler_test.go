package handler

import (
	"context"
	"reflect"
	"strings"
	"testing"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	gomock "go.uber.org/mock/gomock"
)

// handlerTestEndpoints groups the endpoint mocks a handler test drives.
type handlerTestEndpoints struct {
	factory    *epv1.MockEndpointsFactory
	agentInfos *epv1.MockAgentInfoEndpoints
	groups     *epv1.MockGroupEndpoints
	hosts      *epv1.MockHostEndpoints
	configs    *epv1.MockWebServerConfigEndpoints
	statistics *epv1.MockWebServerStatisticsEndpoints
	binCMDs    *epv1.MockWebServerBinCMDExecuteEndpoints
}

// newHandlerTestEndpoints wires the endpoint mocks an assembler is built from.
func newHandlerTestEndpoints(t *testing.T) handlerTestEndpoints {
	t.Helper()
	ctrl := gomock.NewController(t)
	endpoints := handlerTestEndpoints{
		factory:    epv1.NewMockEndpointsFactory(ctrl),
		agentInfos: epv1.NewMockAgentInfoEndpoints(ctrl),
		groups:     epv1.NewMockGroupEndpoints(ctrl),
		hosts:      epv1.NewMockHostEndpoints(ctrl),
		configs:    epv1.NewMockWebServerConfigEndpoints(ctrl),
		statistics: epv1.NewMockWebServerStatisticsEndpoints(ctrl),
		binCMDs:    epv1.NewMockWebServerBinCMDExecuteEndpoints(ctrl),
	}

	endpoints.factory.EXPECT().AgentInfos().Return(endpoints.agentInfos).AnyTimes()
	endpoints.factory.EXPECT().Groups().Return(endpoints.groups).AnyTimes()
	endpoints.factory.EXPECT().Hosts().Return(endpoints.hosts).AnyTimes()
	endpoints.factory.EXPECT().WebServerConfigs().Return(endpoints.configs).AnyTimes()
	endpoints.factory.EXPECT().WebServerStatistics().Return(endpoints.statistics).AnyTimes()
	endpoints.factory.EXPECT().WebServerBinCMDs().Return(endpoints.binCMDs).AnyTimes()

	return endpoints
}

// TestAgentInfoGetHandler verifies the inventory tool forwards the domain
// answer in its wire shape.
func TestAgentInfoGetHandler(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	endpoints.agentInfos.EXPECT().Get().Return(
		func(_ context.Context, _ mcpapiv1.AgentInfoGetReq) (mcpapiv1.AgentInventory, error) {
			return mcpapiv1.AgentInventory{Groups: []mcpapiv1.GroupInfoView{{
				Name:  "group-a",
				Hosts: []mcpapiv1.HostInfoView{{Name: "host-a"}},
			}}}, nil
		})

	handler := AgentInfoGet(endpoints.factory)

	result, out, err := handler(context.Background(), &mcp.CallToolRequest{}, wirev1.AgentInfoGetRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatalf("a successful tool must leave the result content to the SDK, got %+v", result)
	}
	if len(out.Groups) != 1 || out.Groups[0].Name != "group-a" {
		t.Fatalf("unexpected inventory: %+v", out.Groups)
	}
}

// TestAgentInfoGetHandlerNormalizesNullCollections verifies a nil collection
// of the domain answer never reaches the SDK as JSON null.
func TestAgentInfoGetHandlerNormalizesNullCollections(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	endpoints.agentInfos.EXPECT().Get().Return(
		func(_ context.Context, _ mcpapiv1.AgentInfoGetReq) (mcpapiv1.AgentInventory, error) {
			return mcpapiv1.AgentInventory{}, nil
		})

	handler := AgentInfoGet(endpoints.factory)

	_, out, err := handler(context.Background(), &mcp.CallToolRequest{}, wirev1.AgentInfoGetRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Groups == nil {
		t.Fatal("a nil collection must be normalized to an empty one")
	}
}

// TestGroupGetHandlerDecodesAndEncodes verifies the identifier of the caller
// reaches the endpoint and the group it answered reaches the caller.
func TestGroupGetHandlerDecodesAndEncodes(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	endpoints.groups.EXPECT().Get().Return(
		func(_ context.Context, req mcpapiv1.GroupGetReq) (mcpapiv1.GroupGetResp, error) {
			if req.ID != 42 {
				t.Errorf("the endpoint received the identifier %v", req.ID)
			}
			return mcpapiv1.GroupGetResp{Group: mcpapiv1.GroupView{Name: "group-a"}}, nil
		})

	handler := GroupGet(endpoints.factory)

	_, out, err := handler(context.Background(), &mcp.CallToolRequest{}, wirev1.GroupGetRequest{ID: 42})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Group == nil || out.Group.Name != "group-a" {
		t.Fatalf("unexpected group: %+v", out.Group)
	}
}

// TestHostGetHandlerEncodesTheHostView verifies the host answer keeps every
// documented field of the view.
func TestHostGetHandlerEncodesTheHostView(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	endpoints.hosts.EXPECT().Get().Return(
		func(_ context.Context, _ mcpapiv1.HostGetReq) (mcpapiv1.HostGetResp, error) {
			return mcpapiv1.HostGetResp{Host: mcpapiv1.HostView{
				ID:       7,
				GroupID:  3,
				Name:     "host-a",
				Status:   true,
				IPAddr:   "10.0.0.1",
				Port:     "80",
				Sequence: 2,
			}}, nil
		})

	handler := HostGet(endpoints.factory)

	_, out, err := handler(context.Background(), &mcp.CallToolRequest{}, wirev1.HostGetRequest{ID: 7})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := wirev1.HostView{
		ID:       7,
		GroupID:  3,
		Name:     "host-a",
		Status:   true,
		IPAddr:   "10.0.0.1",
		Port:     "80",
		Sequence: 2,
	}
	if out.Host != want {
		t.Fatalf("got %+v, want %+v", out.Host, want)
	}
}

// TestRemoveWriteHandlerDecodesAndEncodes verifies the write request is
// decoded field by field and the answer carries the next step.
func TestRemoveWriteHandlerDecodesAndEncodes(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	const message = "the configuration change was applied, read the configuration again to confirm it"

	endpoints.configs.EXPECT().Remove().Return(
		func(_ context.Context, req mcpapiv1.RemoveReq) (mcpapiv1.WriteResp, error) {
			if req.Options.GroupID != 1 || req.Options.HostID != 2 ||
				req.Options.ServerName != "web-01" {
				t.Errorf("the endpoint received the target %+v", req.Options.WebServerOptions)
			}
			if req.Options.Config != "nginx.conf" ||
				!reflect.DeepEqual(req.Options.ContextPosPath, []int{1, 0, 2}) {
				t.Errorf("the endpoint received the position %+v", req.Options.ConfigContextPos)
			}
			if !reflect.DeepEqual(req.Options.OriginalFingerprints, utilsV3.ConfigFingerprints{"nginx.conf": "fp-1"}) {
				t.Errorf("the endpoint received the fingerprints %+v", req.Options.OriginalFingerprints)
			}
			if !req.Confirm {
				t.Error("the endpoint received an unconfirmed write")
			}
			return mcpapiv1.WriteResp{ServerName: "web-01", Operation: "remove", Succeeded: true}, nil
		})

	handler := WebServerConfigRemove(endpoints.factory)

	_, out, err := handler(context.Background(), &mcp.CallToolRequest{}, wirev1.RemoveRequest{
		WebServerTarget:      wirev1.WebServerTarget{GroupID: 1, HostID: 2, ServerName: "web-01"},
		Position:             wirev1.ContextPos{Config: "nginx.conf", ContextPosPath: []int{1, 0, 2}},
		OriginalFingerprints: map[string]string{"nginx.conf": "fp-1"},
		Confirm:              true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := wirev1.WriteResponse{
		ServerName: "web-01",
		Operation:  "remove",
		Succeeded:  true,
		Message:    message,
	}
	if out != want {
		t.Fatalf("got %+v, want %+v", out, want)
	}
}

// TestBinCMDExecHandlerPropagatesCodedErrors verifies the command tool decodes
// its arguments and keeps the error code of the service readable.
func TestBinCMDExecHandlerPropagatesCodedErrors(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	coded := code.WithCode(code.ErrAuthTokenMissing, "the caller sent no token")

	endpoints.binCMDs.EXPECT().Execute().Return(
		func(_ context.Context, req mcpapiv1.BinCMDExecReq) (mcpapiv1.BinCMDExecResp, error) {
			if req.Options.ServerName != "web-01" ||
				!reflect.DeepEqual(req.Options.Args, []string{"nginx", "-t"}) {
				t.Errorf("the endpoint received the command %+v", req.Options)
			}
			if !req.Confirm {
				t.Error("the endpoint received an unconfirmed command")
			}
			return mcpapiv1.BinCMDExecResp{}, coded
		})

	handler := WebServerBinCMDExec(endpoints.factory)

	result, out, err := handler(context.Background(), &mcp.CallToolRequest{}, wirev1.BinCMDExecRequest{
		WebServerTarget: wirev1.WebServerTarget{ServerName: "web-01"},
		Args:            []string{"nginx", "-t"},
		Confirm:         true,
	})
	if !code.IsCode(err, code.ErrAuthTokenMissing) {
		t.Fatalf("expected the coded error to survive the pipeline, got %v", err)
	}
	if result != nil {
		t.Fatalf("a failed tool must answer no result content, got %+v", result)
	}
	if out != (wirev1.BinCMDExecResponse{}) {
		t.Fatalf("a failed tool must answer a zero response, got %+v", out)
	}
}

// TestAgentsResourceHandler verifies the inventory resource renders the same
// fields as the tool, as one JSON content.
func TestAgentsResourceHandler(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	endpoints.agentInfos.EXPECT().Get().Return(
		func(_ context.Context, _ mcpapiv1.AgentInfoGetReq) (mcpapiv1.AgentInventory, error) {
			return mcpapiv1.AgentInventory{}, nil
		})

	resource := AgentsResource(endpoints.factory)

	result, err := resource(context.Background(), &mcp.ReadResourceRequest{
		Params: &mcp.ReadResourceParams{URI: wirev1.AgentsResourceURI},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Contents) != 1 {
		t.Fatalf("got %d contents, want 1", len(result.Contents))
	}
	content := result.Contents[0]
	if content.URI != wirev1.AgentsResourceURI {
		t.Fatalf("unexpected URI %q", content.URI)
	}
	if content.MIMEType != "application/json" {
		t.Fatalf("unexpected media type %q", content.MIMEType)
	}
	if content.Text != `{"groups":[]}` {
		t.Fatalf("unexpected payload %q", content.Text)
	}
}

// TestResourceHandlerRejectsRequestWithoutURI verifies a malformed resource
// request is refused before any endpoint runs.
func TestResourceHandlerRejectsRequestWithoutURI(t *testing.T) {
	endpoints := newHandlerTestEndpoints(t)
	// The handler is built from the endpoint before the request is decoded; the
	// endpoint itself must never run without a URI.
	endpoints.agentInfos.EXPECT().Get().Return(
		func(_ context.Context, _ mcpapiv1.AgentInfoGetReq) (mcpapiv1.AgentInventory, error) {
			t.Error("the endpoint must not run without a resource URI")
			return mcpapiv1.AgentInventory{}, nil
		})

	resource := AgentsResource(endpoints.factory)

	result, err := resource(context.Background(), &mcp.ReadResourceRequest{})
	if err == nil {
		t.Fatal("expected the missing URI to be refused")
	}
	if result != nil {
		t.Fatalf("a failed resource read must answer no result, got %+v", result)
	}
}

// TestDiagnoseProxyConnectivityPrompt verifies the prompt publishes the
// guidance that names the tools of the diagnosis.
func TestDiagnoseProxyConnectivityPrompt(t *testing.T) {
	prompt := DiagnoseProxyConnectivity()

	result, err := prompt(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Description == "" {
		t.Fatal("the prompt must carry a description")
	}
	if len(result.Messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(result.Messages))
	}
	if result.Messages[0].Role != mcp.Role("user") {
		t.Fatalf("unexpected role %q", result.Messages[0].Role)
	}
	content, ok := result.Messages[0].Content.(*mcp.TextContent)
	if !ok {
		t.Fatalf("unexpected content type %T", result.Messages[0].Content)
	}
	if !strings.Contains(content.Text, mcpapiv1.ToolWebServerStatisticsConnectivityCheck) {
		t.Fatal("the guidance must name the connectivity check tool")
	}
}
