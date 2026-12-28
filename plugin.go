// Package pod serves the kind `pod`: a container that runs a box. Its row is all it has: core derives the body
// of a pod from it (D-SCH-10) and holds each pod to that, and the driver of a pod runs it (D-DRV-1).
//
// Core calls NewServer in its own process for the copy its binary carries, and cmd/serve starts the
// same server as a process of its own (D-CORE-4, D-PROTO-3).
package pod

import (
	"embed"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
)

//go:embed schema cue.mod
var schema embed.FS

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	return sdk.NewKindServer("github.com/opencharly/plugin-pod", schema, "schema", map[string]sdk.KindRules{"pod": nil})
}
