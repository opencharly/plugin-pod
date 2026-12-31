package schema

import "github.com/opencharly/spec/schema"

// #PodKind — the row of the kind `pod`: a pod is written where it is created, with the fields of a
// virtual machine (D-POD-1), and holds and stands beside other nodes. Inside another node it needs what a
// container engine needs there (D-POD-1).
#PodKind: {
	create: {schema.#MachineFields...}
	top: ["create"]
	admit: ["pod", "vm", "local", "kubernetes", "agent", "volume"]
	beside: ["pod", "vm", "local"]
	host: schema.#EngineHost
}
