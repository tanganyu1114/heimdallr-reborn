package code

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/ClessLi/component-base/pkg/errors"
)

// The package owns two service IDs, see doc.go: 00 is the shared space of the project
// and still carries placeholders only, 14 is the MCP server, the first sub project to
// adopt structured codes. Both are checked below, so a code that moves from one segment
// to the other cannot keep its number by accident.
const (
	sharedServiceID = 0
	mcpServiceID    = 14
)

// table is the whole list of codes together with what the generator was told to derive
// out of the comment of each constant. It is written by hand on purpose: the duplicate
// guard is the init of code_generated.go, errors.Register panics on a collision, so the
// only thing left to prove is that the generated registration still says what the
// numbered source files claim. A constant added to 0base.go or 14mcp.go without an entry
// here, or a `go generate` that was never re-run, fails one of the tests below.
type tableEntry struct {
	name    string
	value   int
	service int    // the SS of the number, the service ID of doc.go
	module  int    // the MM of the number, the division of doc.go
	status  int    // the HTTP status of the registration
	message string // the opening of the user facing message
	retry   bool   // a member of the retryable set promised by doc.go
}

var table = []tableEntry{
	{"ErrReserved", ErrReserved, sharedServiceID, 0, http.StatusInternalServerError, "Reserved placeholder", false},
	{"ErrUnknown", ErrUnknown, mcpServiceID, 0, http.StatusInternalServerError, "Contact the Heimdallr administrator", false},
	{"ErrAuthTokenMissing", ErrAuthTokenMissing, mcpServiceID, 1, http.StatusUnauthorized, "Sign in to Heimdallr through the authorization page", false},
	{"ErrAuthTokenInvalid", ErrAuthTokenInvalid, mcpServiceID, 1, http.StatusUnauthorized, "Sign in again through the authorization page", false},
	{"ErrAuthTokenExpired", ErrAuthTokenExpired, mcpServiceID, 1, http.StatusUnauthorized, "Renew the Heimdallr sign-in through the authorization page", false},
	{"ErrPermissionDenied", ErrPermissionDenied, mcpServiceID, 1, http.StatusForbidden, "Ask the Heimdallr administrator to grant the Casbin policy", false},
	{"ErrAuthRequired", ErrAuthRequired, mcpServiceID, 1, http.StatusUnauthorized, "Complete the Heimdallr sign-in through the authorization page", false},
	{"ErrInvalidArgument", ErrInvalidArgument, mcpServiceID, 2, http.StatusBadRequest, "Check the tool arguments", false},
	{"ErrConfirmRequired", ErrConfirmRequired, mcpServiceID, 2, http.StatusBadRequest, "Repeat the call with the confirm argument", false},
	{"ErrProbeThrottled", ErrProbeThrottled, mcpServiceID, 3, http.StatusTooManyRequests, "Retry the connectivity check", true},
	{"ErrBackendError", ErrBackendError, mcpServiceID, 4, http.StatusInternalServerError, "Contact the Heimdallr administrator", false},
	{"ErrBackendUnavailable", ErrBackendUnavailable, mcpServiceID, 4, http.StatusServiceUnavailable, "Retry the call after the Heimdallr backend", true},
}

func TestNamespaceIsTheOneProjectWideName(t *testing.T) {
	// One namespace for the whole project: the API service, the CLI and the MCP server
	// all report failures of Heimdallr, no sub project gets its own namespace.
	if Namespace != "Heimdallr" {
		t.Errorf("Namespace = %q, want %q", Namespace, "Heimdallr")
	}
}

func TestCodesStayInTheAssignedServiceID(t *testing.T) {
	for _, e := range table {
		if got := e.value / 10000; got != e.service {
			t.Errorf("%s = %d sits in service ID %d, want %d", e.name, e.value, got, e.service)
		}
		// A module base such as 140100 would be a valid number and a useless code, the
		// first value of a block is 01.
		if e.value == 0 || e.value%100 == 0 {
			t.Errorf("%s = %d, a code must not be 0 and must not end in 00, the module base is reserved", e.name, e.value)
		}
		if got := (e.value / 100) % 100; got != e.module {
			t.Errorf("%s = %d sits in module %02d, want %02d", e.name, e.value, got, e.module)
		}
	}
}

// errors.Register panics when the same namespace registers the same code twice, so two
// segments only coexist while their ranges stay apart. The shared segment starts at 1,
// the MCP segment at 140001, the check states the invariant the registration relies on.
func TestTheTwoSegmentsDoNotOverlap(t *testing.T) {
	seen := make(map[int]string, len(table))
	for _, e := range table {
		if other, ok := seen[e.value]; ok {
			t.Fatalf("%s and %s are both %d, the registration of code_generated.go would panic", other, e.name, e.value)
		}
		seen[e.value] = e.name
	}

	// Every code of service ID 00 is below 10000, every code of service ID 14 starts at
	// 140000, so the two ranges cannot collide whatever the modules are called later.
	const segmentSize = 10000
	if last := sharedServiceID*segmentSize + segmentSize - 1; last >= mcpServiceID*segmentSize {
		t.Fatalf("the shared segment ends at %d, it would overlap the MCP segment at %d", last, mcpServiceID*segmentSize)
	}
}

// The shared segment of service ID 00 is reserved for the project: the MCP server must
// not quietly park one of its codes there, and nothing else may claim a shared number
// before the API service adopts the same layout.
func TestSharedSegmentIsPlaceholdersOnly(t *testing.T) {
	var shared []string
	for _, e := range table {
		if e.service == sharedServiceID {
			shared = append(shared, e.name)
		}
	}
	if len(shared) != 1 || shared[0] != "ErrReserved" {
		t.Errorf("the shared segment holds %v, want only ErrReserved", shared)
	}
}

func TestRegisteredCodesCarryTheDocumentedContract(t *testing.T) {
	for _, e := range table {
		coder := errors.ParseCoder(WithCode(e.value, "internal detail of %s", e.name))
		if coder.Code() != e.value {
			t.Errorf("%s: ParseCoder returned code %d, the registration of code_generated.go is missing or stale", e.name, coder.Code())
		}
		if coder.HTTPStatus() != e.status {
			t.Errorf("%s: HTTP status = %d, want %d", e.name, coder.HTTPStatus(), e.status)
		}
		if coder.Namespace() != Namespace {
			t.Errorf("%s: namespace = %q, want %q", e.name, coder.Namespace(), Namespace)
		}
		if !strings.HasPrefix(coder.String(), e.message) {
			t.Errorf("%s: message = %q, want it to start with %q", e.name, coder.String(), e.message)
		}
		// The reference is what an agent can be told to read, an empty one means the
		// generator did not find the documentation output.
		if !strings.Contains(coder.Reference(), "error_code_generated.md") {
			t.Errorf("%s: reference = %q, want a link into the generated code list", e.name, coder.Reference())
		}
	}
}

func TestRetryableSetIsTheOneThePackageDocumentationPromises(t *testing.T) {
	for _, e := range table {
		status := errors.ParseCoder(WithCode(e.value, "x")).HTTPStatus()
		got := status == http.StatusRequestTimeout ||
			status == http.StatusTooManyRequests ||
			status == http.StatusServiceUnavailable
		if got != e.retry {
			t.Errorf("%s (HTTP %d): retryable = %v, want %v", e.name, status, got, e.retry)
		}
	}
}

// The tool error text an MCP client reads back is the registered message and nothing
// else, the dynamic half of the error is for the access log. Were %v to leak the format
// arguments, a caller could read the credential of another caller out of a failure.
func TestPlainTextIsTheRegisteredMessageAndNothingMore(t *testing.T) {
	detail := "token=super-secret-value"
	err := WithCode(ErrInvalidArgument, "the argument %q of the tool is %s", "fingerprints", detail)
	coder := errors.ParseCoder(err)

	if err.Error() != coder.String() {
		t.Errorf("Error() = %q, want the registered message %q", err.Error(), coder.String())
	}
	if strings.Contains(err.Error(), detail) {
		t.Errorf("Error() = %q, the dynamic detail must not reach the caller facing text", err.Error())
	}
	// The log form keeps both halves, which is what the operator needs to trace a call.
	if verbose := fmt.Sprintf("%+v", err); !strings.Contains(verbose, detail) {
		t.Errorf("the verbose form must keep the detail %q for the log, got %q", detail, verbose)
	}
	if verbose := fmt.Sprintf("%+v", err); !strings.Contains(verbose, fmt.Sprint(ErrInvalidArgument)) {
		t.Errorf("the verbose form %q must name the code %d", verbose, ErrInvalidArgument)
	}
}

func TestUnregisteredCodeFallsBackToUnknown(t *testing.T) {
	// A code of another project never reaches this namespace, the agent must not be
	// told it is a Heimdallr failure of a known kind.
	coder := errors.ParseCoder(WithCode(mcpServiceID*10000+9901, "nothing registers this"))
	if coder.Code() == mcpServiceID*10000+9901 {
		t.Error("an unregistered code must not report itself as registered")
	}
	if coder.Namespace() == Namespace {
		t.Errorf("namespace = %q, want the fallback of the framework", coder.Namespace())
	}
}

func TestIsCodeSeesThroughWrappingAndIgnoresForeignNamespaces(t *testing.T) {
	cause := errors.New("the upstream refused the connection")
	err := WrapC(cause, ErrBackendUnavailable, "Heimdallr is not reachable at %s", "127.0.0.1:8088")

	if !IsCode(err, ErrBackendUnavailable) {
		t.Error("IsCode must find the code of a wrapped error")
	}
	if IsCode(err, ErrBackendError) {
		t.Error("one code must not match another code of the same module")
	}
	// The numbers of this package mean nothing to another namespace, the same integer
	// there is a different failure.
	if errors.IsCode(err, "another-service", ErrBackendUnavailable) {
		t.Error("a namespace must isolate its own numbers")
	}
	if errors.Cause(err) != cause {
		t.Error("the original failure must stay reachable for the log")
	}
	// The caller facing text of a wrapped error is still the message of the code.
	if err.Error() != errors.ParseCoder(err).String() {
		t.Errorf("Error() = %q, want the registered message", err.Error())
	}
}

// An MCP tool handler answers with a result and not with an error, so the pipeline hands
// the failure over as a value. A nil wrapped error must stay nil, otherwise the pipeline
// would report a success as a failure of the code ErrBackendError.
func TestWrapCOfNoFailureIsNoFailure(t *testing.T) {
	if err := WrapC(nil, ErrBackendError, "must not be rendered"); err != nil {
		t.Errorf("WrapC(nil, ...) = %v, want nil", err)
	}
	if errors.ParseCoder(nil) != nil {
		t.Error("ParseCoder(nil) must stay nil rather than report the unknown coder")
	}
}
