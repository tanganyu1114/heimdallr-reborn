package options

import (
	"testing"

	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"

	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"
)

// method builds a declaration carrying only the metadata the filters read.
func method(name, group string, highPrivileged, disabled bool) mcpregisterv1.MethodRegistration {
	metadata := mcpregisterv1.MethodMetadata{
		Group:      group,
		Visibility: group,
		Disabled:   disabled,
	}
	if highPrivileged {
		metadata.Labels = map[string]string{txpv1.LabelPrivilege: txpv1.PrivilegeHigh}
	}
	return mcpregisterv1.MethodRegistration{
		Name:     name,
		Kind:     mcpregisterv1.KindTool,
		Metadata: metadata,
	}
}

// resource builds a resource declaration of the read group.
func resource(name string) mcpregisterv1.MethodRegistration {
	return mcpregisterv1.MethodRegistration{
		Name:     name,
		Kind:     mcpregisterv1.KindResource,
		Metadata: mcpregisterv1.MethodMetadata{Group: txpv1.GroupRead, Visibility: txpv1.GroupRead},
	}
}

// survives reports whether the filters of the options mount a declaration.
func survives(options *MethodsOptions, registration mcpregisterv1.MethodRegistration) bool {
	return len(mcpregisterv1.ApplyFilters(
		[]mcpregisterv1.MethodRegistration{registration}, options.NewFilters()...)) == 1
}

// writing returns the defaults with the write switch on.
func writing() *MethodsOptions {
	options := NewMethodsOptions()
	options.WriteEnabled = true
	return options
}

// writingHigh returns the defaults with the write and high privileged switches
// on.
func writingHigh() *MethodsOptions {
	options := writing()
	options.HighPrivilegedEnabled = true
	return options
}

// allowed returns the defaults with an allowlist.
func allowed(names ...string) *MethodsOptions {
	options := NewMethodsOptions()
	options.Enabled = names
	return options
}

// denied returns the defaults with a denylist.
func denied(names ...string) *MethodsOptions {
	options := NewMethodsOptions()
	options.Disabled = names
	return options
}

// TestNewFiltersHonourTheDocumentedPrecedence verifies the filters prune a
// declaration by the documented order: Disabled > methods.disabled >
// methods.enabled > read/write switch > privilege switch.
func TestNewFiltersHonourTheDocumentedPrecedence(t *testing.T) {
	read := method("read_tool", txpv1.GroupRead, false, false)
	write := method("write_tool", txpv1.GroupWrite, false, false)
	command := method("command_tool", txpv1.GroupWrite, true, false)
	postponed := method("postponed_tool", txpv1.GroupWrite, false, true)

	deniedWriting := writing()
	deniedWriting.Disabled = []string{"write_tool"}

	readingDisabled := NewMethodsOptions()
	readingDisabled.ReadEnabled = false

	onlyHighPrivileged := NewMethodsOptions()
	onlyHighPrivileged.HighPrivilegedEnabled = true

	tests := []struct {
		name         string
		options      *MethodsOptions
		registration mcpregisterv1.MethodRegistration
		want         bool
	}{
		{
			name:         "the defaults mount the read methods",
			options:      NewMethodsOptions(),
			registration: read,
			want:         true,
		},
		{
			name:         "the defaults prune the write methods",
			options:      NewMethodsOptions(),
			registration: write,
			want:         false,
		},
		{
			name:         "the write switch mounts the write methods",
			options:      writing(),
			registration: write,
			want:         true,
		},
		{
			name:         "the write switch keeps the commands pruned",
			options:      writing(),
			registration: command,
			want:         false,
		},
		{
			name:         "both switches mount the commands",
			options:      writingHigh(),
			registration: command,
			want:         true,
		},
		{
			name:         "the privilege switch alone does not mount a command",
			options:      onlyHighPrivileged,
			registration: command,
			want:         false,
		},
		{
			name:         "a disabled declaration is never mounted",
			options:      writingHigh(),
			registration: postponed,
			want:         false,
		},
		{
			name:         "the allowlist mounts a listed method",
			options:      allowed("read_tool"),
			registration: read,
			want:         true,
		},
		{
			name:         "the allowlist prunes an unlisted method",
			options:      allowed("other_tool"),
			registration: read,
			want:         false,
		},
		{
			name:         "the denylist wins over the allowlist",
			options:      denied("read_tool"),
			registration: read,
			want:         false,
		},
		{
			name:         "the denylist wins over the switch",
			options:      deniedWriting,
			registration: write,
			want:         false,
		},
		{
			name:         "the read switch prunes the read methods",
			options:      readingDisabled,
			registration: read,
			want:         false,
		},
		{
			name:         "the read switch prunes every kind of the read group",
			options:      readingDisabled,
			registration: resource("heimdallr://agents"),
			want:         false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := survives(tc.options, tc.registration); got != tc.want {
				t.Fatalf("got mounted %v, want %v", got, tc.want)
			}
		})
	}
}

// TestNewFiltersOnNilOptionsFallBackToTheDefaults verifies a nil options value
// is read as the documented defaults instead of panicking.
func TestNewFiltersOnNilOptionsFallBackToTheDefaults(t *testing.T) {
	var options *MethodsOptions

	if !survives(options, method("read_tool", txpv1.GroupRead, false, false)) {
		t.Fatal("got the read methods pruned, want them mounted by default")
	}
	if survives(options, method("write_tool", txpv1.GroupWrite, false, false)) {
		t.Fatal("got the write methods mounted, want them pruned by default")
	}
}

// TestMethodsOptionsValidate verifies the invalid combinations are reported
// before the server starts.
func TestMethodsOptionsValidate(t *testing.T) {
	tests := []struct {
		name     string
		options  *MethodsOptions
		wantErrs int
	}{
		{
			name:    "the defaults are valid",
			options: NewMethodsOptions(),
		},
		{
			name:     "an empty allowlist entry",
			options:  &MethodsOptions{Enabled: []string{""}},
			wantErrs: 1,
		},
		{
			name:     "an empty denylist entry",
			options:  &MethodsOptions{Disabled: []string{""}},
			wantErrs: 1,
		},
		{
			name:     "a name in both lists",
			options:  &MethodsOptions{Enabled: []string{"group_get"}, Disabled: []string{"group_get"}},
			wantErrs: 1,
		},
		{
			name:     "two conflicting names",
			options:  &MethodsOptions{Enabled: []string{"a", "b"}, Disabled: []string{"a", "b"}},
			wantErrs: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(tc.options.Validate()); got != tc.wantErrs {
				t.Fatalf("got %d errors, want %d: %v", got, tc.wantErrs, tc.options.Validate())
			}
		})
	}
}

// TestMethodsOptionsCompleteFillsTheEmptyLists verifies a decoded configuration
// always carries usable lists.
func TestMethodsOptionsCompleteFillsTheEmptyLists(t *testing.T) {
	options := &MethodsOptions{}

	if err := options.Complete(); err != nil {
		t.Fatalf("got error %v, want none", err)
	}
	if options.Enabled == nil || options.Disabled == nil {
		t.Fatalf("got enabled %v and disabled %v, want empty lists", options.Enabled, options.Disabled)
	}
}
