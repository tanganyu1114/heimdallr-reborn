package wire

// BinCMDExecRequest runs one binary command on one web server.
type BinCMDExecRequest struct {
	WebServerTarget
	Args    []string `json:"args" jsonschema:"the command and its arguments, the first element is the binary to run"`
	Confirm bool     `json:"confirm,omitempty" jsonschema:"must be true: the call runs a command on a live host"`
}

// BinCMDExecResponse is the output of one binary command.
type BinCMDExecResponse struct {
	Successful bool   `json:"successful" jsonschema:"whether the command exited with a zero status"`
	Stdout     string `json:"stdout" jsonschema:"the standard output of the command"`
	Stderr     string `json:"stderr" jsonschema:"the standard error of the command"`
}
