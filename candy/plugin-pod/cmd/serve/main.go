// Command serve is the OUT-OF-PROCESS entrypoint for the pod kind plugin: a thin shim serving the
// importable server over the method-table transport (the SAME server compiles INTO charly).
package main

import (
	pod "github.com/opencharly/plugin-pod/candy/plugin-pod"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Main(pod.NewServer(), pod.CLIMain) }
