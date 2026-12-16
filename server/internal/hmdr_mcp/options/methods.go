package options

import (
	"github.com/ClessLi/component-base/pkg/errors"
	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"

	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
)

// MethodsOptions carries the read/write switches and the name based
// allowlist/denylist of the declared MCP methods.
//
// Every field is a rejection switch: the corresponding filter can only remove
// a declared method, never mount one the declaration does not contain. The
// switches are therefore safe to compose; the first rejection wins and the
// precedence is fixed by NewFilters.
type MethodsOptions struct {
	// ReadEnabled mounts the tools, resources and prompts of group "read".
	ReadEnabled bool `json:"read-enabled" mapstructure:"read-enabled"`

	// WriteEnabled mounts the tools of group "write". Disabled by default:
	// the write tools change the state of a production nginx server.
	WriteEnabled bool `json:"write-enabled" mapstructure:"write-enabled"`

	// HighPrivilegedEnabled mounts the tools labelled privilege=high. It is
	// a subset of the write tools, so it has no effect while WriteEnabled is
	// false.
	HighPrivilegedEnabled bool `json:"high-privileged-enabled" mapstructure:"high-privileged-enabled"`

	// RequireConfirm makes the service layer reject a write request whose
	// confirm argument is not true. Enabled by default.
	RequireConfirm bool `json:"require-confirm" mapstructure:"require-confirm"`

	// Enabled is the allowlist of method names. Empty means "no allowlist",
	// not "nothing allowed".
	Enabled []string `json:"enabled" mapstructure:"enabled"`

	// Disabled is the denylist of method names. It wins over Enabled.
	Disabled []string `json:"disabled" mapstructure:"disabled"`
}

// NewMethodsOptions returns MethodsOptions with the documented defaults: read
// methods on, write and high privileged methods off, confirmation required.
func NewMethodsOptions() *MethodsOptions {
	return &MethodsOptions{
		ReadEnabled:           true,
		WriteEnabled:          false,
		HighPrivilegedEnabled: false,
		RequireConfirm:        true,
		Enabled:               []string{},
		Disabled:              []string{},
	}
}

// Validate reports the invalid method options.
func (o *MethodsOptions) Validate() []error {
	errs := make([]error, 0, 2)

	denied := make(map[string]struct{}, len(o.Disabled))
	for _, name := range o.Disabled {
		if name == "" {
			errs = append(errs, errors.New("--methods.disabled: entries must not be empty"))
			continue
		}
		denied[name] = struct{}{}
	}

	for _, name := range o.Enabled {
		if name == "" {
			errs = append(errs, errors.New("--methods.enabled: entries must not be empty"))
			continue
		}
		if _, ok := denied[name]; ok {
			errs = append(errs, errors.Errorf(
				"method %q appears in both --methods.enabled and --methods.disabled; "+
					"the denylist always wins, remove it from one of them", name))
		}
	}

	return errs
}

// Complete fills in the defaults that depend on the other options.
func (o *MethodsOptions) Complete() error {
	if o.Enabled == nil {
		o.Enabled = []string{}
	}
	if o.Disabled == nil {
		o.Disabled = []string{}
	}
	return nil
}

// NewFilters builds the rejection filters of the method declarations.
//
// The frame runs the filters in order and the first rejection wins, so the
// order below fixes the documented precedence, most specific declaration
// first:
//
//	Disabled > methods.disabled > methods.enabled > read/write switch > privilege switch
//
// Every filter only rejects. An allowlist therefore cannot mount a method the
// denylist or a switch already pruned, which is what makes the switches safe
// to combine. A pruned method is never mounted: it is absent from tools/list,
// resources/list and prompts/list, and tools/call reports it as an unknown
// tool instead of reaching a handler.
func (o *MethodsOptions) NewFilters() []mcpregisterv1.MethodFilter {
	if o == nil {
		o = NewMethodsOptions()
	}
	denied := toNameSet(o.Disabled)
	allowed := toNameSet(o.Enabled)

	return []mcpregisterv1.MethodFilter{
		// A declaration marked Disabled documents a capability a later
		// version will mount; it is never registered.
		func(registration mcpregisterv1.MethodRegistration) bool {
			return !registration.Metadata.Disabled
		},
		// The operator denylist wins over every switch.
		func(registration mcpregisterv1.MethodRegistration) bool {
			_, listed := denied[registration.Name]
			return !listed
		},
		// An empty allowlist means "no allowlist", not "nothing allowed".
		func(registration mcpregisterv1.MethodRegistration) bool {
			if len(allowed) == 0 {
				return true
			}
			_, listed := allowed[registration.Name]
			return listed
		},
		// The read tools, resources and prompt.
		func(registration mcpregisterv1.MethodRegistration) bool {
			return registration.Metadata.Group != txpv1.GroupRead || o.ReadEnabled
		},
		// The configuration writes.
		func(registration mcpregisterv1.MethodRegistration) bool {
			return registration.Metadata.Group != txpv1.GroupWrite || o.WriteEnabled
		},
		// The commands, a subset of the writes: the privilege switch has no
		// effect while the write switch keeps the method pruned.
		func(registration mcpregisterv1.MethodRegistration) bool {
			return registration.Metadata.Labels[txpv1.LabelPrivilege] != txpv1.PrivilegeHigh ||
				o.HighPrivilegedEnabled
		},
	}
}

// toNameSet turns a name list into a lookup set.
func toNameSet(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set
}
