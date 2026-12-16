package options

// Validate reports the invalid options of every section.
func (o *Options) Validate() []error {
	errs := make([]error, 0, 15)
	errs = append(errs, o.GenericServerRunOptions.Validate()...)
	errs = append(errs, o.MCPServing.Validate()...)
	errs = append(errs, o.InsecureServing.Validate()...)
	errs = append(errs, o.ClientOptions.Validate()...)
	errs = append(errs, o.Methods.Validate()...)
	errs = append(errs, o.ConnectivityOptions.Validate()...)
	errs = append(errs, o.Log.Validate()...)

	return errs
}
