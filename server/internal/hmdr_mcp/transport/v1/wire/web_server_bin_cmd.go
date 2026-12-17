package wire

// BinCMDExecRequest runs one binary command on one web server.
type BinCMDExecRequest struct {
	WebServerTarget
	Args    []string `json:"args" jsonschema:"the command and its arguments, the first element is the binary to run\n\n中文：命令及其参数，第一个元素为要运行的可执行文件"`
	Confirm bool     `json:"confirm,omitempty" jsonschema:"must be true: the call runs a command on a live host\n\n中文：必须为 true：该调用会在正在运行的主机上执行命令"`
}

// BinCMDExecResponse is the output of one binary command.
type BinCMDExecResponse struct {
	Successful bool   `json:"successful" jsonschema:"whether the command exited with a zero status\n\n中文：命令是否以零退出码结束"`
	Stdout     string `json:"stdout" jsonschema:"the standard output of the command\n\n中文：命令的标准输出"`
	Stderr     string `json:"stderr" jsonschema:"the standard error of the command\n\n中文：命令的标准错误输出"`
}
