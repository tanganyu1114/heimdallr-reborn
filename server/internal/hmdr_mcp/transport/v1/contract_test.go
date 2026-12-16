package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// updateContract rewrites the golden file instead of comparing against it.
var updateContract = flag.Bool("update", false, "rewrite the golden contract of the published tools")

// contractPath is the golden file that pins the contract a client reads.
const contractPath = "testdata/tools_contract.json"

// toolContract is one tool as the caller of tools/list observes it.
//
// It holds the values of the answer and the metadata the filters of the
// options package prune by, which the client cannot see but an operator
// configures against. The handler is out of the picture on purpose: the
// contract of the service is what it promises, not how it computes it.
type toolContract struct {
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Group        string            `json:"group"`
	Visibility   string            `json:"visibility"`
	Labels       map[string]string `json:"labels,omitempty"`
	InputSchema  json.RawMessage   `json:"inputSchema"`
	OutputSchema json.RawMessage   `json:"outputSchema,omitempty"`
}

// TestPublishedToolContract pins the tool surface of the service.
//
// The service is mounted on a real SDK server and listed through a real client
// session, so the golden file is the answer a client reads, not a reproduction
// of it: the names, the descriptions, the schemas the SDK derived from the wire
// types and the hand written ones, and the metadata the filters prune by.
//
// Run `go test ./transport/v1 -run TestPublishedToolContract -update` to accept
// an intended change; every other difference is a regression a client would
// notice.
func TestPublishedToolContract(t *testing.T) {
	definitions := toolDefinitions()
	declared := make(map[string]toolDefinition, len(definitions))
	for _, definition := range definitions {
		if definition.name == "" {
			t.Fatalf("a tool of the declaration table carries no name")
		}
		if definition.description == "" {
			t.Errorf("the tool %q carries no description", definition.name)
		}
		if _, duplicate := declared[definition.name]; duplicate {
			t.Errorf("the tool %q is declared twice", definition.name)
		}
		declared[definition.name] = definition
	}

	contracts := make([]toolContract, 0, len(definitions))
	for _, tool := range advertisedTools(t) {
		definition, known := declared[tool.Name]
		if !known {
			t.Fatalf("the tool %q is advertised but not declared", tool.Name)
		}
		contracts = append(contracts, toolContract{
			Name:         tool.Name,
			Description:  tool.Description,
			Group:        definition.metadata.Group,
			Visibility:   definition.metadata.Visibility,
			Labels:       definition.metadata.Labels,
			InputSchema:  rawSchema(t, tool.Name, "input", tool.InputSchema),
			OutputSchema: rawSchema(t, tool.Name, "output", tool.OutputSchema),
		})
	}
	if len(contracts) != len(definitions) {
		t.Fatalf("got %d advertised tools, want the %d declared ones", len(contracts), len(definitions))
	}
	sort.Slice(contracts, func(left, right int) bool {
		return contracts[left].Name < contracts[right].Name
	})

	got, err := json.MarshalIndent(contracts, "", "  ")
	if err != nil {
		t.Fatalf("marshal the tool contract: %v", err)
	}
	got = append(got, '\n')

	if *updateContract {
		if err := os.MkdirAll(filepath.Dir(contractPath), 0o755); err != nil {
			t.Fatalf("prepare the golden directory: %v", err)
		}
		if err := os.WriteFile(contractPath, got, 0o644); err != nil {
			t.Fatalf("write the golden contract: %v", err)
		}
		return
	}

	want, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read the golden contract (run this test with -update to create it): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the tool contract changed:\n%s\nrun this test with -update once the change is intended",
			firstDifference(string(want), string(got)))
	}
}

// advertisedTools mounts the service on a real SDK server and lists it through
// a real client, the way a client of the deployment does.
//
// The handlers are assembled from the stub endpoints: mounting stores them and
// never calls them, so the tool surface is complete without a backend.
func advertisedTools(t *testing.T) []*mcp.Tool {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "heimdallr-mcp-contract", Version: "test"}, nil)
	for _, registration := range NewMethodRegistrations(stubFactory{}) {
		// The tools a later version mounts are declared disabled: the filters
		// of the options package drop them and so does the mounting.
		if registration.Kind != mcpregisterv1.KindTool || registration.Metadata.Disabled {
			continue
		}
		registration.Register(server)
	}

	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("connect the server side of the listing: %v", err)
	}
	t.Cleanup(func() {
		if err := serverSession.Close(); err != nil {
			t.Errorf("close the server side of the listing: %v", err)
		}
	})
	client := mcp.NewClient(&mcp.Implementation{Name: "heimdallr-mcp-contract-client", Version: "test"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect the client side of the listing: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close the client side of the listing: %v", err)
		}
	})

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list the tools of the service: %v", err)
	}
	return listed.Tools
}

// rawSchema renders one schema of the answer, leaving an absent one empty: a
// tool that answers with an untyped value publishes no output schema.
func rawSchema(t *testing.T, name, side string, schema any) json.RawMessage {
	t.Helper()
	if schema == nil {
		return nil
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("marshal the %s schema of %q: %v", side, name, err)
	}
	return raw
}

// firstDifference reports the first line two documents disagree on.
//
// The contract runs to a few thousand lines, so the whole pair would bury the
// failure; the first divergence names the tool and the property that moved.
func firstDifference(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	for index := 0; index < len(wantLines) && index < len(gotLines); index++ {
		if wantLines[index] != gotLines[index] {
			return "first difference at line " + strconv.Itoa(index+1) +
				":\n  want: " + wantLines[index] + "\n  got:  " + gotLines[index]
		}
	}
	return "the golden contract has " + strconv.Itoa(len(wantLines)) +
		" lines, the derived one has " + strconv.Itoa(len(gotLines))
}
