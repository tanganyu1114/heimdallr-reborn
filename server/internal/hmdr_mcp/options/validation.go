package options

import (
	"github.com/ClessLi/component-base/pkg/errors"
)

// Validate reports the invalid options of every section.
func (o *Options) Validate() []error {
	errs := make([]error, 0, 17)
	errs = append(errs, o.GenericServerRunOptions.Validate()...)
	errs = append(errs, o.MCPServing.Validate()...)
	errs = append(errs, o.InsecureServing.Validate()...)
	errs = append(errs, o.ClientOptions.Validate()...)
	errs = append(errs, o.Methods.Validate()...)
	errs = append(errs, o.ConnectivityOptions.Validate()...)
	errs = append(errs, o.Auth.Validate()...)
	if o.Auth != nil && o.Auth.Enabled && o.MCPServing != nil &&
		o.Auth.PathPrefix != "" && o.Auth.PathPrefix == o.MCPServing.MCPPath {
		errs = append(errs, errors.Errorf(
			"--auth.path-prefix %q: must differ from --mcp.path", o.Auth.PathPrefix))
	}
	if o.Auth != nil && o.Auth.Enabled && o.GenericServerRunOptions != nil &&
		o.GenericServerRunOptions.HTTPWriteTimeout > 0 {
		elicitWait := o.Auth.ElicitWait
		if elicitWait == 0 {
			elicitWait = DefaultAuthElicitWait
		}
		if elicitWait > 0 && elicitWait >= o.GenericServerRunOptions.HTTPWriteTimeout {
			errs = append(errs, errors.Errorf(
				"--auth.elicit-wait %v: must stay below --server.http-write-timeout %v",
				elicitWait, o.GenericServerRunOptions.HTTPWriteTimeout))
		}
	}
	errs = append(errs, o.Log.Validate()...)

	return errs
}
