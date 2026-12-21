package pod

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// TestDescribeNamesTheModuleAndTheServedRow pins the whole reply (D-PROTO-5): the module of go.mod,
// the one key `kind:pod` with the one method it serves, and nothing else.
func TestDescribeNamesTheModuleAndTheServedRow(t *testing.T) {
	out, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	goMod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	line, _, _ := strings.Cut(string(goMod), "\n")
	want := `{"module":"` + strings.TrimPrefix(line, "module ") + `","method":{"kind":{"pod":["resolve"]}}}`
	if got := string(out.GetDescribe()); got != want {
		t.Fatalf("describe = %s, want %s", got, want)
	}
}

// TestSchemaNamesTheServedKey pins the module's `#PodPlugin.key` to the key `describe` lists, so the
// schema cannot drift from the key the plugin owns.
func TestSchemaNamesTheServedKey(t *testing.T) {
	out, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	var describe spec.DescribeOutput
	if err := json.Unmarshal(out.GetDescribe(), &describe); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("schema/pod.cue")
	if err != nil {
		t.Fatal(err)
	}
	v := cuecontext.New().CompileBytes(src)
	if err := v.Err(); err != nil {
		t.Fatalf("schema does not compile: %v", err)
	}
	key, err := v.LookupPath(cue.ParsePath("#PodPlugin.key")).String()
	if err != nil {
		t.Fatalf("#PodPlugin.key: %v", err)
	}
	if _, ok := describe.Method.Kind["pod"]; !ok || key != "kind:pod" {
		t.Fatalf("#PodPlugin.key = %q, describe kinds %v", key, describe.Method.Kind)
	}
}
