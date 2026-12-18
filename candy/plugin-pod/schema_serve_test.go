package pod

import (
	"context"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	pb "github.com/opencharly/spec/proto"
)

// TestServedSchemaNamesTheServedKey pins the served schema's `#PodPlugin.key` to the capability the
// plugin declares, so the documentation surface cannot drift from the key it owns.
func TestServedSchemaNamesTheServedKey(t *testing.T) {
	caps, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	if len(caps.GetProvided()) != 1 {
		t.Fatalf("provided = %v, want exactly the one kind:pod capability (D-ROLE-4)", caps.GetProvided())
	}
	got := caps.GetProvided()[0]
	if got.GetClass() != "kind" || got.GetWord() != "pod" || got.GetInputDef() != "" {
		t.Fatalf("provided = %v, want class kind, word pod and no input definition", got)
	}
	v := cuecontext.New().CompileString(caps.GetSchemaCue())
	if err := v.Err(); err != nil {
		t.Fatalf("served schema does not compile: %v", err)
	}
	key, err := v.LookupPath(cue.ParsePath("#PodPlugin.key")).String()
	if err != nil {
		t.Fatalf("#PodPlugin.key: %v", err)
	}
	if want := got.GetClass() + ":" + got.GetWord(); key != want {
		t.Fatalf("#PodPlugin.key = %q, want %q", key, want)
	}
}
