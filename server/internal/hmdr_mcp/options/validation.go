package options

import (
	"github.com/ClessLi/component-base/pkg/errors"
)

// Validate reports the invalid options of every section.
func (o *Options) Validate() []error {
	errs := make([]error, 0, 17)
	errs = append(errs, o.GenericServerRunOptions.Validate()...)
	errs = append(errs, o.MCPServing.Validate()...)
	if o.MCPServing != nil && urlAuthConfigured(o.MCPServing.URLAuth) {
		errs = append(errs, errors.New(
			"--mcp.url-auth: framework URL authentication requires provider hooks that this service does not install; "+
				"use the auth section instead"))
	}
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
	errs = append(errs, o.Log.Validate()...)

	return errs
}
