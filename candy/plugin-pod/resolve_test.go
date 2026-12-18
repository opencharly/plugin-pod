package pod

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/opencharly/sdk/storekit"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestResolveAnswersTheBodyAndItsDigest holds the one row served: the reply is `{value, digest}`,
// the value is the node's body unchanged, and the digest is the content address of the value as it
// travels.
func TestResolveAnswersTheBodyAndItsDigest(t *testing.T) {
	in := &pb.ResolveInput{
		Resolve:    []byte(`{"identity":"web","body":{"from":"box-a","publish":{"http":{}}},"reference":{}}`),
		HeaderJson: []byte(`{"key":"kind:pod"}`),
	}
	out, err := NewServer().Resolve(context.Background(), in)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	var reply spec.ResolveOutput
	if err := json.Unmarshal(out.GetResolve(), &reply); err != nil {
		t.Fatalf("decode reply: %v", err)
	}
	value, err := json.Marshal(reply.Value)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(value), `{"from":"box-a","publish":{"http":{}}}`; got != want {
		t.Fatalf("value = %s, want the body unchanged %s", got, want)
	}
	digest, err := storekit.DigestOf(value)
	if err != nil {
		t.Fatal(err)
	}
	if string(reply.Digest) != digest || !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest = %q, want the content address %q of the value", reply.Digest, digest)
	}
}

// TestResolveRefusesAMalformedNode: a node that is not JSON is an error, never an empty value.
func TestResolveRefusesAMalformedNode(t *testing.T) {
	if _, err := NewServer().Resolve(context.Background(), &pb.ResolveInput{Resolve: []byte(`{`)}); err == nil {
		t.Fatal("Resolve accepted a node that is not JSON")
	}
}

// TestRowsNotServedRefuseLoudly: a row the plugin leaves out of `describe` answers Unimplemented
// when a call arrives anyway (D-ROLE-1), so a missing row is never a silent success.
func TestRowsNotServedRefuseLoudly(t *testing.T) {
	err := NewServer().Realize(&pb.RealizeInput{}, nil)
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("Realize = %v, want Unimplemented", err)
	}
}
