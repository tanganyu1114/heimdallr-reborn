package v1

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/global"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
	gomock "go.uber.org/mock/gomock"
)

// stubNginxConfig satisfies configuration.NginxConfig for the tests; the
// service layer only reads the JSON rendering.
type stubNginxConfig struct {
	configuration.NginxConfig
	payload []byte
}

// Json returns the payload the test declared.
func (s stubNginxConfig) Json() []byte {
	return s.payload
}

// authedContext returns a context carrying a caller credential.
func authedContext() context.Context {
	return token.WithContext(context.Background(), "test-token")
}

// newTestFactory builds the service layer over a mock store.
func newTestFactory(t *testing.T, opts ...Option) (Factory, *storev1.MockFactory, *gomock.Controller) {
	t.Helper()
	ctrl := gomock.NewController(t)
	store := storev1.NewMockFactory(ctrl)
	return NewServiceFactory(store, opts...), store, ctrl
}

// errorChainText joins the messages of an error chain, so a test can assert the
// cause a coded error carries.
func errorChainText(err error) string {
	parts := make([]string, 0, 3)
	for current := err; current != nil; current = errors.Unwrap(current) {
		parts = append(parts, current.Error())
	}
	return strings.Join(parts, " | ")
}

// TestEveryEntryPointRequiresCredential verifies every entry point refuses a
// call that carries no caller credential with the documented error code.
func TestEveryEntryPointRequiresCredential(t *testing.T) {
	factory, _, _ := newTestFactory(t)
	ctx := context.Background()

	calls := map[string]func() error{}

	calls["agent info get"] = func() error {
		_, err := factory.AgentInfos().Get(ctx, mcpapiv1.AgentInfoGetReq{})
		return err
	}
	calls["group get"] = func() error {
		_, err := factory.Groups().Get(ctx, mcpapiv1.GroupGetReq{ID: 1})
		return err
	}
	calls["group list"] = func() error {
		_, err := factory.Groups().List(ctx, mcpapiv1.GroupListReq{})
		return err
	}
	calls["host get"] = func() error {
		_, err := factory.Hosts().Get(ctx, mcpapiv1.HostGetReq{ID: 1})
		return err
	}
	calls["host list"] = func() error {
		_, err := factory.Hosts().List(ctx, mcpapiv1.HostListReq{})
		return err
	}
	calls["config get options"] = func() error {
		_, err := factory.WebServerConfigs().GetOptions(ctx, mcpapiv1.GetOptionsReq{})
		return err
	}
	calls["config get text lines"] = func() error {
		_, err := factory.WebServerConfigs().GetConfigTextLines(ctx, mcpapiv1.GetConfigTextLinesReq{})
		return err
	}
	calls["config get context text lines"] = func() error {
		_, err := factory.WebServerConfigs().GetContextTextLines(ctx, mcpapiv1.GetContextTextLinesReq{})
		return err
	}
	calls["config get"] = func() error {
		_, err := factory.WebServerConfigs().GetConfig(ctx, mcpapiv1.GetConfigReq{})
		return err
	}
	calls["config get included"] = func() error {
		_, err := factory.WebServerConfigs().GetIncludedConfigs(ctx, mcpapiv1.GetIncludedConfigsReq{})
		return err
	}
	calls["config search context positions"] = func() error {
		_, err := factory.WebServerConfigs().SearchContextPositions(ctx, mcpapiv1.SearchContextPositionsReq{})
		return err
	}
	calls["statistics get proxy service info"] = func() error {
		_, err := factory.WebServerStatistics().GetProxyServiceInfo(ctx, mcpapiv1.GetProxyServiceInfoReq{})
		return err
	}
	calls["statistics connectivity check"] = func() error {
		_, err := factory.WebServerStatistics().ConnectivityCheckOfProxyService(ctx, mcpapiv1.ConnectivityCheckReq{})
		return err
	}
	calls["statistics export"] = func() error {
		_, err := factory.WebServerStatistics().ExportProxyServiceInfoToExcel(ctx, mcpapiv1.ExportProxyServiceInfoReq{})
		return err
	}
	calls["config insert with clone"] = func() error {
		_, err := factory.WebServerConfigs().InsertWithClone(ctx, mcpapiv1.InsertWithCloneReq{})
		return err
	}
	calls["config insert with new"] = func() error {
		_, err := factory.WebServerConfigs().InsertWithNew(ctx, mcpapiv1.InsertWithNewReq{})
		return err
	}
	calls["config remove"] = func() error {
		_, err := factory.WebServerConfigs().Remove(ctx, mcpapiv1.RemoveReq{})
		return err
	}
	calls["config update"] = func() error {
		_, err := factory.WebServerConfigs().UpdateConfig(ctx, mcpapiv1.UpdateConfigReq{})
		return err
	}
	calls["config modify context value"] = func() error {
		_, err := factory.WebServerConfigs().ModifyContextValue(ctx, mcpapiv1.ModifyContextValueReq{})
		return err
	}
	calls["config modify with clone"] = func() error {
		_, err := factory.WebServerConfigs().ModifyWithClone(ctx, mcpapiv1.ModifyWithCloneReq{})
		return err
	}
	calls["config change enabled state"] = func() error {
		_, err := factory.WebServerConfigs().ChangeContextEnabledState(ctx, mcpapiv1.ChangeContextEnabledStateReq{})
		return err
	}
	calls["config modify with new"] = func() error {
		_, err := factory.WebServerConfigs().ModifyWithNew(ctx, mcpapiv1.ModifyWithNewReq{})
		return err
	}
	calls["config move"] = func() error {
		_, err := factory.WebServerConfigs().Move(ctx, mcpapiv1.MoveReq{})
		return err
	}
	calls["bin cmd exec"] = func() error {
		_, err := factory.WebServerBinCMDs().Exec(ctx, mcpapiv1.BinCMDExecReq{})
		return err
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); !code.IsCode(err, code.ErrAuthTokenMissing) {
				t.Fatalf("expected the missing credential to be reported as %d, got %v",
					code.ErrAuthTokenMissing, err)
			}
		})
	}
}

// TestWriteToolsRequireConfirmation verifies the confirmation gate refuses
// every write that was not confirmed.
func TestWriteToolsRequireConfirmation(t *testing.T) {
	factory, _, _ := newTestFactory(t)
	ctx := authedContext()

	calls := map[string]func() error{
		"insert with clone": func() error {
			_, err := factory.WebServerConfigs().InsertWithClone(ctx, mcpapiv1.InsertWithCloneReq{})
			return err
		},
		"insert with new": func() error {
			_, err := factory.WebServerConfigs().InsertWithNew(ctx, mcpapiv1.InsertWithNewReq{})
			return err
		},
		"remove": func() error {
			_, err := factory.WebServerConfigs().Remove(ctx, mcpapiv1.RemoveReq{})
			return err
		},
		"update config": func() error {
			_, err := factory.WebServerConfigs().UpdateConfig(ctx, mcpapiv1.UpdateConfigReq{})
			return err
		},
		"modify context value": func() error {
			_, err := factory.WebServerConfigs().ModifyContextValue(ctx, mcpapiv1.ModifyContextValueReq{})
			return err
		},
		"modify with clone": func() error {
			_, err := factory.WebServerConfigs().ModifyWithClone(ctx, mcpapiv1.ModifyWithCloneReq{})
			return err
		},
		"change enabled state": func() error {
			_, err := factory.WebServerConfigs().ChangeContextEnabledState(ctx, mcpapiv1.ChangeContextEnabledStateReq{})
			return err
		},
		"modify with new": func() error {
			_, err := factory.WebServerConfigs().ModifyWithNew(ctx, mcpapiv1.ModifyWithNewReq{})
			return err
		},
		"move": func() error {
			_, err := factory.WebServerConfigs().Move(ctx, mcpapiv1.MoveReq{})
			return err
		},
		"bin cmd exec": func() error {
			_, err := factory.WebServerBinCMDs().Exec(ctx, mcpapiv1.BinCMDExecReq{})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); !code.IsCode(err, code.ErrConfirmRequired) {
				t.Fatalf("expected the unconfirmed write to be reported as %d, got %v",
					code.ErrConfirmRequired, err)
			}
		})
	}
}

// TestWriteToolsSkipConfirmationWhenDisabled verifies the gate can be turned
// off at construction time.
func TestWriteToolsSkipConfirmationWhenDisabled(t *testing.T) {
	factory, store, ctrl := newTestFactory(t, WithRequireConfirm(false))

	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()
	configs.EXPECT().Remove(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *apiv1.WebServerConfigTargetContextOptions) error {
			if opts.Config != "nginx.conf" {
				t.Errorf("the store received the configuration %q", opts.Config)
			}
			return nil
		})

	resp, err := factory.WebServerConfigs().Remove(authedContext(), mcpapiv1.RemoveReq{
		Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := mcpapiv1.WriteResp{ServerName: "web-01", Operation: "remove", Succeeded: true}
	if resp != want {
		t.Fatalf("got %+v, want %+v", resp, want)
	}
}

// TestWriteToolsRejectEmptyServerName verifies the target of a write is
// validated after the confirmation gate.
func TestWriteToolsRejectEmptyServerName(t *testing.T) {
	factory, _, _ := newTestFactory(t)
	ctx := authedContext()

	_, err := factory.WebServerConfigs().Remove(ctx, mcpapiv1.RemoveReq{
		Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "  "},
			ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
		},
		Confirm: true,
	})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}

	_, err = factory.WebServerBinCMDs().Exec(ctx, mcpapiv1.BinCMDExecReq{
		Options: apiv1.WebServerBinCMDExecRequest{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1},
			Args:             []string{"nginx", "-t"},
		},
		Confirm: true,
	})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}
}

// TestTargetedToolsRejectMissingTargetCoordinates verifies every targeted tool
// refuses a call whose group, host or web server coordinate is missing, before
// it reaches the store.
func TestTargetedToolsRejectMissingTargetCoordinates(t *testing.T) {
	factory, _, _ := newTestFactory(t)
	ctx := authedContext()

	entries := map[string]func(apiv1.WebServerOptions) error{
		"config get text lines": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().GetConfigTextLines(ctx,
				mcpapiv1.GetConfigTextLinesReq{Options: target})
			return err
		},
		"config get context text lines": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().GetContextTextLines(ctx,
				mcpapiv1.GetContextTextLinesReq{Options: apiv1.WebServerConfigTargetContextOptions{
					WebServerOptions: target,
				}})
			return err
		},
		"config get": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().GetConfig(ctx,
				mcpapiv1.GetConfigReq{Options: target})
			return err
		},
		"config get included": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().GetIncludedConfigs(ctx,
				mcpapiv1.GetIncludedConfigsReq{Options: apiv1.WebServerConfigTargetContextOptions{
					WebServerOptions: target,
				}})
			return err
		},
		"config search context positions": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().SearchContextPositions(ctx,
				mcpapiv1.SearchContextPositionsReq{Options: apiv1.WebServerConfigContextPosSearchOptions{
					WebServerOptions: target,
				}})
			return err
		},
		"statistics get proxy service info": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerStatistics().GetProxyServiceInfo(ctx,
				mcpapiv1.GetProxyServiceInfoReq{Options: target})
			return err
		},
		"statistics connectivity check": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerStatistics().ConnectivityCheckOfProxyService(ctx,
				mcpapiv1.ConnectivityCheckReq{Options: apiv1.ConnectivityCheckOfProxiedServersRequestOptions{
					WebServerOptions: target,
				}})
			return err
		},
		"statistics export": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerStatistics().ExportProxyServiceInfoToExcel(ctx,
				mcpapiv1.ExportProxyServiceInfoReq{Options: target})
			return err
		},
		"config insert with clone": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().InsertWithClone(ctx,
				mcpapiv1.InsertWithCloneReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config insert with new": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().InsertWithNew(ctx,
				mcpapiv1.InsertWithNewReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config remove": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().Remove(ctx,
				mcpapiv1.RemoveReq{
					Options: apiv1.WebServerConfigTargetContextOptions{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config update": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().UpdateConfig(ctx,
				mcpapiv1.UpdateConfigReq{
					Options: apiv1.WebServerConfigUpdateOptions{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config modify context value": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().ModifyContextValue(ctx,
				mcpapiv1.ModifyContextValueReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config modify with clone": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().ModifyWithClone(ctx,
				mcpapiv1.ModifyWithCloneReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config change enabled state": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().ChangeContextEnabledState(ctx,
				mcpapiv1.ChangeContextEnabledStateReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.ConfigContextEnabledStateMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config modify with new": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().ModifyWithNew(ctx,
				mcpapiv1.ModifyWithNewReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"config move": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerConfigs().Move(ctx,
				mcpapiv1.MoveReq{
					Options: apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]{
						WebServerOptions: target,
					},
					Confirm: true,
				})
			return err
		},
		"bin cmd exec": func(target apiv1.WebServerOptions) error {
			_, err := factory.WebServerBinCMDs().Exec(ctx, mcpapiv1.BinCMDExecReq{
				Options: apiv1.WebServerBinCMDExecRequest{
					WebServerOptions: target,
					Args:             []string{"nginx", "-t"},
				},
				Confirm: true,
			})
			return err
		},
	}

	cases := []struct {
		name    string
		target  apiv1.WebServerOptions
		wantMsg string
	}{
		{
			"missing group id",
			apiv1.WebServerOptions{HostID: 1, ServerName: "web-01"},
			"group id must be greater than 0",
		},
		{
			"missing host id",
			apiv1.WebServerOptions{GroupID: 1, ServerName: "web-01"},
			"host id must be greater than 0",
		},
		{
			"missing server name",
			apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "  "},
			"web server name must not be empty",
		},
	}

	for entryName, call := range entries {
		for _, tc := range cases {
			t.Run(entryName+"/"+tc.name, func(t *testing.T) {
				err := call(tc.target)
				if !code.IsCode(err, code.ErrInvalidArgument) {
					t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
				}
				if details := errorChainText(err); !strings.Contains(details, tc.wantMsg) {
					t.Fatalf("expected the error chain to contain %q, got %q", tc.wantMsg, details)
				}
			})
		}
	}
}

// TestGroupGetRejectsNonPositiveID verifies the identifier gate of the group
// read tool.
func TestGroupGetRejectsNonPositiveID(t *testing.T) {
	factory, _, _ := newTestFactory(t)

	for _, id := range []float64{0, -3} {
		_, err := factory.Groups().Get(authedContext(), mcpapiv1.GroupGetReq{ID: id})
		if !code.IsCode(err, code.ErrInvalidArgument) {
			t.Fatalf("id %v: expected %d, got %v", id, code.ErrInvalidArgument, err)
		}
	}
}

// TestGroupGetPassesTheIdentifier verifies the identifier the caller sent
// reaches the store.
func TestGroupGetPassesTheIdentifier(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	groups := storev1.NewMockGroupStore(ctrl)
	store.EXPECT().Groups().Return(groups).AnyTimes()
	groups.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *apiv1.IDOptions) (*apiv1.Group, error) {
			if opts.ID != 12 {
				t.Errorf("the store received the identifier %v", opts.ID)
			}
			return &apiv1.Group{Name: "group-a"}, nil
		})

	resp, err := factory.Groups().Get(authedContext(), mcpapiv1.GroupGetReq{ID: 12})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Group.Name != "group-a" {
		t.Fatalf("unexpected group: %+v", resp.Group)
	}
}

// TestGroupListNormalizesPagination verifies the pagination clamp of the list
// tools.
func TestGroupListNormalizesPagination(t *testing.T) {
	cases := []struct {
		name         string
		page         int
		pageSize     int
		wantPage     int
		wantPageSize int
		wantErr      bool
	}{
		{"defaults", 0, 0, mcpapiv1.DefaultPage, mcpapiv1.DefaultPageSize, false},
		{"explicit", 3, 50, 3, 50, false},
		{"oversized", 1, mcpapiv1.MaxPageSize + 1, 0, 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			factory, store, ctrl := newTestFactory(t)
			groups := storev1.NewMockGroupStore(ctrl)
			store.EXPECT().Groups().Return(groups).AnyTimes()
			if !tc.wantErr {
				groups.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, opts *apiv1.ListOptions) (*apiv1.GroupList, error) {
						if opts.Page != tc.wantPage || opts.PageSize != tc.wantPageSize {
							t.Errorf("the store received page %d size %d, want %d/%d",
								opts.Page, opts.PageSize, tc.wantPage, tc.wantPageSize)
						}
						return &apiv1.GroupList{
							ListMeta: apiv1.ListMeta{TotalCount: 1},
							Items:    []*apiv1.Group{{Name: "group-a"}},
						}, nil
					})
			}

			resp, err := factory.Groups().List(authedContext(),
				mcpapiv1.GroupListReq{Page: tc.page, PageSize: tc.pageSize})
			if tc.wantErr {
				if !code.IsCode(err, code.ErrInvalidArgument) {
					t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.TotalCount != 1 || len(resp.Items) != 1 {
				t.Fatalf("unexpected page: %+v", resp)
			}
		})
	}
}

// TestListToolsAnswerNilForNilStoreResults verifies an empty backend page is
// reported as a zero answer instead of a panic.
func TestListToolsAnswerNilForNilStoreResults(t *testing.T) {
	t.Run("groups", func(t *testing.T) {
		factory, store, ctrl := newTestFactory(t)
		groups := storev1.NewMockGroupStore(ctrl)
		store.EXPECT().Groups().Return(groups).AnyTimes()
		groups.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, nil)

		resp, err := factory.Groups().List(authedContext(), mcpapiv1.GroupListReq{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.TotalCount != 0 || resp.Items != nil {
			t.Fatalf("unexpected answer: %+v", resp)
		}
	})

	t.Run("hosts", func(t *testing.T) {
		factory, store, ctrl := newTestFactory(t)
		hosts := storev1.NewMockHostStore(ctrl)
		store.EXPECT().Hosts().Return(hosts).AnyTimes()
		hosts.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, nil)

		resp, err := factory.Hosts().List(authedContext(), mcpapiv1.HostListReq{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.TotalCount != 0 || resp.Items != nil {
			t.Fatalf("unexpected answer: %+v", resp)
		}
	})
}

// TestHostGetStripsTheAgentToken verifies the tool answer never carries the
// secret of the inventory record.
func TestHostGetStripsTheAgentToken(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	hosts := storev1.NewMockHostStore(ctrl)
	store.EXPECT().Hosts().Return(hosts).AnyTimes()

	now := time.Now()
	hosts.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *apiv1.IDOptions) (*apiv1.Host, error) {
			if opts.ID != 7 {
				t.Errorf("the store received the identifier %v", opts.ID)
			}
			return &apiv1.Host{
				GVA_MODEL:   global.GVA_MODEL{ID: 7, CreatedAt: now, UpdatedAt: now},
				GroupId:     3,
				Name:        "host-a",
				Description: "the first host",
				Status:      true,
				Ipaddr:      "10.0.0.1",
				Port:        "80",
				Token:       "agent-secret",
				Sequence:    2,
			}, nil
		})

	resp, err := factory.Hosts().Get(authedContext(), mcpapiv1.HostGetReq{ID: 7})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := mcpapiv1.HostView{
		ID:          7,
		CreatedAt:   now,
		UpdatedAt:   now,
		GroupID:     3,
		Name:        "host-a",
		Description: "the first host",
		Status:      true,
		IPAddr:      "10.0.0.1",
		Port:        "80",
		Sequence:    2,
	}
	if resp.Host != want {
		t.Fatalf("got %+v, want %+v", resp.Host, want)
	}

	if _, ok := reflect.TypeOf(mcpapiv1.HostView{}).FieldByName("Token"); ok {
		t.Fatal("the host view must never expose the agent token")
	}
}

// TestNewHostViewOfNilHost verifies the projection tolerates a missing record.
func TestNewHostViewOfNilHost(t *testing.T) {
	if view := NewHostView(nil); view != (mcpapiv1.HostView{}) {
		t.Fatalf("expected the zero view, got %+v", view)
	}
}

// TestAgentInfoGetPassesTheInventory verifies the inventory is projected onto
// the views the tool publishes.
func TestAgentInfoGetPassesTheInventory(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	agentInfos := storev1.NewMockAgentInfoStore(ctrl)
	store.EXPECT().AgentInfos().Return(agentInfos).AnyTimes()

	groups := []apiv1.GroupInfo{{
		Name: "group-a",
		Hosts: []apiv1.HostInfo{{
			Name: "host-a",
			AgentInfo: apiv1.AgentInfo{
				OS:         "linux",
				StatusList: []apiv1.WebServerStatus{{Name: "web-01", Status: 1, Version: "1.0"}},
			},
		}},
	}}
	agentInfos.EXPECT().Get(gomock.Any()).Return(groups, nil)

	resp, err := factory.AgentInfos().Get(authedContext(), mcpapiv1.AgentInfoGetReq{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []mcpapiv1.GroupInfoView{{
		Name: "group-a",
		Hosts: []mcpapiv1.HostInfoView{{
			Name: "host-a",
			Agent: mcpapiv1.AgentInfoView{
				OS:         "linux",
				WebServers: []mcpapiv1.WebServerStatusView{{Name: "web-01", Status: 1, Version: "1.0"}},
			},
		}},
	}}
	if !reflect.DeepEqual(resp.Groups, want) {
		t.Fatalf("got %+v, want %+v", resp.Groups, want)
	}
}

// TestGetConfigRejectsEmptyAnswer verifies an empty configuration is reported
// as a backend failure.
func TestGetConfigRejectsEmptyAnswer(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()
	configs.EXPECT().GetConfig(gomock.Any(), gomock.Any()).
		Return(nil, utilsV3.ConfigFingerprints(nil), nil)

	_, err := factory.WebServerConfigs().GetConfig(authedContext(),
		mcpapiv1.GetConfigReq{Options: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}})
	if !code.IsCode(err, code.ErrBackendError) {
		t.Fatalf("expected %d, got %v", code.ErrBackendError, err)
	}
}

// TestGetConfigRendersTheParsedTree verifies the parsed tree and the
// fingerprints of the read are both forwarded.
func TestGetConfigRendersTheParsedTree(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()

	payload := []byte(`{"main":{}}`)
	fingerprints := utilsV3.ConfigFingerprints{"nginx.conf": "fp-1"}
	configs.EXPECT().GetConfig(gomock.Any(), gomock.Any()).
		Return(stubNginxConfig{payload: payload}, fingerprints, nil)

	resp, err := factory.WebServerConfigs().GetConfig(authedContext(),
		mcpapiv1.GetConfigReq{Options: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	raw, ok := resp.Config.(json.RawMessage)
	if !ok {
		t.Fatalf("got config %T, want json.RawMessage", resp.Config)
	}
	if string(raw) != string(payload) {
		t.Fatalf("got %s, want %s", raw, payload)
	}
	if !reflect.DeepEqual(resp.Fingerprints, fingerprints) {
		t.Fatalf("got %+v, want %+v", resp.Fingerprints, fingerprints)
	}
}

// TestContextReadFillsMissingFingerprints verifies a context read without
// fingerprints reads the current ones first.
func TestContextReadFillsMissingFingerprints(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()

	current := utilsV3.ConfigFingerprints{"nginx.conf": "fp-current"}
	configs.EXPECT().GetConfig(gomock.Any(), gomock.Any()).
		Return(stubNginxConfig{payload: []byte(`{}`)}, current, nil)
	configs.EXPECT().GetIncludedConfigs(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *apiv1.WebServerConfigTargetContextOptions) ([]string, error) {
			if !reflect.DeepEqual(opts.OriginalFingerprints, current) {
				t.Errorf("the store received the fingerprints %+v, want %+v",
					opts.OriginalFingerprints, current)
			}
			return []string{"conf.d/upstream.conf"}, nil
		})

	resp, err := factory.WebServerConfigs().GetIncludedConfigs(authedContext(),
		mcpapiv1.GetIncludedConfigsReq{Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
		}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(resp.Paths, []string{"conf.d/upstream.conf"}) {
		t.Fatalf("unexpected paths: %+v", resp.Paths)
	}
}

// TestContextReadKeepsProvidedFingerprints verifies a context read with
// fingerprints skips the extra configuration read.
func TestContextReadKeepsProvidedFingerprints(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()

	provided := utilsV3.ConfigFingerprints{"nginx.conf": "fp-provided"}
	configs.EXPECT().GetContextTextLines(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *apiv1.WebServerConfigTargetContextOptions) (string, error) {
			if !reflect.DeepEqual(opts.OriginalFingerprints, provided) {
				t.Errorf("the store received the fingerprints %+v, want %+v",
					opts.OriginalFingerprints, provided)
			}
			return "server {}", nil
		})

	resp, err := factory.WebServerConfigs().GetContextTextLines(authedContext(),
		mcpapiv1.GetContextTextLinesReq{Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions:     apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			ConfigContextPos:     apiv1.ConfigContextPos{Config: "nginx.conf"},
			OriginalFingerprints: provided,
		}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Lines != "server {}" {
		t.Fatalf("unexpected lines: %q", resp.Lines)
	}
}

// TestContextReadRejectsEmptyConfigurationName verifies a context read names
// the file it points at.
func TestContextReadRejectsEmptyConfigurationName(t *testing.T) {
	factory, _, _ := newTestFactory(t)

	_, err := factory.WebServerConfigs().GetIncludedConfigs(authedContext(),
		mcpapiv1.GetIncludedConfigsReq{Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
		}})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}
}

// TestEnsureFingerprintsPropagatesTheReadError verifies a failed fingerprint
// read stops the context read.
func TestEnsureFingerprintsPropagatesTheReadError(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()

	boom := errors.New("the backend is down")
	configs.EXPECT().GetConfig(gomock.Any(), gomock.Any()).Return(nil, nil, boom)

	_, err := factory.WebServerConfigs().GetIncludedConfigs(authedContext(),
		mcpapiv1.GetIncludedConfigsReq{Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
		}})
	if !errors.Is(err, boom) {
		t.Fatalf("expected the backend error, got %v", err)
	}
}

// TestSearchContextPositionsRequiresKeywords verifies the search tool names
// the text it looks for.
func TestSearchContextPositionsRequiresKeywords(t *testing.T) {
	factory, _, _ := newTestFactory(t)

	_, err := factory.WebServerConfigs().SearchContextPositions(authedContext(),
		mcpapiv1.SearchContextPositionsReq{Options: apiv1.WebServerConfigContextPosSearchOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
		}})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}
}

// TestSearchContextPositionsRequiresStartingPositions verifies the search tool
// names at least one starting position.
func TestSearchContextPositionsRequiresStartingPositions(t *testing.T) {
	factory, _, _ := newTestFactory(t)

	_, err := factory.WebServerConfigs().SearchContextPositions(authedContext(),
		mcpapiv1.SearchContextPositionsReq{Options: apiv1.WebServerConfigContextPosSearchOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			SearchKeywordsMeta: apiv1.SearchKeywordsMeta{
				Keywords: "proxy_pass",
			},
		}})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}
}

// TestConfigurationWritesReportTheAppliedOperation verifies every write
// reaches its store method and answers the operation it applied.
func TestConfigurationWritesReportTheAppliedOperation(t *testing.T) {
	serverTarget := apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}
	fingerprints := utilsV3.ConfigFingerprints{"nginx.conf": "fp-1"}

	newContextOptions := func() apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta] {
		return apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]{
			WebServerOptions: serverTarget,
			TargetConfigContextOptions: apiv1.TargetConfigContextOptions[apiv1.NewConfigContextMeta]{
				Position:      apiv1.ConfigContextPos{Config: "nginx.conf"},
				TargetContext: apiv1.NewConfigContextMeta{ContextValue: "value"},
			},
			OriginalFingerprints: fingerprints,
		}
	}
	cloneOptions := func() apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta] {
		return apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]{
			WebServerOptions: serverTarget,
			TargetConfigContextOptions: apiv1.TargetConfigContextOptions[apiv1.CloneConfigContextMeta]{
				Position: apiv1.ConfigContextPos{Config: "nginx.conf"},
				TargetContext: apiv1.CloneConfigContextMeta{
					ConfigContextPos: apiv1.ConfigContextPos{Config: "upstream.conf", ContextPosPath: []int{0, 1}},
				},
			},
			OriginalFingerprints: fingerprints,
		}
	}
	enabledStateOptions := func() apiv1.WebServerConfigContextUpdateOptions[apiv1.ConfigContextEnabledStateMeta] {
		return apiv1.WebServerConfigContextUpdateOptions[apiv1.ConfigContextEnabledStateMeta]{
			WebServerOptions: serverTarget,
			TargetConfigContextOptions: apiv1.TargetConfigContextOptions[apiv1.ConfigContextEnabledStateMeta]{
				Position:      apiv1.ConfigContextPos{Config: "nginx.conf"},
				TargetContext: apiv1.ConfigContextEnabledStateMeta{Enabled: true},
			},
			OriginalFingerprints: fingerprints,
		}
	}

	cases := []struct {
		operation string
		expect    func(*storev1.MockWebServerConfigStore)
		call      func(WebServerConfigService) (mcpapiv1.WriteResp, error)
	}{
		{
			operation: "insert-with-clone",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().InsertWithClone(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.InsertWithClone(authedContext(),
					mcpapiv1.InsertWithCloneReq{Options: cloneOptions(), Confirm: true})
			},
		},
		{
			operation: "insert-with-new",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().InsertWithNew(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.InsertWithNew(authedContext(),
					mcpapiv1.InsertWithNewReq{Options: newContextOptions(), Confirm: true})
			},
		},
		{
			operation: "remove",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().Remove(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.Remove(authedContext(), mcpapiv1.RemoveReq{
					Options: apiv1.WebServerConfigTargetContextOptions{
						WebServerOptions:     serverTarget,
						ConfigContextPos:     apiv1.ConfigContextPos{Config: "nginx.conf"},
						OriginalFingerprints: fingerprints,
					},
					Confirm: true,
				})
			},
		},
		{
			operation: "update-config",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().UpdateConfig(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.UpdateConfig(authedContext(), mcpapiv1.UpdateConfigReq{
					Options: apiv1.WebServerConfigUpdateOptions{
						WebServerOptions:     serverTarget,
						Data:                 []byte("events {}"),
						OriginalFingerprints: fingerprints,
					},
					Confirm: true,
				})
			},
		},
		{
			operation: "modify-context-value",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().ModifyContextValue(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.ModifyContextValue(authedContext(),
					mcpapiv1.ModifyContextValueReq{Options: newContextOptions(), Confirm: true})
			},
		},
		{
			operation: "modify-with-clone",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().ModifyWithClone(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.ModifyWithClone(authedContext(),
					mcpapiv1.ModifyWithCloneReq{Options: cloneOptions(), Confirm: true})
			},
		},
		{
			operation: "change-enabled-state",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().ChangeContextEnabledState(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.ChangeContextEnabledState(authedContext(),
					mcpapiv1.ChangeContextEnabledStateReq{Options: enabledStateOptions(), Confirm: true})
			},
		},
		{
			operation: "modify-with-new",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().ModifyWithNew(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.ModifyWithNew(authedContext(),
					mcpapiv1.ModifyWithNewReq{Options: newContextOptions(), Confirm: true})
			},
		},
		{
			operation: "move",
			expect: func(store *storev1.MockWebServerConfigStore) {
				store.EXPECT().Move(gomock.Any(), gomock.Any()).Return(nil)
			},
			call: func(svc WebServerConfigService) (mcpapiv1.WriteResp, error) {
				return svc.Move(authedContext(),
					mcpapiv1.MoveReq{Options: cloneOptions(), Confirm: true})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.operation, func(t *testing.T) {
			factory, store, ctrl := newTestFactory(t)
			configs := storev1.NewMockWebServerConfigStore(ctrl)
			store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()
			tc.expect(configs)

			resp, err := tc.call(factory.WebServerConfigs())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := mcpapiv1.WriteResp{ServerName: "web-01", Operation: tc.operation, Succeeded: true}
			if resp != want {
				t.Fatalf("got %+v, want %+v", resp, want)
			}
		})
	}
}

// TestConfigurationWritePropagatesStoreErrors verifies the answer of a failed
// write is empty and the backend error survives unchanged.
func TestConfigurationWritePropagatesStoreErrors(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	configs := storev1.NewMockWebServerConfigStore(ctrl)
	store.EXPECT().WebServerConfigs().Return(configs).AnyTimes()

	boom := errors.New("the backend refused the write")
	configs.EXPECT().Remove(gomock.Any(), gomock.Any()).Return(boom)

	resp, err := factory.WebServerConfigs().Remove(authedContext(), mcpapiv1.RemoveReq{
		Options: apiv1.WebServerConfigTargetContextOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
		},
		Confirm: true,
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected the backend error, got %v", err)
	}
	if resp != (mcpapiv1.WriteResp{}) {
		t.Fatalf("a failed write must answer a zero response, got %+v", resp)
	}
}

// TestUpdateConfigValidatesTheDocument verifies the whole-configuration write
// requires both the document and the fingerprints.
func TestUpdateConfigValidatesTheDocument(t *testing.T) {
	cases := []struct {
		name         string
		data         []byte
		fingerprints utilsV3.ConfigFingerprints
	}{
		{"without document", nil, utilsV3.ConfigFingerprints{"nginx.conf": "fp-1"}},
		{"without fingerprints", []byte("events {}"), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			factory, _, _ := newTestFactory(t)

			_, err := factory.WebServerConfigs().UpdateConfig(authedContext(), mcpapiv1.UpdateConfigReq{
				Options: apiv1.WebServerConfigUpdateOptions{
					WebServerOptions:     apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
					Data:                 tc.data,
					OriginalFingerprints: tc.fingerprints,
				},
				Confirm: true,
			})
			if !code.IsCode(err, code.ErrInvalidArgument) {
				t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
			}
		})
	}
}

// TestGetProxyServiceInfoPassesTheItems verifies the proxied services of the
// store are projected onto the views the tool publishes.
func TestGetProxyServiceInfoPassesTheItems(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	statistics := storev1.NewMockWebServerStatisticsStore(ctrl)
	store.EXPECT().WebServerStatistics().Return(statistics).AnyTimes()

	infos := []apiv1.ProxyServiceInfo{{
		ServerName:   "web-01",
		ServerPort:   80,
		Location:     "/api",
		ProxyAddress: []local.ProxiedAddress{{DomainName: "upstream", Port: 8080}},
		ContextPos:   apiv1.ConfigContextPos{Config: "nginx.conf", ContextPosPath: []int{1}},
	}}
	statistics.EXPECT().GetProxyServiceInfo(gomock.Any(), gomock.Any()).Return(infos, nil)

	resp, err := factory.WebServerStatistics().GetProxyServiceInfo(authedContext(),
		mcpapiv1.GetProxyServiceInfoReq{Options: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []mcpapiv1.ProxyServiceInfoView{{
		ServerName:   "web-01",
		ServerPort:   80,
		Location:     "/api",
		ProxyAddress: []mcpapiv1.ProxiedAddressView{{DomainName: "upstream", Port: 8080, Sockets: []mcpapiv1.SocketView{}}},
		ContextPos:   mcpapiv1.ContextPositionView{Config: "nginx.conf", ContextPosPath: []int{1}},
	}}
	if !reflect.DeepEqual(resp.Items, want) {
		t.Fatalf("got %+v, want %+v", resp.Items, want)
	}
}

// TestConnectivityCheckValidatesTheTarget verifies the probe names both the
// web server and the configuration it points at.
func TestConnectivityCheckValidatesTheTarget(t *testing.T) {
	factory, _, _ := newTestFactory(t)

	_, err := factory.WebServerStatistics().ConnectivityCheckOfProxyService(authedContext(),
		mcpapiv1.ConnectivityCheckReq{Options: apiv1.ConnectivityCheckOfProxiedServersRequestOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
		}})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}
}

// TestConnectivityCheckPassesTheProbe verifies the probed service is forwarded
// as the store answered it.
func TestConnectivityCheckPassesTheProbe(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	statistics := storev1.NewMockWebServerStatisticsStore(ctrl)
	store.EXPECT().WebServerStatistics().Return(statistics).AnyTimes()

	info := apiv1.ProxyServiceInfo{ServerName: "web-01", ServerPort: 80, Location: "/api"}
	statistics.EXPECT().ConnectivityCheckOfProxyService(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			_ context.Context, opts *apiv1.ConnectivityCheckOfProxiedServersRequestOptions,
		) (apiv1.ProxyServiceInfo, error) {
			if opts.Config != "nginx.conf" {
				t.Errorf("the store received the configuration %q", opts.Config)
			}
			return info, nil
		})

	resp, err := factory.WebServerStatistics().ConnectivityCheckOfProxyService(authedContext(),
		mcpapiv1.ConnectivityCheckReq{Options: apiv1.ConnectivityCheckOfProxiedServersRequestOptions{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			ConfigContextPos: apiv1.ConfigContextPos{Config: "nginx.conf"},
		}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Info.ServerName != "web-01" || resp.Info.Location != "/api" {
		t.Fatalf("unexpected info: %+v", resp.Info)
	}
}

// TestExportProxyServiceInfoToExcel verifies the workbook export answers a
// file name and rejects an empty workbook.
func TestExportProxyServiceInfoToExcel(t *testing.T) {
	t.Run("empty workbook", func(t *testing.T) {
		factory, store, ctrl := newTestFactory(t)
		statistics := storev1.NewMockWebServerStatisticsStore(ctrl)
		store.EXPECT().WebServerStatistics().Return(statistics).AnyTimes()
		statistics.EXPECT().ExportProxyServiceInfoToExcel(gomock.Any(), gomock.Any()).
			Return([]byte(nil), nil)

		_, err := factory.WebServerStatistics().ExportProxyServiceInfoToExcel(authedContext(),
			mcpapiv1.ExportProxyServiceInfoReq{Options: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}})
		if !code.IsCode(err, code.ErrBackendError) {
			t.Fatalf("expected %d, got %v", code.ErrBackendError, err)
		}
	})

	t.Run("workbook", func(t *testing.T) {
		factory, store, ctrl := newTestFactory(t)
		statistics := storev1.NewMockWebServerStatisticsStore(ctrl)
		store.EXPECT().WebServerStatistics().Return(statistics).AnyTimes()
		workbook := []byte("xlsx-bytes")
		statistics.EXPECT().ExportProxyServiceInfoToExcel(gomock.Any(), gomock.Any()).
			Return(workbook, nil)

		resp, err := factory.WebServerStatistics().ExportProxyServiceInfoToExcel(authedContext(),
			mcpapiv1.ExportProxyServiceInfoReq{Options: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(resp.FileName, "proxy-services-web-01-") ||
			!strings.HasSuffix(resp.FileName, ".xlsx") {
			t.Fatalf("unexpected file name %q", resp.FileName)
		}
		if !reflect.DeepEqual(resp.Workbook, workbook) {
			t.Fatalf("got %q, want %q", resp.Workbook, workbook)
		}
	})

	t.Run("backend error", func(t *testing.T) {
		factory, store, ctrl := newTestFactory(t)
		statistics := storev1.NewMockWebServerStatisticsStore(ctrl)
		store.EXPECT().WebServerStatistics().Return(statistics).AnyTimes()
		boom := errors.New("the backend is down")
		statistics.EXPECT().ExportProxyServiceInfoToExcel(gomock.Any(), gomock.Any()).
			Return(nil, boom)

		_, err := factory.WebServerStatistics().ExportProxyServiceInfoToExcel(authedContext(),
			mcpapiv1.ExportProxyServiceInfoReq{Options: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"}})
		if !errors.Is(err, boom) {
			t.Fatalf("expected the backend error, got %v", err)
		}
	})
}

// TestBinCMDExecMapsTheAnswer verifies the command and its arguments reach the
// store and the output is forwarded.
func TestBinCMDExecMapsTheAnswer(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	binCMDs := storev1.NewMockWebServerBinCMDStore(ctrl)
	store.EXPECT().WebServerBinCMDs().Return(binCMDs).AnyTimes()

	binCMDs.EXPECT().Exec(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, req *apiv1.WebServerBinCMDExecRequest) (*apiv1.WebServerBinCMDExecResponse, error) {
			if req.ServerName != "web-01" {
				t.Errorf("the store received the server %q", req.ServerName)
			}
			if !reflect.DeepEqual(req.Args, []string{"nginx", "-t"}) {
				t.Errorf("the store received the arguments %+v", req.Args)
			}
			return &apiv1.WebServerBinCMDExecResponse{Successful: true, Stdout: "ok"}, nil
		})

	resp, err := factory.WebServerBinCMDs().Exec(authedContext(), mcpapiv1.BinCMDExecReq{
		Options: apiv1.WebServerBinCMDExecRequest{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			Args:             []string{"nginx", "-t"},
		},
		Confirm: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := mcpapiv1.BinCMDExecResp{Successful: true, Stdout: "ok"}
	if resp != want {
		t.Fatalf("got %+v, want %+v", resp, want)
	}
}

// TestBinCMDExecRejectsEmptyArguments verifies the command tool names the
// command it runs.
func TestBinCMDExecRejectsEmptyArguments(t *testing.T) {
	factory, _, _ := newTestFactory(t)

	_, err := factory.WebServerBinCMDs().Exec(authedContext(), mcpapiv1.BinCMDExecReq{
		Options: apiv1.WebServerBinCMDExecRequest{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
		},
		Confirm: true,
	})
	if !code.IsCode(err, code.ErrInvalidArgument) {
		t.Fatalf("expected %d, got %v", code.ErrInvalidArgument, err)
	}
}

// TestBinCMDExecRejectsEmptyBackendAnswer verifies an empty command answer is
// reported as a backend failure.
func TestBinCMDExecRejectsEmptyBackendAnswer(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	binCMDs := storev1.NewMockWebServerBinCMDStore(ctrl)
	store.EXPECT().WebServerBinCMDs().Return(binCMDs).AnyTimes()
	binCMDs.EXPECT().Exec(gomock.Any(), gomock.Any()).Return(nil, nil)

	_, err := factory.WebServerBinCMDs().Exec(authedContext(), mcpapiv1.BinCMDExecReq{
		Options: apiv1.WebServerBinCMDExecRequest{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			Args:             []string{"nginx", "-t"},
		},
		Confirm: true,
	})
	if !code.IsCode(err, code.ErrBackendError) {
		t.Fatalf("expected %d, got %v", code.ErrBackendError, err)
	}
}

// TestBinCMDExecPropagatesStoreError verifies the command tool forwards a
// backend failure unchanged.
func TestBinCMDExecPropagatesStoreError(t *testing.T) {
	factory, store, ctrl := newTestFactory(t)
	binCMDs := storev1.NewMockWebServerBinCMDStore(ctrl)
	store.EXPECT().WebServerBinCMDs().Return(binCMDs).AnyTimes()

	boom := errors.New("the command could not be spawned")
	binCMDs.EXPECT().Exec(gomock.Any(), gomock.Any()).Return(nil, boom)

	_, err := factory.WebServerBinCMDs().Exec(authedContext(), mcpapiv1.BinCMDExecReq{
		Options: apiv1.WebServerBinCMDExecRequest{
			WebServerOptions: apiv1.WebServerOptions{GroupID: 1, HostID: 1, ServerName: "web-01"},
			Args:             []string{"nginx", "-t"},
		},
		Confirm: true,
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected the backend error, got %v", err)
	}
}
