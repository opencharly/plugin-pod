// Package pod is charly's `pod` deployment kind, served over the method table: the `kind:pod` key
// and the rows of the `kind` role it answers. It compiles INTO charly (NewServer via
// plugins_generated.go) or is served OUT-OF-PROCESS by the cmd/serve shim.
//
// A pod is a deployment of the image form, run by the configured container engine (DESIGN §17.1).
// The rows served so far are `describe` and `resolve`; every other row of the role is left out of
// `describe`, so core never calls it (D-ROLE-1) and a call that arrives anyway refuses loudly.
package pod

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/storekit"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// module is this plugin's Go module, what `describe` names it by.
const module spec.Module = "github.com/opencharly/plugin-pod/candy/plugin-pod"

// NewMeta returns the describe half of this plugin's CharlyServer: the module, and the one method it
// serves under the one key it owns (D-PROTO-5).
func NewMeta() *sdk.Meta {
	describe := spec.DescribeOutput{Module: module}
	describe.Method.Kind = map[string][]spec.Word{"pod": {"resolve"}}
	return sdk.NewMeta(describe)
}

// server serves the rows of the `kind` role this plugin provides. sdk.Meta answers `describe` and
// embeds pb.UnimplementedCharlyServer, so every row this plugin does not serve refuses loudly
// instead of panicking.
type server struct{ *sdk.Meta }

// NewServer is the plugin's CharlyServer: the one constructor a per-plugin cmd/serve passes to
// transport.Main, and the one a shared charly-lib registry names for this plugin.
func NewServer() pb.CharlyServer { return server{NewMeta()} }

// Resolve answers the `resolve` row: the host sends one node — its identity, its body under the
// kind's schema with its defaults applied, and its linked references — and the reply is
// `{value, digest}` (#ResolveOutput): the node's resolved value, which for a pod is its body
// unchanged, and the sha256 content address of the value exactly as it travels.
func (server) Resolve(_ context.Context, in *pb.ResolveInput) (*pb.ResolveOutput, error) {
	var node spec.NodeInput
	if len(in.GetResolve()) > 0 {
		if err := json.Unmarshal(in.GetResolve(), &node); err != nil {
			return nil, fmt.Errorf("pod kind: decode node: %w", err)
		}
	}
	// The digest is of the bytes the value occupies inside the reply: encoding/json sorts a map's
	// keys, so the value's own marshal and its bytes inside the reply are the same.
	value, err := json.Marshal(node.Body)
	if err != nil {
		return nil, fmt.Errorf("pod kind: marshal resolved value: %w", err)
	}
	digest, err := storekit.DigestOf(value)
	if err != nil {
		return nil, fmt.Errorf("pod kind: digest resolved value: %w", err)
	}
	out, err := json.Marshal(spec.ResolveOutput{Value: node.Body, Digest: spec.Digest(digest)})
	if err != nil {
		return nil, fmt.Errorf("pod kind: marshal reply: %w", err)
	}
	return &pb.ResolveOutput{Resolve: out}, nil
}

// CLIMain is this plugin's command mode: a kind serves rows over the method-table service and has
// no command of its own, so it refuses loudly rather than reporting success for work it never did.
func CLIMain(args []string) int {
	fmt.Fprintf(os.Stderr, "plugin-pod: no command mode (asked with %v); a kind serves the method-table rows\n", args)
	return 2
}
