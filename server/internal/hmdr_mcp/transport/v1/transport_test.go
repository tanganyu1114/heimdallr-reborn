package v1

import (
	"sort"
	"testing"

	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"
)

// TestMethodRegistrationsDeclareEveryMethod verifies the declaration table
// carries every method the service knows, with the metadata the filters prune
// by.
func TestMethodRegistrationsDeclareEveryMethod(t *testing.T) {
	// The declaration table only stores the handlers, it never calls them, so
	// the stub endpoints are enough to inspect it.
	registrations := NewMethodRegistrations(stubFactory{})

	if len(registrations) != 36 {
		t.Fatalf("got %d registrations, want 36", len(registrations))
	}

	byName := make(map[string]mcpregisterv1.MethodRegistration, len(registrations))
	var tools, resources, prompts, disabled int
	for _, registration := range registrations {
		if _, exists := byName[registration.Name]; exists {
			t.Fatalf("the method %q is declared twice", registration.Name)
		}
		byName[registration.Name] = registration

		switch registration.Kind {
		case mcpregisterv1.KindTool:
			tools++
		case mcpregisterv1.KindResource:
			resources++
		case mcpregisterv1.KindPrompt:
			prompts++
		default:
			t.Fatalf("the method %q carries an unknown kind %v", registration.Name, registration.Kind)
		}
		if registration.Metadata.Disabled {
			disabled++
		}
	}

	if tools != 31 || resources != 4 || prompts != 1 {
		t.Fatalf("got %d tools, %d resources and %d prompts, want 31/4/1", tools, resources, prompts)
	}
	if disabled != 7 {
		t.Fatalf("got %d disabled methods, want 7", disabled)
	}

	read := byName[ToolAgentInfoGet]
	if read.Metadata.Group != GroupRead || read.Metadata.Visibility != GroupRead ||
		read.Metadata.Disabled || read.Register == nil || len(read.Metadata.Labels) != 0 {
		t.Fatalf("unexpected read metadata: %+v", read.Metadata)
	}

	highPrivileged := byName[ToolWebServerBinCMDExec]
	if highPrivileged.Metadata.Group != GroupWrite ||
		highPrivileged.Metadata.Labels[LabelPrivilege] != PrivilegeHigh ||
		highPrivileged.Register == nil {
		t.Fatalf("unexpected command metadata: %+v", highPrivileged.Metadata)
	}

	for _, uri := range []string{
		wirev1.AgentsResourceURI,
		wirev1.GroupsResourceURI,
		wirev1.HostsResourceURI,
		wirev1.WebServersResourceURI,
	} {
		registration, exists := byName[uri]
		if !exists || registration.Kind != mcpregisterv1.KindResource || registration.Register == nil {
			t.Fatalf("the resource %q is not declared", uri)
		}
	}

	prompt, exists := byName[wirev1.DiagnoseProxyConnectivityPrompt]
	if !exists || prompt.Kind != mcpregisterv1.KindPrompt || prompt.Register == nil {
		t.Fatalf("the prompt %q is not declared", wirev1.DiagnoseProxyConnectivityPrompt)
	}

	for _, name := range []string{
		"group_create",
		"group_update",
		"group_delete",
		"host_create",
		"host_update",
		"host_delete",
		"web_server_log_watcher",
	} {
		registration, exists := byName[name]
		if !exists {
			t.Fatalf("the postponed method %q is not declared", name)
		}
		if !registration.Metadata.Disabled || registration.Register != nil ||
			registration.Kind != mcpregisterv1.KindTool ||
			registration.Metadata.Group != GroupWrite {
			t.Fatalf("unexpected postponed declaration for %q: %+v", name, registration)
		}
	}

	for _, registration := range registrations {
		if !registration.Metadata.Disabled && registration.Register == nil {
			t.Fatalf("the active method %q carries no register function", registration.Name)
		}
	}
}

// TestMethodRegistrationsMatchTheEnabledSet verifies the declared and the
// enabled method sets agree.
//
// The declarations are diffed instead of counted, so a method that loses its
// activation shows up by name and a duplicate cannot hide behind a total.
func TestMethodRegistrationsMatchTheEnabledSet(t *testing.T) {
	registrations := NewMethodRegistrations(stubFactory{})

	var declared, enabled []string
	for _, registration := range registrations {
		declared = append(declared, registration.Name)
		if !registration.Metadata.Disabled {
			enabled = append(enabled, registration.Name)
		}
	}
	sort.Strings(declared)
	sort.Strings(enabled)

	wantEnabled := make([]string, 0, len(enabled))
	for _, definition := range toolDefinitions() {
		if !definition.metadata.Disabled {
			wantEnabled = append(wantEnabled, definition.name)
		}
	}
	wantEnabled = append(wantEnabled,
		wirev1.AgentsResourceURI,
		wirev1.GroupsResourceURI,
		wirev1.HostsResourceURI,
		wirev1.WebServersResourceURI,
		wirev1.DiagnoseProxyConnectivityPrompt,
	)
	sort.Strings(wantEnabled)

	if diff := setDifference(wantEnabled, enabled); len(diff) != 0 {
		t.Fatalf("the enabled set is missing %v", diff)
	}
	if diff := setDifference(enabled, wantEnabled); len(diff) != 0 {
		t.Fatalf("the enabled set declares unexpected methods %v", diff)
	}
	if diff := setDifference(declared, enabled); len(diff) != 7 {
		t.Fatalf("got %d methods that are declared but not enabled (%v), want the 7 postponed ones",
			len(diff), diff)
	}
}

// setDifference returns the members of left that right does not carry.
func setDifference(left, right []string) []string {
	inRight := make(map[string]struct{}, len(right))
	for _, member := range right {
		inRight[member] = struct{}{}
	}
	difference := make([]string, 0, len(left))
	for _, member := range left {
		if _, exists := inRight[member]; !exists {
			difference = append(difference, member)
		}
	}
	return difference
}

// TestNewMethodRegistrationsNeedsNoBackend verifies the declaration of the
// whole service runs without an endpoint ever being called.
//
// A registration that reached its endpoint at declaration time would make the
// server depend on a reachable backend to start, which the stubs would expose
// as a nil dereference.
func TestNewMethodRegistrationsNeedsNoBackend(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("the declaration called an endpoint: %v", recovered)
		}
	}()

	registrations := NewMethodRegistrations(NewFactory(stubEndpoints{}))

	for _, registration := range registrations {
		if !registration.Metadata.Disabled && registration.Register == nil {
			t.Fatalf("the active method %q carries no register function", registration.Name)
		}
	}
}
