// plugin-pod's own CUE schema: the one definition of what the plugin serves. It is self-contained
// and package-less: it references no base definition and carries no package clause, so it compiles
// standalone.
//
// The body of a `pod` node is not declared here: core derives it from the kind's row (DESIGN
// §17.1, `_deploymentKind`), so a copy would be a second definition of one shape (D-SCH-2). This
// definition names what the plugin serves.
#PodPlugin: {
	// The one registry key this plugin owns (D-ROLE-4).
	key: "kind:pod"
}
